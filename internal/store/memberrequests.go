package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Member requests (ADR-0119): a member sends another member a short task or
// a status question. A request belongs to its two people only: nobody else
// reads it, admins included. Its text never enters an event payload (the
// audit log, webhooks and evidence exports carry who and when, not what).
const (
	EntityMemberRequest = "member_request"

	EventRequestCreated = "request.created"
	EventRequestReplied = "request.replied"
	EventRequestDone    = "request.done"
	EventRequestDeleted = "request.deleted"

	// Notification kinds: to the recipient on a new request (its own look
	// and sound in the web app), to the sender on a reply or when it is done.
	NotifyRequest        = "request"
	NotifyRequestReplied = "request_replied"
	NotifyRequestDone    = "request_done"

	RequestOpen = "open"
	RequestDone = "done"

	maxRequestText = 4000
	// maxOpenRequestsSent bounds one sender's open requests in a workspace:
	// a runaway client cannot flood a colleague's inbox.
	maxOpenRequestsSent = 200
	maxRequestPage      = 100
	// requestExcerpt is how much of a request's text a notification carries.
	requestExcerpt = 200
)

// MemberRequestItem is the item a request points at, shown only to a viewer
// who can see its project right now.
type MemberRequestItem struct {
	WorkspaceSlug string `json:"workspace_slug"`
	ProjectKey    string `json:"project_key"`
	Number        int64  `json:"number"`
	Key           string `json:"key"`
	Title         string `json:"title"`
}

// MemberRequest is one request as its sender or recipient sees it.
type MemberRequest struct {
	ID            uuid.UUID `json:"id"`
	WorkspaceSlug string    `json:"workspace_slug"`
	WorkspaceName string    `json:"workspace_name"`
	// Timezone of the workspace: times are shown in it (ADR-0126).
	Timezone  string             `json:"timezone"`
	Sender    CommentAuthor      `json:"sender"`
	Recipient CommentAuthor      `json:"recipient"`
	Body      string             `json:"body"`
	Status    string             `json:"status"`
	Reply     *string            `json:"reply"`
	RepliedAt *time.Time         `json:"replied_at"`
	DoneAt    *time.Time         `json:"done_at"`
	Item      *MemberRequestItem `json:"item"`
	// Tracking (ADR-0126). Tracked is false for requests sent before it:
	// they have no deadline and are never scored.
	Kind           string     `json:"kind"`
	Tracked        bool       `json:"tracked"`
	DueAt          *time.Time `json:"due_at"`
	EffectiveDueAt *time.Time `json:"effective_due_at"`
	ProposedDueAt  *time.Time `json:"proposed_due_at"`
	FirstSeenAt    *time.Time `json:"first_seen_at"`
	AcceptedAt     *time.Time `json:"accepted_at"`
	ConfirmedAt    *time.Time `json:"confirmed_at"`
	WaitingSince   *time.Time `json:"waiting_since"`
	ReopenCount    int        `json:"reopen_count"`
	// Overdue: open (not waiting) and past its effective deadline now.
	Overdue     bool    `json:"overdue"`
	LateMinutes *int    `json:"late_minutes"`
	LateReason  *string `json:"late_reason"`
	Excused     bool    `json:"excused"`
	// Steps and Pauses: only when one request is read.
	Steps  []RequestStep  `json:"steps,omitempty"`
	Pauses []RequestPause `json:"pauses,omitempty"`
	// Box is the viewer's side: "inbox" (sent to them) or "sent".
	Box string `json:"box"`
	// Unseen: for the recipient, not opened yet; for the sender, a reply or
	// "done" they have not opened yet.
	Unseen    bool      `json:"unseen"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewMemberRequest is the input of CreateMemberRequest.
type NewMemberRequest struct {
	RecipientID uuid.UUID
	Body        string
	ItemKey     string // optional, e.g. "MAH-31"
	Kind        string // RequestUrgent or RequestNormal (default)
	// DueAt: the sender's deadline; nil takes the kind's default.
	DueAt *time.Time
}

// memberRequestSelect reads requests for viewer $1. The item is joined only
// when the viewer can see its project (ADR-0013).
const memberRequestSelect = `SELECT r.id, w.slug, w.name, w.timezone, r.sender_id, su.display_name, r.recipient_id, ru.display_name,
	r.body, r.status, r.reply, r.replied_at, r.done_at,
	p.key, i.number, i.title,
	CASE WHEN r.recipient_id = $1 THEN 'inbox' ELSE 'sent' END,
	CASE WHEN r.recipient_id = $1 THEN r.recipient_seen_at IS NULL
	     ELSE (r.replied_at IS NOT NULL OR r.done_at IS NOT NULL)
	          AND (r.sender_seen_at IS NULL OR r.sender_seen_at < greatest(r.replied_at, r.done_at)) END,
	r.created_at, r.updated_at,
	r.kind, r.tracked, r.due_at, r.effective_due_at, r.proposed_due_at, r.first_seen_at, r.accepted_at, r.confirmed_at,
	(SELECT pz.started_at FROM member_request_pauses pz WHERE pz.request_id = r.id AND pz.ended_at IS NULL),
	r.reopen_count, r.tracked AND r.status IN ('open', 'accepted') AND r.effective_due_at <= now(),
	r.late_minutes, r.late_reason, r.excused_at IS NOT NULL
	FROM member_requests r
	JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
	JOIN users su ON su.id = r.sender_id
	JOIN users ru ON ru.id = r.recipient_id
	JOIN workspace_members vm ON vm.workspace_id = r.workspace_id AND vm.user_id = $1
	LEFT JOIN items i ON i.workspace_id = r.workspace_id AND i.id = r.item_id AND i.deleted_at IS NULL
	LEFT JOIN projects p ON p.workspace_id = r.workspace_id AND p.id = i.project_id AND p.archived_at IS NULL
	     AND ` + "(p.visibility = 'workspace' OR vm.role IN ('admin', 'owner') OR EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = $1))"

func scanMemberRequest(row pgx.Row) (MemberRequest, error) {
	var m MemberRequest
	var pkey, title *string
	var number *int64
	err := row.Scan(&m.ID, &m.WorkspaceSlug, &m.WorkspaceName, &m.Timezone, &m.Sender.ID, &m.Sender.DisplayName,
		&m.Recipient.ID, &m.Recipient.DisplayName, &m.Body, &m.Status, &m.Reply, &m.RepliedAt, &m.DoneAt,
		&pkey, &number, &title, &m.Box, &m.Unseen, &m.CreatedAt, &m.UpdatedAt,
		&m.Kind, &m.Tracked, &m.DueAt, &m.EffectiveDueAt, &m.ProposedDueAt, &m.FirstSeenAt, &m.AcceptedAt, &m.ConfirmedAt,
		&m.WaitingSince, &m.ReopenCount, &m.Overdue, &m.LateMinutes, &m.LateReason, &m.Excused)
	if err != nil {
		return m, err
	}
	if pkey != nil && number != nil && title != nil {
		m.Item = &MemberRequestItem{WorkspaceSlug: m.WorkspaceSlug, ProjectKey: *pkey, Number: *number,
			Key: *pkey + "-" + strconv.FormatInt(*number, 10), Title: *title}
	}
	return m, nil
}

// getMemberRequest reads one request for its sender or recipient; anyone
// else gets ErrNotFound (its existence is not revealed).
func getMemberRequest(ctx context.Context, q querier, userID, id uuid.UUID) (MemberRequest, error) {
	m, err := scanMemberRequest(q.QueryRow(ctx, memberRequestSelect+`
		WHERE r.id = $2 AND (r.sender_id = $1 OR r.recipient_id = $1)`, userID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// GetMemberRequest returns a request to its sender or recipient, with its
// timeline and pauses.
func (s *Store) GetMemberRequest(ctx context.Context, userID, id uuid.UUID) (MemberRequest, error) {
	m, err := getMemberRequest(ctx, s.pool, userID, id)
	if err != nil {
		return m, err
	}
	var wsID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT workspace_id FROM member_requests WHERE id = $1`, id).Scan(&wsID); err != nil {
		return m, err
	}
	m.Steps, m.Pauses, err = requestTimeline(ctx, s.pool, wsID, id, time.Now())
	return m, err
}

// CreateMemberRequest sends a request from the viewer (a member, not a
// guest) to another active member (not a guest) of the same workspace.
func (s *Store) CreateMemberRequest(ctx context.Context, wsID uuid.UUID, v Viewer, in NewMemberRequest) (MemberRequest, error) {
	if !RoleAtLeast(v.Role, RoleMember) || v.AllowedProjects != nil {
		return MemberRequest{}, ErrForbidden
	}
	body, err := text("body", in.Body, 1, maxRequestText)
	if err != nil {
		return MemberRequest{}, err
	}
	if in.RecipientID == v.UserID {
		return MemberRequest{}, invalid("recipient_id", "cannot send a request to yourself")
	}
	kind := in.Kind
	switch kind {
	case "":
		kind = RequestNormal
	case RequestUrgent, RequestNormal:
	default:
		return MemberRequest{}, invalid("kind", "must be urgent or normal")
	}
	id := newID()
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var role string
		err := tx.QueryRow(ctx, `SELECT m.role FROM workspace_members m JOIN users u ON u.id = m.user_id AND u.is_active
			WHERE m.workspace_id = $1 AND m.user_id = $2`, wsID, in.RecipientID).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("recipient_id", "must be an active member of this workspace")
		}
		if err != nil {
			return err
		}
		if role == RoleGuest {
			return invalid("recipient_id", "guests cannot receive requests")
		}
		var itemID *uuid.UUID
		if in.ItemKey != "" {
			key, number, ok := parseItemKey(in.ItemKey)
			if !ok {
				return invalid("item_key", "must be an item key such as ABC-12")
			}
			var iid uuid.UUID
			err := tx.QueryRow(ctx, `SELECT i.id FROM items i
				JOIN projects p ON p.id = i.project_id AND p.workspace_id = i.workspace_id AND p.archived_at IS NULL
				WHERE i.workspace_id = $1 AND upper(p.key) = $2 AND i.number = $3 AND i.deleted_at IS NULL
				  AND `+visibleProjectFor("p", "$4::uuid", "$5::bool"),
				wsID, key, number, v.UserID, RoleAtLeast(v.Role, RoleAdmin)).Scan(&iid)
			if errors.Is(err, pgx.ErrNoRows) {
				// An item the sender cannot see is reported like a missing one.
				return invalid("item_key", "no such item")
			}
			if err != nil {
				return err
			}
			itemID = &iid
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM member_requests
			WHERE workspace_id = $1 AND sender_id = $2 AND status IN `+requestOpenStatuses+` LIMIT $3) t`,
			wsID, v.UserID, maxOpenRequestsSent).Scan(&open); err != nil {
			return err
		}
		if open >= maxOpenRequestsSent {
			return &ConflictError{Code: "too_many_requests", Message: "too many open requests; close or withdraw some first"}
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
			return err
		}
		clock, err := loadClock(ctx, tx, wsID)
		if err != nil {
			return err
		}
		due := suggestedDue(clock, kind, now)
		if in.DueAt != nil {
			if due, err = checkDue("due_at", *in.DueAt, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO member_requests (id, workspace_id, sender_id, recipient_id, body, item_id, sender_seen_at,
				created_at, updated_at, kind, tracked, due_at, effective_due_at, near_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7, $7, $8, true, $9, $9, $10)`,
			id, wsID, v.UserID, in.RecipientID, body, itemID, now, kind, due, nearAt(clock, now, due)); err != nil {
			return err
		}
		if err := addStep(ctx, tx, wsID, id, &v.UserID, StepSent, now, &due, nil); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, v.UserID, EntityMemberRequest, id, EventRequestCreated,
			map[string]any{"recipient_id": in.RecipientID})
	})
	if err != nil {
		return MemberRequest{}, err
	}
	return s.GetMemberRequest(ctx, v.UserID, id)
}

// MemberRequestFilter selects a page of the caller's requests.
type MemberRequestFilter struct {
	Box      string // "inbox" or "sent"
	OpenOnly bool
	Before   uuid.UUID // keyset cursor (ids are time-ordered); uuid.Nil: newest
	Limit    int
}

// ListMemberRequests returns the caller's requests of one box across their
// workspaces, newest first, and the cursor of the next page (uuid.Nil: last).
func (s *Store) ListMemberRequests(ctx context.Context, userID uuid.UUID, f MemberRequestFilter) ([]MemberRequest, uuid.UUID, error) {
	limit := min(max(f.Limit, 1), maxRequestPage)
	cond := ` WHERE r.recipient_id = $1`
	if f.Box == "sent" {
		cond = ` WHERE r.sender_id = $1`
	}
	if f.OpenOnly {
		cond += ` AND r.status IN ` + requestOpenStatuses
	}
	args := []any{userID, limit + 1}
	if f.Before != uuid.Nil {
		cond += ` AND r.id < $3`
		args = append(args, f.Before)
	}
	rows, err := s.pool.Query(ctx, memberRequestSelect+cond+` ORDER BY r.id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, uuid.Nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (MemberRequest, error) { return scanMemberRequest(r) })
	if err != nil {
		return nil, uuid.Nil, err
	}
	next := uuid.Nil
	if len(list) > limit {
		list = list[:limit]
		next = list[len(list)-1].ID
	}
	if list == nil {
		list = []MemberRequest{}
	}
	return list, next, nil
}

// MemberRequestCounts are the badges of "My requests": open requests sent to
// the caller and how many of those are unopened, and sent ones with an
// unopened answer. Each is capped at UnreadCountCap.
type MemberRequestCounts struct {
	InboxOpen   int `json:"inbox_open"`
	InboxUnseen int `json:"inbox_unseen"`
	SentUnseen  int `json:"sent_unseen"`
}

// CountMemberRequests returns the caller's request badges.
func (s *Store) CountMemberRequests(ctx context.Context, userID uuid.UUID) (MemberRequestCounts, error) {
	var c MemberRequestCounts
	err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM (SELECT 1 FROM member_requests r JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		  WHERE r.recipient_id = $1 AND r.status IN `+requestOpenStatuses+` LIMIT $2) t),
		(SELECT count(*) FROM (SELECT 1 FROM member_requests r JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		  WHERE r.recipient_id = $1 AND r.status IN `+requestOpenStatuses+` AND r.recipient_seen_at IS NULL LIMIT $2) t),
		(SELECT count(*) FROM (SELECT 1 FROM member_requests r JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		  WHERE r.sender_id = $1 AND (r.replied_at IS NOT NULL OR r.done_at IS NOT NULL)
		    AND (r.sender_seen_at IS NULL OR r.sender_seen_at < greatest(r.replied_at, r.done_at)) LIMIT $2) t)`,
		userID, UnreadCountCap).Scan(&c.InboxOpen, &c.InboxUnseen, &c.SentUnseen)
	return c, err
}

// MarkMemberRequestSeen records that the caller opened a request, and marks
// their notifications about it read.
func (s *Store) MarkMemberRequestSeen(ctx context.Context, userID, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		// The recipient's first open is the "seen" step (ADR-0126).
		var ws uuid.UUID
		var first *time.Time
		err := tx.QueryRow(ctx, `WITH old AS (SELECT id, first_seen_at FROM member_requests
				WHERE id = $2 AND (sender_id = $1 OR recipient_id = $1) FOR UPDATE)
			UPDATE member_requests r SET
			recipient_seen_at = CASE WHEN r.recipient_id = $1 THEN now() ELSE r.recipient_seen_at END,
			first_seen_at     = CASE WHEN r.recipient_id = $1 AND r.tracked THEN COALESCE(r.first_seen_at, now()) ELSE r.first_seen_at END,
			sender_seen_at    = CASE WHEN r.sender_id = $1 THEN now() ELSE r.sender_seen_at END
			FROM old WHERE r.id = old.id
			RETURNING r.workspace_id, CASE WHEN old.first_seen_at IS NULL THEN r.first_seen_at END`, userID, id).Scan(&ws, &first)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if first != nil {
			if err := addStep(ctx, tx, ws, id, &userID, StepSeen, *first, nil, nil); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE notifications SET read_at = now()
			WHERE recipient_id = $1 AND request_id = $2 AND read_at IS NULL`, userID, id)
		return err
	})
}

// RequestAnswer is the recipient's answer: a reply (replacing an earlier
// one), "done", or both at once.
type RequestAnswer struct {
	Reply *string
	Done  bool
	// LateReason is required when a tracked request is resolved late.
	LateReason *string
}

// lockRequest locks a request of an active workspace the caller is party to.
func lockRequest(ctx context.Context, tx pgx.Tx, userID, id uuid.UUID) (wsID, sender, recipient uuid.UUID, status string, err error) {
	err = tx.QueryRow(ctx, `SELECT r.workspace_id, r.sender_id, r.recipient_id, r.status FROM member_requests r
		JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
		WHERE r.id = $1 AND (r.sender_id = $2 OR r.recipient_id = $2) FOR UPDATE OF r`, id, userID).
		Scan(&wsID, &sender, &recipient, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

// AnswerMemberRequest records the recipient's reply and/or marks the request
// done; the sender is notified once (done wins over replied). Only the
// recipient answers; marking a done request done again changes nothing.
func (s *Store) AnswerMemberRequest(ctx context.Context, userID, id uuid.UUID, a RequestAnswer) (MemberRequest, error) {
	var reply *string
	if a.Reply != nil {
		r, err := text("reply", *a.Reply, 1, maxRequestText)
		if err != nil {
			return MemberRequest{}, err
		}
		reply = &r
	}
	if reply == nil && !a.Done {
		return MemberRequest{}, invalid("reply", "give a reply, mark it done, or both")
	}
	var reason *string
	if a.LateReason != nil && *a.LateReason != "" {
		r, err := text("late_reason", *a.LateReason, 1, maxLateReason)
		if err != nil {
			return MemberRequest{}, err
		}
		reason = &r
	}
	return s.requestChange(ctx, userID, id, func(tx pgx.Tx, r reqState, now time.Time) error {
		if r.recipient != userID {
			return ErrForbidden // the sender cannot answer their own request
		}
		done := a.Done && requestIsOpen(r.status)
		if reply == nil && !done {
			return nil // already done: nothing to change
		}
		if reply != nil {
			if _, err := tx.Exec(ctx, `UPDATE member_requests SET reply = $2, replied_at = $3, recipient_seen_at = $3,
					first_seen_at = CASE WHEN tracked THEN COALESCE(first_seen_at, $3) ELSE first_seen_at END, updated_at = now()
				WHERE id = $1`, id, reply, now); err != nil {
				return err
			}
			if r.firstSeen == nil && r.tracked {
				if err := addStep(ctx, tx, r.ws, id, &userID, StepSeen, now, nil, nil); err != nil {
					return err
				}
				r.firstSeen = &now
			}
			if err := addStep(ctx, tx, r.ws, id, &userID, StepReplied, now, nil, nil); err != nil {
				return err
			}
		}
		action := EventRequestReplied
		if done {
			action = EventRequestDone
			if err := resolve(ctx, tx, r, id, userID, now, reason); err != nil {
				return err
			}
		}
		return appendEvent(ctx, tx, r.ws, userID, EntityMemberRequest, id, action,
			map[string]any{"recipient_id": r.recipient, "replied": reply != nil})
	})
}

// DeleteMemberRequest withdraws a request; only its sender may. Its
// notifications go with it.
func (s *Store) DeleteMemberRequest(ctx context.Context, userID, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		wsID, sender, recipient, status, err := lockRequest(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if sender != userID {
			return ErrForbidden
		}
		// A tracked request is withdrawn only before the recipient takes it:
		// later it is part of their record (ADR-0126).
		var tracked bool
		if err := tx.QueryRow(ctx, `SELECT tracked FROM member_requests WHERE id = $1`, id).Scan(&tracked); err != nil {
			return err
		}
		if tracked && status != RequestOpen {
			return &ConflictError{Code: "request_in_progress", Message: "an accepted or resolved request cannot be withdrawn"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM member_requests WHERE id = $1`, id); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, userID, EntityMemberRequest, id, EventRequestDeleted,
			map[string]any{"recipient_id": recipient})
	})
}

// MemberRequestMail is what the new-request mail needs (ADR-0119).
type MemberRequestMail struct {
	SenderName string
	Body       string
}

// MemberRequestForMail reads a request for its mail; ErrNotFound once it
// was withdrawn.
func (s *Store) MemberRequestForMail(ctx context.Context, id uuid.UUID) (MemberRequestMail, error) {
	var m MemberRequestMail
	err := s.pool.QueryRow(ctx, `SELECT u.display_name, r.body FROM member_requests r JOIN users u ON u.id = r.sender_id
		WHERE r.id = $1`, id).Scan(&m.SenderName, &m.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// createRequestNotifications writes the one notification a request event
// gives: the new request to its recipient, a reply or "done" to its sender.
// Nobody is notified of their own action, and the person must still be an
// active member.
func createRequestNotifications(ctx context.Context, tx pgx.Tx, e Event) (int, error) {
	var sender, recipient uuid.UUID
	err := tx.QueryRow(ctx, `SELECT sender_id, recipient_id FROM member_requests WHERE workspace_id = $1 AND id = $2`,
		e.WorkspaceID, e.EntityID).Scan(&sender, &recipient)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil // withdrawn since
	}
	if err != nil {
		return 0, err
	}
	to, kind := sender, ""
	switch e.Action {
	case EventRequestCreated:
		to, kind = recipient, NotifyRequest
	case EventRequestReplied:
		kind = NotifyRequestReplied
	case EventRequestDone:
		kind = NotifyRequestDone
	case EventRequestAccepted:
		kind = NotifyRequestAccepted
	case EventRequestDueProposed:
		kind = NotifyRequestDueProposed
	case EventRequestWaiting:
		kind = NotifyRequestWaiting
	case EventRequestProposalAnswered:
		to, kind = recipient, NotifyRequestProposalAnswered
	case EventRequestDueChanged:
		to, kind = recipient, NotifyRequestDueChanged
	case EventRequestReopened:
		to, kind = recipient, NotifyRequestReopened
	case EventRequestConfirmed:
		to, kind = recipient, NotifyRequestConfirmed
	case EventRequestDueNear:
		to, kind = recipient, NotifyRequestDueNear
	case EventRequestOverdue:
		to, kind = recipient, NotifyRequestOverdue
	case EventRequestResumed:
		// Whoever ended the wait tells the other one.
		to, kind = recipient, NotifyRequestResumed
		if e.ActorID != nil && *e.ActorID == recipient {
			to = sender
		}
	default:
		return 0, nil
	}
	if e.ActorID != nil && *e.ActorID == to {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO notifications (workspace_id, recipient_id, event_id, kind, request_id, actor_id)
		SELECT $1, u.id, $2, $3, $4, $5 FROM users u
		JOIN workspace_members m ON m.workspace_id = $1 AND m.user_id = u.id
		WHERE u.id = $6 AND u.is_active
		ON CONFLICT (event_id, recipient_id) DO NOTHING`,
		e.WorkspaceID, e.ID, kind, e.EntityID, e.ActorID, to)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
