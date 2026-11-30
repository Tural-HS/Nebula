package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// jsonString is s as a JSON string value.
func jsonString(s string) json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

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
// yet. A rule with a status field (ADR-0071) instead announces such a date
// every day, past the date too, while the item is open and its status field
// is not the rule's Done choice, and sets the status field to Pending. A
// date seen for the first time is announced even if the status field still
// says Done: that Done belongs to the previous date. Returns the number of
// events.
func (s *Store) EmitDateDueReminders(ctx context.Context) (int, error) {
	ctx = withSystem(ctx)
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH due AS (
				SELECT r.workspace_id, r.project_id, COALESCE(r.remind_project, r.project_id) AS notify, r.remind_email,
					rule->>'field' AS field, (rule->>'days')::int AS days, (now() AT TIME ZONE w.timezone)::date AS today,
					COALESCE(rule->>'status_field', '') AS status_field, COALESCE(rule->>'pending', '') AS pending,
					COALESCE(rule->>'done', '') AS done
				FROM project_rules r
				JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
				JOIN projects p ON p.id = r.project_id AND p.archived_at IS NULL
				CROSS JOIN LATERAL jsonb_array_elements(r.reminders) AS rule
				WHERE jsonb_array_length(r.reminders) > 0
				  AND (now() AT TIME ZONE w.timezone)::time >= make_time(COALESCE(w.overdue_digest_hour, $1), w.overdue_digest_minute, 0)
			), cand AS (
				SELECT i.id AS item_id, d.field, (i.fields->>d.field)::date AS due, d.today,
					CASE WHEN d.status_field = '' THEN '-infinity'::date ELSE d.today END AS day,
					d.status_field, d.pending,
					NOT EXISTS (SELECT 1 FROM date_reminder_runs x
						WHERE x.item_id = i.id AND x.field_key = d.field AND x.due = (i.fields->>d.field)::date) AS first
				FROM due d
				JOIN items i ON i.workspace_id = d.workspace_id AND i.project_id = d.project_id AND i.deleted_at IS NULL
				JOIN statuses st ON st.id = i.status_id
				-- A strict YYYY-MM-DD text, so the cast below never fails on an odd value.
				WHERE jsonb_typeof(i.fields->d.field) = 'string' AND (i.fields->>d.field) ~ '^\d{4}-\d{2}-\d{2}$'
				  AND (i.fields->>d.field)::date <= d.today + d.days
				  AND (CASE WHEN d.status_field = '' THEN (i.fields->>d.field)::date >= d.today
					ELSE st.category NOT IN ('done', 'canceled') AND (COALESCE(i.fields->>d.status_field, '') <> d.done
						OR NOT EXISTS (SELECT 1 FROM date_reminder_runs x
							WHERE x.item_id = i.id AND x.field_key = d.field AND x.due = (i.fields->>d.field)::date)) END)
			), hits AS (
				INSERT INTO date_reminder_runs (item_id, field_key, due, day)
				SELECT item_id, field, due, day FROM cand
				ON CONFLICT DO NOTHING
				RETURNING item_id, field_key, due
			)
			SELECT h.item_id, i.workspace_id, i.project_id, i.number, h.field_key, f.name, h.due::text, h.due - c.today, c.day::text,
				d.notify, d.remind_email, c.status_field, c.pending,
				c.status_field <> '' AND COALESCE(i.fields->>c.status_field, '') <> c.pending
			FROM hits h
			JOIN cand c ON c.item_id = h.item_id AND c.field = h.field_key
			JOIN items i ON i.id = h.item_id
			JOIN due d ON d.project_id = i.project_id AND d.field = h.field_key
			JOIN field_definitions f ON f.workspace_id = i.workspace_id AND f.key = h.field_key
			ORDER BY i.workspace_id, h.due, i.number
			LIMIT $2`, reminderHour, maxRemindersPerDay)
		if err != nil {
			return err
		}
		type hit struct {
			item, ws, project    uuid.UUID
			number               int64
			field, name, date    string
			left                 int
			day                  string
			notify               uuid.UUID
			email                *string
			statusField, pending string
			setPending           bool
		}
		hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hit, error) {
			var h hit
			return h, r.Scan(&h.item, &h.ws, &h.project, &h.number, &h.field, &h.name, &h.date, &h.left, &h.day,
				&h.notify, &h.email, &h.statusField, &h.pending, &h.setPending)
		})
		if err != nil {
			return err
		}
		for _, h := range hits {
			if h.setPending {
				if err := setReminderPending(ctx, tx, h.ws, h.project, h.item, h.number, h.statusField, h.pending); err != nil {
					return err
				}
			}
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
				m = &DateReminderMail{WorkspaceID: h.ws, To: *h.email, key: "drm:" + h.item.String() + ":" + h.field + ":" + h.date + ":" + h.day}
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

// setReminderPending sets an item's renewal status field to Pending
// (ADR-0071) as a system edit, with its own item.updated event and history
// entry. It runs in a savepoint: an item the edit cannot touch (e.g. one
// locked by a pending approval) keeps its value and still gets its reminder.
func setReminderPending(ctx context.Context, tx pgx.Tx, ws, project, item uuid.UUID, number int64, field, pending string) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	p := UpdateItemParams{WorkspaceID: ws, ProjectID: project, Number: number,
		Fields: opt.Of(map[string]json.RawMessage{field: jsonString(pending)})}
	err = sp.QueryRow(ctx, `SELECT version FROM items WHERE id = $1`, item).Scan(&p.Version)
	if err == nil {
		var in checkedUpdate
		if in, err = checkUpdate(p); err == nil {
			_, _, err = updateItemTx(ctx, sp, p, in, nil)
		}
	}
	if err != nil {
		var ve *ValidationError
		var ce *ConflictError
		if errors.As(err, &ve) || errors.As(err, &ce) || errors.Is(err, ErrNotFound) {
			return sp.Rollback(ctx)
		}
		_ = sp.Rollback(ctx)
		return err
	}
	return sp.Commit(ctx)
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
