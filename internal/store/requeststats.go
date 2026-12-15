package store

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/worktime"
)

// Request performance (ADR-0127): per recipient, how many tracked requests
// they received and resolved in a period, how many are open or overdue now,
// the share resolved on time, and their first response and resolution times
// in working minutes. Only tracked requests count (ADR-0126). Admins see
// every member; a member sees only their own row. Nobody reads request text
// here.

const (
	// maxStatsDays bounds a period.
	maxStatsDays = 400
	// maxStatsRequests bounds the requests one person's drill-down lists.
	maxStatsRequests = 1000
)

// StatsPeriod is a range of workspace-local dates, both included.
type StatsPeriod struct {
	From, To time.Time // dates (UTC midnight of the local date)
}

// ParseStatsPeriod reads from/to as YYYY-MM-DD.
func ParseStatsPeriod(from, to string) (StatsPeriod, error) {
	f, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return StatsPeriod{}, invalid("from", "must be a date YYYY-MM-DD")
	}
	t, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return StatsPeriod{}, invalid("to", "must be a date YYYY-MM-DD")
	}
	if t.Before(f) {
		return StatsPeriod{}, invalid("to", "must not be before from")
	}
	if t.Sub(f).Hours()/24 >= maxStatsDays {
		return StatsPeriod{}, invalid("to", "the period can be at most %d days", maxStatsDays)
	}
	return StatsPeriod{From: f, To: t}, nil
}

// bounds are the instants [start, end) of the period in loc.
func (p StatsPeriod) bounds(loc *time.Location) (time.Time, time.Time) {
	start := time.Date(p.From.Year(), p.From.Month(), p.From.Day(), 0, 0, 0, 0, loc)
	end := time.Date(p.To.Year(), p.To.Month(), p.To.Day()+1, 0, 0, 0, 0, loc)
	return start, end
}

// RequestStatsRow is one person's numbers. Percentages and times are nil
// when there is nothing to measure. Times are working minutes.
type RequestStatsRow struct {
	UserID         uuid.UUID `json:"user_id"`
	DisplayName    string    `json:"display_name"`
	Received       int       `json:"received"`
	Resolved       int       `json:"resolved"`
	Open           int       `json:"open"`
	OverdueNow     int       `json:"overdue_now"`
	OnTime         int       `json:"on_time"`
	Late           int       `json:"late"`
	Excused        int       `json:"excused"`
	Reopened       int       `json:"reopened"`
	OnTimePct      *float64  `json:"on_time_pct"`
	ResponseMedian *int      `json:"response_median"`
	ResponseAvg    *int      `json:"response_avg"`
	ResolutionMed  *int      `json:"resolution_median"`
	ResolutionAvg  *int      `json:"resolution_avg"`
	PausedMinutes  int       `json:"paused_minutes"`
	// Pauses counts the waits of the resolves (ADR-0128, admins see them).
	Pauses int `json:"pauses"`
	// Score parts (ADR-0128): first responses within the kind's norm out
	// of those measured, resolves not reopened, and the weighted score
	// (empty below MinScoredResolves resolves).
	ResponseInNorm   int      `json:"response_in_norm"`
	ResponseMeasured int      `json:"response_measured"`
	ResponsePct      *float64 `json:"response_pct"`
	QualityPct       *float64 `json:"quality_pct"`
	Score            *float64 `json:"score"`
	responses, ress  []int
}

// RequestStats is the panel: the period, the totals and one row per member.
type RequestStats struct {
	From     string            `json:"from"`
	To       string            `json:"to"`
	Timezone string            `json:"timezone"`
	Total    RequestStatsRow   `json:"total"`
	Rows     []RequestStatsRow `json:"rows"`
	// Settings are the weights and norms the scores used; MinResolved is
	// the fewest resolves that get a score.
	Settings    ScoreSettings `json:"score_settings"`
	MinResolved int           `json:"min_resolved"`
}

// statReq is one tracked request with what the numbers need.
type statReq struct {
	id, sender, recipient            uuid.UUID
	senderName, recipientName        string
	kind, status                     string
	created                          time.Time
	due, effDue                      *time.Time
	firstSeen, accepted, done, confd *time.Time
	firstReply                       *time.Time
	lateMin                          *int
	lateReason                       *string
	excused                          bool
	reopens                          int
	pauses                           []pauseSpan
}

type pauseSpan struct {
	from time.Time
	to   *time.Time
}

func (r *statReq) open() bool { return requestIsOpen(r.status) }

// pausedWork is the working time of the request's pauses up to now.
func (r *statReq) pausedWork(c worktime.Clock, now time.Time) time.Duration {
	var sum time.Duration
	for _, p := range r.pauses {
		end := now
		if p.to != nil {
			end = *p.to
		}
		sum += c.Between(p.from, end)
	}
	return sum
}

// firstResponse is the first of accepting, replying or resolving.
func (r *statReq) firstResponse() *time.Time {
	var out *time.Time
	for _, t := range []*time.Time{r.accepted, r.firstReply, r.done} {
		if t != nil && (out == nil || t.Before(*out)) {
			out = t
		}
	}
	return out
}

func (r *statReq) overdueNow(now time.Time) bool {
	return (r.status == RequestOpen || r.status == RequestAccepted) && r.effDue != nil && !now.Before(*r.effDue)
}

// loadStatReqs reads the tracked requests of a workspace that the period
// touches: sent or resolved in it, or open now; for one recipient when
// recipient is not uuid.Nil.
func loadStatReqs(ctx context.Context, q querier, wsID, recipient uuid.UUID, start, end time.Time, limit int) ([]*statReq, error) {
	rows, err := q.Query(ctx, `SELECT r.id, r.sender_id, su.display_name, r.recipient_id, ru.display_name, r.kind, r.status,
			r.created_at, r.due_at, r.effective_due_at, r.first_seen_at, r.accepted_at, r.done_at, r.confirmed_at,
			(SELECT min(e.at) FROM member_request_events e WHERE e.request_id = r.id AND e.action = 'replied'),
			r.late_minutes, r.late_reason, r.excused_at IS NOT NULL, r.reopen_count
		FROM member_requests r
		JOIN users su ON su.id = r.sender_id
		JOIN users ru ON ru.id = r.recipient_id
		WHERE r.workspace_id = $1 AND r.tracked
		  AND ($2::uuid IS NULL OR r.recipient_id = $2)
		  AND ((r.created_at >= $3 AND r.created_at < $4) OR (r.done_at >= $3 AND r.done_at < $4)
		       OR r.status IN `+requestOpenStatuses+`)
		ORDER BY r.created_at DESC, r.id LIMIT $5`, wsID, nilUUID(recipient), start, end, limit)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*statReq, error) {
		r := &statReq{}
		return r, row.Scan(&r.id, &r.sender, &r.senderName, &r.recipient, &r.recipientName, &r.kind, &r.status,
			&r.created, &r.due, &r.effDue, &r.firstSeen, &r.accepted, &r.done, &r.confd, &r.firstReply,
			&r.lateMin, &r.lateReason, &r.excused, &r.reopens)
	})
	if err != nil || len(list) == 0 {
		return list, err
	}
	byID := make(map[uuid.UUID]*statReq, len(list))
	ids := make([]uuid.UUID, len(list))
	for i, r := range list {
		byID[r.id], ids[i] = r, r.id
	}
	prow, err := q.Query(ctx, `SELECT request_id, started_at, ended_at FROM member_request_pauses
		WHERE request_id = ANY($1) ORDER BY started_at`, ids)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	var p pauseSpan
	_, err = pgx.ForEachRow(prow, []any{&id, &p.from, &p.to}, func() error {
		r := byID[id]
		r.pauses = append(r.pauses, pauseSpan{from: p.from, to: p.to})
		return nil
	})
	return list, err
}

func nilUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func inRange(t *time.Time, start, end time.Time) bool {
	return t != nil && !t.Before(start) && t.Before(end)
}

// add counts one request into a row.
func (row *RequestStatsRow) add(r *statReq, c worktime.Clock, set ScoreSettings, start, end, now time.Time) {
	if !r.created.Before(start) && r.created.Before(end) {
		row.Received++
		row.scoreResponse(r, c, set, now)
		if fr := r.firstResponse(); fr != nil {
			row.responses = append(row.responses, int(c.Between(r.created, *fr)/time.Minute))
		}
	}
	if r.open() {
		row.Open++
		if r.overdueNow(now) {
			row.OverdueNow++
		}
	}
	if !r.open() && inRange(r.done, start, end) {
		row.Resolved++
		switch {
		case r.lateMin == nil || *r.lateMin == 0:
			row.OnTime++
		case r.excused:
			row.OnTime++
			row.Excused++
		default:
			row.Late++
		}
		if r.reopens > 0 {
			row.Reopened++
		}
		paused := r.pausedWork(c, *r.done)
		row.ress = append(row.ress, int((c.Between(r.created, *r.done)-paused)/time.Minute))
		row.PausedMinutes += int(paused / time.Minute)
		row.Pauses += len(r.pauses)
	}
}

// finish computes the percentages, times and the score.
func (row *RequestStatsRow) finish(set ScoreSettings) {
	row.OnTimePct = pct(row.OnTime, row.Resolved)
	row.ResponseMedian, row.ResponseAvg = medianAvg(row.responses)
	row.ResolutionMed, row.ResolutionAvg = medianAvg(row.ress)
	row.score(set)
}

// medianAvg of working minutes; the median of an even count is the mean of
// the two middle values, rounded down.
func medianAvg(v []int) (*int, *int) {
	if len(v) == 0 {
		return nil, nil
	}
	s := slices.Clone(v)
	slices.Sort(s)
	m := s[len(s)/2]
	if len(s)%2 == 0 {
		m = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	sum := 0
	for _, x := range s {
		sum += x
	}
	a := sum / len(s)
	return &m, &a
}

// RequestStatsFor computes the panel for a period. With only set, the rows
// hold that member alone (their own numbers) and the totals are theirs.
func (s *Store) RequestStatsFor(ctx context.Context, wsID uuid.UUID, p StatsPeriod, only uuid.UUID, now time.Time) (RequestStats, error) {
	c, err := loadClock(ctx, s.pool, wsID)
	if err != nil {
		return RequestStats{}, err
	}
	set, err := s.GetScoreSettings(ctx, wsID)
	if err != nil {
		return RequestStats{}, err
	}
	start, end := p.bounds(c.Loc)
	out := RequestStats{From: p.From.Format(time.DateOnly), To: p.To.Format(time.DateOnly), Timezone: c.Loc.String(),
		Rows: []RequestStatsRow{}, Settings: set, MinResolved: MinScoredResolves}
	// Every active member who may receive requests has a row, zeros included.
	mrows, err := s.pool.Query(ctx, `SELECT u.id, u.display_name FROM workspace_members m
		JOIN users u ON u.id = m.user_id AND u.is_active
		WHERE m.workspace_id = $1 AND m.role <> 'guest' AND ($2::uuid IS NULL OR u.id = $2)
		ORDER BY u.display_name, u.id`, wsID, nilUUID(only))
	if err != nil {
		return RequestStats{}, err
	}
	members, err := pgx.CollectRows(mrows, func(r pgx.CollectableRow) (RequestStatsRow, error) {
		var row RequestStatsRow
		return row, r.Scan(&row.UserID, &row.DisplayName)
	})
	if err != nil {
		return RequestStats{}, err
	}
	idx := make(map[uuid.UUID]int, len(members))
	for i, m := range members {
		idx[m.UserID] = i
	}
	reqs, err := loadStatReqs(ctx, s.pool, wsID, only, start, end, 1<<30)
	if err != nil {
		return RequestStats{}, err
	}
	for _, r := range reqs {
		i, ok := idx[r.recipient]
		if !ok {
			continue // left the workspace or became a guest
		}
		members[i].add(r, c, set, start, end, now)
		out.Total.add(r, c, set, start, end, now)
	}
	for i := range members {
		members[i].finish(set)
	}
	out.Total.finish(set)
	out.Rows = members
	return out, nil
}

// StatsRequest is one request of a person's drill-down: times, parties,
// deadline, lateness and the timeline, never the text. Party tells whether
// the viewer is its sender or recipient (then they may open it).
type StatsRequest struct {
	ID                string         `json:"id"`
	Sender            CommentAuthor  `json:"sender"`
	Recipient         CommentAuthor  `json:"recipient"`
	Kind              string         `json:"kind"`
	Status            string         `json:"status"`
	CreatedAt         time.Time      `json:"created_at"`
	DueAt             *time.Time     `json:"due_at"`
	EffectiveDueAt    *time.Time     `json:"effective_due_at"`
	FirstSeenAt       *time.Time     `json:"first_seen_at"`
	AcceptedAt        *time.Time     `json:"accepted_at"`
	DoneAt            *time.Time     `json:"done_at"`
	ConfirmedAt       *time.Time     `json:"confirmed_at"`
	ResponseMinutes   *int           `json:"response_minutes"`
	ResolutionMinutes *int           `json:"resolution_minutes"`
	PausedMinutes     int            `json:"paused_minutes"`
	Overdue           bool           `json:"overdue"`
	LateMinutes       *int           `json:"late_minutes"`
	LateReason        *string        `json:"late_reason"`
	Excused           bool           `json:"excused"`
	ReopenCount       int            `json:"reopen_count"`
	Party             bool           `json:"party"`
	Steps             []RequestStep  `json:"steps"`
	Pauses            []RequestPause `json:"pauses"`
}

// RequestStatsDetail lists one recipient's tracked requests the period
// touches (sent or resolved in it, or open now), newest first, with their
// timelines.
func (s *Store) RequestStatsDetail(ctx context.Context, wsID, recipient, viewer uuid.UUID, p StatsPeriod, now time.Time) ([]StatsRequest, error) {
	c, err := loadClock(ctx, s.pool, wsID)
	if err != nil {
		return nil, err
	}
	start, end := p.bounds(c.Loc)
	reqs, err := loadStatReqs(ctx, s.pool, wsID, recipient, start, end, maxStatsRequests)
	if err != nil {
		return nil, err
	}
	out := make([]StatsRequest, 0, len(reqs))
	for _, r := range reqs {
		sr := StatsRequest{
			ID: r.id.String(), Sender: CommentAuthor{ID: r.sender, DisplayName: r.senderName},
			Recipient: CommentAuthor{ID: r.recipient, DisplayName: r.recipientName},
			Kind:      r.kind, Status: r.status, CreatedAt: r.created, DueAt: r.due, EffectiveDueAt: r.effDue,
			FirstSeenAt: r.firstSeen, AcceptedAt: r.accepted, DoneAt: r.done, ConfirmedAt: r.confd,
			Overdue: r.overdueNow(now), LateMinutes: r.lateMin, LateReason: r.lateReason, Excused: r.excused,
			ReopenCount: r.reopens, Party: viewer == r.sender || viewer == r.recipient,
		}
		if fr := r.firstResponse(); fr != nil {
			m := int(c.Between(r.created, *fr) / time.Minute)
			sr.ResponseMinutes = &m
		}
		stop := now
		if r.done != nil && !r.open() {
			stop = *r.done
			paused := r.pausedWork(c, stop)
			m := int((c.Between(r.created, stop) - paused) / time.Minute)
			sr.ResolutionMinutes = &m
		}
		sr.PausedMinutes = int(r.pausedWork(c, stop) / time.Minute)
		sr.Steps, sr.Pauses = []RequestStep{}, make([]RequestPause, 0, len(r.pauses))
		for _, p := range r.pauses {
			e := now
			if p.to != nil {
				e = *p.to
			}
			sr.Pauses = append(sr.Pauses, RequestPause{StartedAt: p.from, EndedAt: p.to, WorkMinutes: int(c.Between(p.from, e) / time.Minute)})
		}
		out = append(out, sr)
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(reqs))
	pos := make(map[uuid.UUID]int, len(reqs))
	for i, r := range reqs {
		ids[i], pos[r.id] = r.id, i
	}
	rows, err := s.pool.Query(ctx, `SELECT e.request_id, e.action, e.at, e.actor_id, u.display_name, e.due_at, e.prev_due_at
		FROM member_request_events e LEFT JOIN users u ON u.id = e.actor_id
		WHERE e.request_id = ANY($1) ORDER BY e.at, e.id`, ids)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	var st RequestStep
	_, err = pgx.ForEachRow(rows, []any{&id, &st.Action, &st.At, &st.ActorID, &st.ActorName, &st.DueAt, &st.PrevDueAt}, func() error {
		i := pos[id]
		out[i].Steps = append(out[i].Steps, st)
		return nil
	})
	return out, err
}
