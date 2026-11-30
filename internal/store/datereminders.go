package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EventDateReminder is emitted once per item, date field and date when the
// date is a project's reminder lead time away (ADR-0069), e.g. a KASKO end
// date in seven days. It becomes in-app notifications for the viewers of the
// rule's notify project and goes to subscribed webhooks; the run's reminders
// are mailed together to the project's reminder address (ADR-0070).
const EventDateReminder = "item.date_reminder"

// EmitDateDueReminders announces the dates that came within their lead time:
// for every project with reminders, once the workspace's digest time (else
// reminderHour) has passed, each live item whose date in a reminder field is
// today or later and at most `days` away, and not announced for that date
// yet. Returns the number of events.
func (s *Store) EmitDateDueReminders(ctx context.Context) (int, error) {
	ctx = withSystem(ctx)
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH due AS (
				SELECT r.workspace_id, r.project_id, COALESCE(r.remind_project, r.project_id) AS notify, r.remind_email,
					rule->>'field' AS field, (rule->>'days')::int AS days, (now() AT TIME ZONE w.timezone)::date AS today
				FROM project_rules r
				JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
				JOIN projects p ON p.id = r.project_id AND p.archived_at IS NULL
				CROSS JOIN LATERAL jsonb_array_elements(r.reminders) AS rule
				WHERE jsonb_array_length(r.reminders) > 0
				  AND (now() AT TIME ZONE w.timezone)::time >= make_time(COALESCE(w.overdue_digest_hour, $1), w.overdue_digest_minute, 0)
			), hits AS (
				INSERT INTO date_reminder_runs (item_id, field_key, due)
				SELECT i.id, d.field, (i.fields->>d.field)::date
				FROM due d
				JOIN items i ON i.workspace_id = d.workspace_id AND i.project_id = d.project_id AND i.deleted_at IS NULL
				-- A strict YYYY-MM-DD text, so the cast below never fails on an odd value.
				WHERE jsonb_typeof(i.fields->d.field) = 'string' AND (i.fields->>d.field) ~ '^\d{4}-\d{2}-\d{2}$'
				  AND (i.fields->>d.field)::date BETWEEN d.today AND d.today + d.days
				ON CONFLICT DO NOTHING
				RETURNING item_id, field_key, due
			)
			SELECT h.item_id, i.workspace_id, h.field_key, f.name, h.due::text, h.due - d.today, d.notify, i.project_id, d.remind_email
			FROM hits h
			JOIN items i ON i.id = h.item_id
			JOIN due d ON d.project_id = i.project_id AND d.field = h.field_key
			JOIN field_definitions f ON f.workspace_id = i.workspace_id AND f.key = h.field_key
			ORDER BY i.workspace_id, h.due, i.number
			LIMIT $2`, reminderHour, maxRemindersPerDay)
		if err != nil {
			return err
		}
		type hit struct {
			item, ws          uuid.UUID
			field, name, date string
			left              int
			notify, project   uuid.UUID
			email             *string
		}
		hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hit, error) {
			var h hit
			return h, r.Scan(&h.item, &h.ws, &h.field, &h.name, &h.date, &h.left, &h.notify, &h.project, &h.email)
		})
		if err != nil {
			return err
		}
		for _, h := range hits {
			if err := appendEvent(ctx, tx, h.ws, uuid.Nil, "item", h.item, EventDateReminder, map[string]any{
				"field": h.field, "field_name": h.name, "date": h.date, "days_left": h.left, "notify_project_id": h.notify,
			}); err != nil {
				return err
			}
		}
		n = len(hits)
		// One message per project and run to its reminder address (ADR-0070),
		// listing every reminder of the run. The first reminder's run key
		// is unique, so a retried tick never queues the message twice.
		mails := map[uuid.UUID]*DateReminderMail{}
		var order []uuid.UUID
		for _, h := range hits {
			if h.email == nil {
				continue
			}
			m, ok := mails[h.project]
			if !ok {
				m = &DateReminderMail{WorkspaceID: h.ws, To: *h.email, key: "drm:" + h.item.String() + ":" + h.field + ":" + h.date}
				mails[h.project] = m
				order = append(order, h.project)
			}
			m.Items = append(m.Items, DateReminderLine{ItemID: h.item, FieldName: h.name, Date: h.date, DaysLeft: h.left})
		}
		for _, p := range order {
			m := mails[p]
			if err := enqueueJob(ctx, tx, JobDateReminderMail, m, 8, m.key); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}

// DateReminderMail is the payload of a JobDateReminderMail job.
type DateReminderMail struct {
	WorkspaceID uuid.UUID          `json:"workspace_id"`
	To          string             `json:"to"`
	Items       []DateReminderLine `json:"items"`
	key         string
}

// DateReminderLine is one reminder in a DateReminderMail.
type DateReminderLine struct {
	ItemID    uuid.UUID `json:"item_id"`
	FieldName string    `json:"field_name"`
	Date      string    `json:"date"`
	DaysLeft  int       `json:"days_left"`
}

// WorkspaceSlug returns a workspace's slug (for links in emails).
func (s *Store) WorkspaceSlug(ctx context.Context, wsID uuid.UUID) (string, error) {
	var slug string
	err := s.pool.QueryRow(ctx, `SELECT slug FROM workspaces WHERE id = $1`, wsID).Scan(&slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return slug, err
}
