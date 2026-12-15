package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/worktime"
)

// Tracked member requests (ADR-0126): a deadline with a time of day, a life
// cycle recorded to the second, pauses while the recipient waits on the
// sender, and a late reason an admin may excuse.

// Request kinds and the deadline each suggests.
const (
	RequestUrgent = "urgent"
	RequestNormal = "normal"

	urgentWorkHours = 4
	normalWorkDays  = 2
	// maxRequestDue bounds a deadline: within a year of now.
	maxRequestDue = 366 * 24 * time.Hour
	maxLateReason = 1000
)

// Request statuses beyond open and done (RequestOpen, RequestDone).
const (
	RequestAccepted  = "accepted"
	RequestWaiting   = "waiting"
	RequestConfirmed = "confirmed"
)

// Timeline steps (member_request_events.action).
const (
	StepSent             = "sent"
	StepSeen             = "seen"
	StepAccepted         = "accepted"
	StepDueProposed      = "due_proposed"
	StepProposalAccepted = "proposal_accepted"
	StepProposalRejected = "proposal_rejected"
	StepDueChanged       = "due_changed"
	StepWaiting          = "waiting"
	StepResumed          = "resumed"
	StepReplied          = "replied"
	StepResolved         = "resolved"
	StepConfirmed        = "confirmed"
	StepReopened         = "reopened"
	StepExcused          = "excused"
	StepUnexcused        = "unexcused"
	StepDueNear          = "due_near"
	StepOverdue          = "overdue"
)

// Audit events and notification kinds of the life cycle.
const (
	EventRequestAccepted         = "request.accepted"
	EventRequestDueProposed      = "request.due_proposed"
	EventRequestProposalAnswered = "request.proposal_answered"
	EventRequestDueChanged       = "request.due_changed"
	EventRequestWaiting          = "request.waiting"
	EventRequestResumed          = "request.resumed"
	EventRequestConfirmed        = "request.confirmed"
	EventRequestReopened         = "request.reopened"
	EventRequestExcused          = "request.excused"
	EventRequestDueNear          = "request.due_near"
	EventRequestOverdue          = "request.overdue"

	NotifyRequestAccepted         = "request_accepted"
	NotifyRequestDueProposed      = "request_due_proposed"
	NotifyRequestProposalAnswered = "request_proposal_answered"
	NotifyRequestDueChanged       = "request_due_changed"
	NotifyRequestWaiting          = "request_waiting"
	NotifyRequestResumed          = "request_resumed"
	NotifyRequestReopened         = "request_reopened"
	NotifyRequestConfirmed        = "request_confirmed"
	NotifyRequestDueNear          = "request_due_near"
	NotifyRequestOverdue          = "request_overdue"
)

// requestOpenStatuses are the statuses of a request not resolved yet.
const requestOpenStatuses = `('open', 'accepted', 'waiting')`

func requestIsOpen(status string) bool {
	return status == RequestOpen || status == RequestAccepted || status == RequestWaiting
}

// RequestStep is one step of a request's timeline.
type RequestStep struct {
	Action    string     `json:"action"`
	At        time.Time  `json:"at"`
	ActorID   *uuid.UUID `json:"actor_id"`
	ActorName *string    `json:"actor_name"`
	DueAt     *time.Time `json:"due_at"`
	PrevDueAt *time.Time `json:"prev_due_at"`
}

// RequestPause is one wait on the sender; EndedAt is nil while it runs.
// WorkMinutes is its working time so far.
type RequestPause struct {
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at"`
	WorkMinutes int        `json:"work_minutes"`
}

// WorkHours is a workspace's working day, "HH:MM" each.
type WorkHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

func formatMinutes(m int) string {
	return time.Date(2000, 1, 1, 0, m, 0, 0, time.UTC).Format("15:04")
}

func parseClock(field, s string) (int, error) {
	if s == "24:00" {
		return 24 * 60, nil
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, invalid(field, "must be a time HH:MM")
	}
	return t.Hour()*60 + t.Minute(), nil
}

// GetWorkHours returns the workspace's working day.
func (s *Store) GetWorkHours(ctx context.Context, wsID uuid.UUID) (WorkHours, error) {
	var a, b int
	err := s.pool.QueryRow(ctx, `SELECT work_start_min, work_end_min FROM workspaces WHERE id = $1`, wsID).Scan(&a, &b)
	return WorkHours{Start: formatMinutes(a), End: formatMinutes(b)}, err
}

// SetWorkHours changes the workspace's working day (admin+, checked by the
// route). Deadlines already set keep their time; new ones use the new hours.
func (s *Store) SetWorkHours(ctx context.Context, wsID, actorID uuid.UUID, in WorkHours) (WorkHours, error) {
	a, err := parseClock("start", in.Start)
	if err != nil {
		return WorkHours{}, err
	}
	b, err := parseClock("end", in.End)
	if err != nil {
		return WorkHours{}, err
	}
	if err := (worktime.Hours{Start: a, End: b}).Validate(); err != nil {
		return WorkHours{}, invalid("end", "%s", err.Error())
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var oa, ob int
		if err := tx.QueryRow(ctx, `SELECT work_start_min, work_end_min FROM workspaces WHERE id = $1 FOR UPDATE`, wsID).
			Scan(&oa, &ob); err != nil {
			return err
		}
		if oa == a && ob == b {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE workspaces SET work_start_min = $2, work_end_min = $3 WHERE id = $1`, wsID, a, b); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, actorID, "workspace", wsID, "workspace.work_hours_changed", map[string]any{
			"from": map[string]string{"start": formatMinutes(oa), "end": formatMinutes(ob)},
			"to":   map[string]string{"start": formatMinutes(a), "end": formatMinutes(b)},
		})
	})
	if err != nil {
		return WorkHours{}, err
	}
	return WorkHours{Start: formatMinutes(a), End: formatMinutes(b)}, nil
}

// loadClock is the workspace's working time: calendar, time zone, hours.
func loadClock(ctx context.Context, q querier, wsID uuid.UUID) (worktime.Clock, error) {
	var tz string
	var h worktime.Hours
	if err := q.QueryRow(ctx, `SELECT timezone, work_start_min, work_end_min FROM workspaces WHERE id = $1`, wsID).
		Scan(&tz, &h.Start, &h.End); err != nil {
		return worktime.Clock{}, err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	cal, err := loadCalendar(ctx, q, wsID, false)
	if err != nil {
		return worktime.Clock{}, err
	}
	return worktime.Clock{Cal: cal, Loc: loc, Hours: h}, nil
}

// suggestedDue is a kind's default deadline from t: four working hours for
// "urgent", two working days for "normal".
func suggestedDue(c worktime.Clock, kind string, t time.Time) time.Time {
	d := normalWorkDays * c.Hours.Length()
	if kind == RequestUrgent {
		d = urgentWorkHours * time.Hour
	}
	due, ok := c.Add(t, d)
	if !ok {
		return t.Add(d)
	}
	return due.Truncate(time.Minute)
}

// DueSuggestions are the default deadlines of both kinds for a request sent now.
type DueSuggestions struct {
	Urgent    time.Time `json:"urgent"`
	Normal    time.Time `json:"normal"`
	WorkHours WorkHours `json:"work_hours"`
	Timezone  string    `json:"timezone"`
}

// SuggestRequestDue returns the deadlines the new-request dialog proposes.
func (s *Store) SuggestRequestDue(ctx context.Context, wsID uuid.UUID, now time.Time) (DueSuggestions, error) {
	c, err := loadClock(ctx, s.pool, wsID)
	if err != nil {
		return DueSuggestions{}, err
	}
	return DueSuggestions{
		Urgent:    suggestedDue(c, RequestUrgent, now),
		Normal:    suggestedDue(c, RequestNormal, now),
		WorkHours: WorkHours{Start: formatMinutes(c.Hours.Start), End: formatMinutes(c.Hours.End)},
		Timezone:  c.Loc.String(),
	}, nil
}

// checkDue validates a deadline given by a person: after now, within a year.
func checkDue(field string, due, now time.Time) (time.Time, error) {
	due = due.Truncate(time.Minute)
	if !due.After(now) {
		return due, invalid(field, "must be in the future")
	}
	if due.Sub(now) > maxRequestDue {
		return due, invalid(field, "must be within a year")
	}
	return due, nil
}

// nearAt is when "deadline near" fires: three quarters of the working time
// from start to due have passed. With no working time in between it is due
// itself (then only "overdue" fires).
func nearAt(c worktime.Clock, start, due time.Time) time.Time {
	total := c.Between(start, due)
	if total <= 0 {
		return due
	}
	t, ok := c.Add(start, total*3/4)
	if !ok || t.After(due) {
		return due
	}
	return t
}

// reqState is a request locked for a change.
type reqState struct {
	ws, sender, recipient uuid.UUID
	status, kind          string
	tracked               bool
	createdAt             time.Time
	dueAt, proposed       *time.Time
	firstSeen, accepted   *time.Time
}

func lockRequestState(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) (reqState, error) {
	var r reqState
	err := tx.QueryRow(ctx, `SELECT r.workspace_id, r.sender_id, r.recipient_id, r.status, r.kind, r.tracked, r.created_at,
			r.due_at, r.proposed_due_at, r.first_seen_at, r.accepted_at
		FROM member_requests r
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		WHERE r.id = $1 AND (r.sender_id = $2 OR r.recipient_id = $2) FOR UPDATE OF r`, id, userID).
		Scan(&r.ws, &r.sender, &r.recipient, &r.status, &r.kind, &r.tracked, &r.createdAt,
			&r.dueAt, &r.proposed, &r.firstSeen, &r.accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return r, err
}

// addStep appends one timeline step.
func addStep(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID, actor *uuid.UUID, action string, at time.Time, due, prev *time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO member_request_events (request_id, workspace_id, actor_id, action, at, due_at, prev_due_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, ws, actor, action, at, due, prev)
	return err
}

// pausedWork is the working time of the request's pauses up to now.
func pausedWork(ctx context.Context, tx pgx.Tx, c worktime.Clock, id uuid.UUID, now time.Time) (time.Duration, error) {
	rows, err := tx.Query(ctx, `SELECT started_at, COALESCE(ended_at, $2) FROM member_request_pauses WHERE request_id = $1`, id, now)
	if err != nil {
		return 0, err
	}
	var sum time.Duration
	var a, b time.Time
	_, err = pgx.ForEachRow(rows, []any{&a, &b}, func() error {
		sum += c.Between(a, b)
		return nil
	})
	return sum, err
}

// reschedule recomputes the effective deadline (due_at moved later by the
// working time spent waiting) and when "deadline near" fires.
func reschedule(ctx context.Context, tx pgx.Tx, c worktime.Clock, id uuid.UUID, created, due, now time.Time) error {
	paused, err := pausedWork(ctx, tx, c, id, now)
	if err != nil {
		return err
	}
	eff := due
	if paused > 0 {
		if t, ok := c.Add(due, paused); ok {
			eff = t
		}
	}
	_, err = tx.Exec(ctx, `UPDATE member_requests SET effective_due_at = $2, near_at = $3, updated_at = now() WHERE id = $1`,
		id, eff, nearAt(c, created, eff))
	return err
}

// requestChange runs fn on a locked request, then returns the request as
// the caller sees it.
func (s *Store) requestChange(ctx context.Context, userID, id uuid.UUID, fn func(tx pgx.Tx, r reqState, now time.Time) error) (MemberRequest, error) {
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		r, err := lockRequestState(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return err
		}
		return fn(tx, r, now)
	})
	if err != nil {
		return MemberRequest{}, err
	}
	return s.GetMemberRequest(ctx, userID, id)
}

func notOpen() error {
	return &ConflictError{Code: "request_closed", Message: "the request is already resolved"}
}

// AcceptMemberRequest lets the recipient take the request, optionally
// proposing another deadline; the sender decides on the proposal.
func (s *Store) AcceptMemberRequest(ctx context.Context, userID, id uuid.UUID, proposed *time.Time) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.recipient != userID {
			return ErrForbidden
		}
		if r.status != RequestOpen {
			if requestIsOpen(r.status) {
				return &ConflictError{Code: "request_accepted", Message: "the request is already accepted"}
			}
			return notOpen()
		}
		var prop *time.Time
		if proposed != nil {
			if !r.tracked {
				return invalid("proposed_due_at", "this request has no deadline")
			}
			p, err := checkDue("proposed_due_at", *proposed, now)
			if err != nil {
				return err
			}
			if r.dueAt == nil || !p.Equal(*r.dueAt) {
				prop = &p
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'accepted', accepted_at = $2, proposed_due_at = $3,
				first_seen_at = CASE WHEN tracked THEN COALESCE(first_seen_at, $2) ELSE first_seen_at END, recipient_seen_at = $2, updated_at = now() WHERE id = $1`,
			id, now, prop); err != nil {
			return err
		}
		if r.firstSeen == nil && r.tracked {
			if err := addStep(ctx, tx, r.ws, id, &userID, StepSeen, now, nil, nil); err != nil {
				return err
			}
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepAccepted, now, nil, nil); err != nil {
			return err
		}
		action := EventRequestAccepted
		if prop != nil {
			action = EventRequestDueProposed
			if err := addStep(ctx, tx, r.ws, id, &userID, StepDueProposed, now, prop, r.dueAt); err != nil {
				return err
			}
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, action, map[string]any{"recipient_id": r.recipient})
	})
}

// AnswerDueProposal lets the sender accept the recipient's proposed deadline
// (it becomes the deadline) or rejects it (the deadline stays).
func (s *Store) AnswerDueProposal(ctx context.Context, userID, id uuid.UUID, accept bool) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.sender != userID {
			return ErrForbidden
		}
		if r.proposed == nil {
			return &ConflictError{Code: "no_proposal", Message: "there is no deadline proposal to answer"}
		}
		if !requestIsOpen(r.status) {
			return notOpen()
		}
		step := StepProposalRejected
		if accept {
			step = StepProposalAccepted
			if err := s.setDue(ctx, tx, r, id, *r.proposed, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET proposed_due_at = NULL, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, step, now, r.proposed, r.dueAt); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestProposalAnswered,
			map[string]any{"recipient_id": r.recipient, "accepted": accept})
	})
}

func (s *Store) setDue(ctx context.Context, tx pgx.Tx, r reqState, id uuid.UUID, due, now time.Time) error {
	c, err := loadClock(ctx, tx, r.ws)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE member_requests SET due_at = $2 WHERE id = $1`, id, due); err != nil {
		return err
	}
	return reschedule(ctx, tx, c, id, r.createdAt, due, now)
}

// SetMemberRequestDue lets the sender change the deadline of an open tracked
// request; a pending proposal is dropped.
func (s *Store) SetMemberRequestDue(ctx context.Context, userID, id uuid.UUID, due time.Time) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.sender != userID {
			return ErrForbidden
		}
		if !requestIsOpen(r.status) {
			return notOpen()
		}
		if !r.tracked {
			return invalid("due_at", "this request has no deadline")
		}
		d, err := checkDue("due_at", due, now)
		if err != nil {
			return err
		}
		if r.dueAt != nil && d.Equal(*r.dueAt) && r.proposed == nil {
			return nil
		}
		if err := s.setDue(ctx, tx, r, id, d, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET proposed_due_at = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepDueChanged, now, &d, r.dueAt); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestDueChanged, map[string]any{"recipient_id": r.recipient})
	})
}

// WaitMemberRequest lets the recipient wait on the sender; the clock pauses.
// An open request is accepted at the same time.
func (s *Store) WaitMemberRequest(ctx context.Context, userID, id uuid.UUID) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.recipient != userID {
			return ErrForbidden
		}
		switch r.status {
		case RequestWaiting:
			return nil
		case RequestOpen, RequestAccepted:
		default:
			return notOpen()
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'waiting', accepted_at = COALESCE(accepted_at, $2),
				first_seen_at = CASE WHEN tracked THEN COALESCE(first_seen_at, $2) ELSE first_seen_at END, updated_at = now() WHERE id = $1`, id, now); err != nil {
			return err
		}
		if r.firstSeen == nil && r.tracked {
			if err := addStep(ctx, tx, r.ws, id, &userID, StepSeen, now, nil, nil); err != nil {
				return err
			}
		}
		if r.accepted == nil {
			if err := addStep(ctx, tx, r.ws, id, &userID, StepAccepted, now, nil, nil); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO member_request_pauses (request_id, workspace_id, started_at) VALUES ($1, $2, $3)`,
			id, r.ws, now); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepWaiting, now, nil, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestWaiting, map[string]any{"recipient_id": r.recipient})
	})
}

// endPause closes the running pause and moves the effective deadline.
func endPause(ctx context.Context, tx pgx.Tx, r reqState, id uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE member_request_pauses SET ended_at = $2 WHERE request_id = $1 AND ended_at IS NULL`, id, now); err != nil {
		return err
	}
	if !r.tracked || r.dueAt == nil {
		return nil
	}
	c, err := loadClock(ctx, tx, r.ws)
	if err != nil {
		return err
	}
	return reschedule(ctx, tx, c, id, r.createdAt, *r.dueAt, now)
}

// ResumeMemberRequest ends a wait: the recipient goes on, or the sender says
// they answered. The deadline moves by the working time waited.
func (s *Store) ResumeMemberRequest(ctx context.Context, userID, id uuid.UUID) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.status != RequestWaiting {
			return &ConflictError{Code: "not_waiting", Message: "the request is not waiting"}
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'accepted', updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if err := endPause(ctx, tx, r, id, now); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepResumed, now, nil, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestResumed, map[string]any{"recipient_id": r.recipient})
	})
}

// resolve marks a request done (inside AnswerMemberRequest's transaction):
// the running pause ends, and a tracked request records how late it is in
// working minutes. A late one needs a reason.
func resolve(ctx context.Context, tx pgx.Tx, r reqState, id, userID uuid.UUID, now time.Time, reason *string) error {
	if err := endPause(ctx, tx, r, id, now); err != nil {
		return err
	}
	var late *int
	if r.tracked {
		var eff time.Time
		if err := tx.QueryRow(ctx, `SELECT effective_due_at FROM member_requests WHERE id = $1`, id).Scan(&eff); err != nil {
			return err
		}
		c, err := loadClock(ctx, tx, r.ws)
		if err != nil {
			return err
		}
		m := int(c.Between(eff, now) / time.Minute)
		late = &m
		if m > 0 && reason == nil {
			return invalid("late_reason", "the deadline has passed: give a short reason")
		}
	}
	if late == nil || *late == 0 {
		reason = nil
	}
	if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'done', done_at = $2, late_minutes = $3, late_reason = $4,
			excused_at = NULL, excused_by = NULL, accepted_at = COALESCE(accepted_at, $2),
			first_seen_at = CASE WHEN tracked THEN COALESCE(first_seen_at, $2) ELSE first_seen_at END, updated_at = now() WHERE id = $1`, id, now, late, reason); err != nil {
		return err
	}
	if r.firstSeen == nil && r.tracked {
		if err := addStep(ctx, tx, r.ws, id, &userID, StepSeen, now, nil, nil); err != nil {
			return err
		}
	}
	return addStep(ctx, tx, r.ws, id, &userID, StepResolved, now, nil, nil)
}

// ConfirmMemberRequest lets the sender confirm a resolved request.
func (s *Store) ConfirmMemberRequest(ctx context.Context, userID, id uuid.UUID) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.sender != userID {
			return ErrForbidden
		}
		if r.status != RequestDone {
			return &ConflictError{Code: "not_resolved", Message: "only a resolved request can be confirmed"}
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'confirmed', confirmed_at = $2, updated_at = now() WHERE id = $1`,
			id, now); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepConfirmed, now, nil, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestConfirmed, map[string]any{"recipient_id": r.recipient})
	})
}

// ReopenMemberRequest lets the sender send a resolved request back. It counts
// against quality (ADR-0128); the late record and any excuse go, the next
// resolve records them anew.
func (s *Store) ReopenMemberRequest(ctx context.Context, userID, id uuid.UUID) (MemberRequest, error) {
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.sender != userID {
			return ErrForbidden
		}
		if r.status != RequestDone {
			return &ConflictError{Code: "not_resolved", Message: "only a resolved, unconfirmed request can be reopened"}
		}
		if _, err := tx.Exec(ctx, `UPDATE member_requests SET status = 'accepted', done_at = NULL, reopen_count = reopen_count + 1,
				late_minutes = NULL, late_reason = NULL, excused_at = NULL, excused_by = NULL,
				recipient_seen_at = NULL, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if err := addStep(ctx, tx, r.ws, id, &userID, StepReopened, now, nil, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, EventRequestReopened, map[string]any{"recipient_id": r.recipient})
	})
}

// ExcuseMemberRequest lets a workspace admin mark a late resolve excused (it
// then counts as on time) or takes the excuse back. Admins see the request's
// times and late reason, never its text (ADR-0119).
func (s *Store) ExcuseMemberRequest(ctx context.Context, wsID, adminID, id uuid.UUID, excused bool) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var late *int
		var was bool
		err := tx.QueryRow(ctx, `SELECT late_minutes, excused_at IS NOT NULL FROM member_requests
			WHERE workspace_id = $1 AND id = $2 AND tracked AND status IN ('done', 'confirmed') FOR UPDATE`, wsID, id).Scan(&late, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if late == nil || *late == 0 {
			return &ConflictError{Code: "not_late", Message: "only a late resolve can be excused"}
		}
		if was == excused {
			return nil
		}
		step := StepUnexcused
		if excused {
			step = StepExcused
			_, err = tx.Exec(ctx, `UPDATE member_requests SET excused_at = now(), excused_by = $2 WHERE id = $1`, id, adminID)
		} else {
			_, err = tx.Exec(ctx, `UPDATE member_requests SET excused_at = NULL, excused_by = NULL WHERE id = $1`, id)
		}
		if err != nil {
			return err
		}
		if err := addStep(ctx, tx, wsID, id, &adminID, step, time.Now(), nil, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, adminID, EntityMemberRequest, id, EventRequestExcused, map[string]any{"excused": excused})
	})
}

// requestTimeline reads a request's steps and pauses.
func requestTimeline(ctx context.Context, q querier, wsID, id uuid.UUID, now time.Time) ([]RequestStep, []RequestPause, error) {
	rows, err := q.Query(ctx, `SELECT e.action, e.at, e.actor_id, u.display_name, e.due_at, e.prev_due_at
		FROM member_request_events e LEFT JOIN users u ON u.id = e.actor_id
		WHERE e.request_id = $1 ORDER BY e.at, e.id`, id)
	if err != nil {
		return nil, nil, err
	}
	steps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RequestStep])
	if err != nil {
		return nil, nil, err
	}
	rows, err = q.Query(ctx, `SELECT started_at, ended_at FROM member_request_pauses WHERE request_id = $1 ORDER BY started_at`, id)
	if err != nil {
		return nil, nil, err
	}
	pauses, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (RequestPause, error) {
		var p RequestPause
		return p, r.Scan(&p.StartedAt, &p.EndedAt)
	})
	if err != nil {
		return nil, nil, err
	}
	if len(pauses) > 0 {
		c, err := loadClock(ctx, q, wsID)
		if err != nil {
			return nil, nil, err
		}
		for i := range pauses {
			end := now
			if pauses[i].EndedAt != nil {
				end = *pauses[i].EndedAt
			}
			pauses[i].WorkMinutes = int(c.Between(pauses[i].StartedAt, end) / time.Minute)
		}
	}
	if steps == nil {
		steps = []RequestStep{}
	}
	if pauses == nil {
		pauses = []RequestPause{}
	}
	return steps, pauses, nil
}

// requestDeadlineScans: "deadline near" then "overdue", each announced once
// per effective deadline (a new deadline announces again).
var requestDeadlineScans = []struct {
	marker, cond, step, action string
}{
	{"near_notified_for", "r.near_at <= now() AND r.effective_due_at > now() AND r.near_at < r.effective_due_at", StepDueNear, EventRequestDueNear},
	{"overdue_notified_for", "r.effective_due_at <= now()", StepOverdue, EventRequestOverdue},
}

// EmitMemberRequestDeadlines announces tracked requests whose deadline is
// near or has passed to their recipient (ADR-0126). A waiting request is
// paused and is not announced. It returns the number of announcements.
func (s *Store) EmitMemberRequestDeadlines(ctx context.Context, limit int) (int, error) {
	ctx = withSystem(ctx)
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		for _, sc := range requestDeadlineScans {
			rows, err := tx.Query(ctx, `UPDATE member_requests q SET `+sc.marker+` = q.effective_due_at
				WHERE q.id IN (
					SELECT r.id FROM member_requests r
					JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
					WHERE r.tracked AND r.status IN ('open', 'accepted') AND `+sc.cond+`
					  AND r.`+sc.marker+` IS DISTINCT FROM r.effective_due_at
					ORDER BY r.effective_due_at, r.id LIMIT $1
					FOR UPDATE OF r SKIP LOCKED)
				RETURNING q.workspace_id, q.id, q.recipient_id, q.effective_due_at`, limit)
			if err != nil {
				return err
			}
			type hit struct {
				ws, id, recipient uuid.UUID
				due               time.Time
			}
			hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hit, error) {
				var h hit
				return h, r.Scan(&h.ws, &h.id, &h.recipient, &h.due)
			})
			if err != nil {
				return err
			}
			for _, h := range hits {
				if err := addStep(ctx, tx, h.ws, h.id, nil, sc.step, time.Now(), &h.due, nil); err != nil {
					return err
				}
				if err := appendEvent(ctx, tx, h.ws, uuid.Nil, EntityMemberRequest, h.id, sc.action,
					map[string]any{"recipient_id": h.recipient, "due": h.due}); err != nil {
					return err
				}
			}
			n += len(hits)
		}
		return nil
	})
	return n, err
}

// WorkClock is the workspace's working time (calendar, time zone, hours).
func (s *Store) WorkClock(ctx context.Context, wsID uuid.UUID) (worktime.Clock, error) {
	return loadClock(ctx, s.pool, wsID)
}
