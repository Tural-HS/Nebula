package store

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// flagRunKey is the date_reminder_runs field key of a day's flag reminder
// (ADR-0133); field keys never start with '#'.
const flagRunKey = "#flags"

// ReminderKindFlags marks an item.date_reminder event or mail line that
// announces unticked boolean fields (ADR-0133) rather than a date.
const ReminderKindFlags = "flags"

// EmitFlagReminders announces, once a day after the workspace's digest time
// (else reminderHour), every live open item of a project with a flag
// reminder whose item type carries one of its boolean fields and has it not
// ticked (ADR-0133). Every day counts, days off too. Each announcement is an
// item.date_reminder event (kind "flags", the missing fields' names) and a
// line in one mail per project and run to the project's reminder address.
// Returns the number of events.
func (s *Store) EmitFlagReminders(ctx context.Context) (int, error) {
	ctx = withSystem(ctx)
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH r AS (
				SELECT r.workspace_id, r.project_id, COALESCE(r.remind_project, r.project_id) AS notify, r.remind_email,
					r.flag_reminder->>'notify' AS mode, (now() AT TIME ZONE w.timezone)::date AS today,
					ARRAY(SELECT jsonb_array_elements_text(r.flag_reminder->'fields')) AS keys
				FROM project_rules r
				JOIN workspaces w ON w.id = r.workspace_id AND w.archived_at IS NULL
				JOIN projects p ON p.id = r.project_id AND p.archived_at IS NULL
				WHERE r.flag_reminder IS NOT NULL
				  AND (now() AT TIME ZONE w.timezone)::time >= make_time(COALESCE(w.overdue_digest_hour, $1), w.overdue_digest_minute, 0)
			), cand AS (
				SELECT i.id AS item_id, i.workspace_id, i.project_id, i.number, r.notify, r.remind_email, r.mode, r.today, m.names
				FROM r
				JOIN items i ON i.workspace_id = r.workspace_id AND i.project_id = r.project_id AND i.deleted_at IS NULL
				JOIN statuses st ON st.id = i.status_id AND st.category NOT IN ('done', 'canceled')
				-- The configured fields this item's type carries and has not ticked, in the configured order.
				CROSS JOIN LATERAL (
					SELECT array_agg(f.name ORDER BY k.ord) AS names
					FROM unnest(r.keys) WITH ORDINALITY AS k(key, ord)
					JOIN field_definitions f ON f.workspace_id = i.workspace_id AND f.key = k.key
						AND f.archived_at IS NULL AND f.field_type = 'boolean'
					JOIN item_type_fields t ON t.item_type_id = i.item_type_id AND t.field_id = f.id
					WHERE COALESCE(i.fields->k.key, 'null'::jsonb) <> 'true'::jsonb
				) m
				WHERE m.names IS NOT NULL
				  AND NOT EXISTS (SELECT 1 FROM date_reminder_runs x
					WHERE x.item_id = i.id AND x.field_key = '`+flagRunKey+`' AND x.due = r.today AND x.day = r.today)
				-- Bounded before the insert, so an item past the bound is not
				-- marked as announced: the next tick takes it.
				ORDER BY i.workspace_id, i.project_id, i.number
				LIMIT $2
			), hits AS (
				INSERT INTO date_reminder_runs (item_id, field_key, due, day)
				SELECT item_id, '`+flagRunKey+`', today, today FROM cand
				ON CONFLICT DO NOTHING
				RETURNING item_id
			)
			SELECT c.item_id, c.workspace_id, c.project_id, c.notify, c.remind_email, c.mode, c.today::text, c.names
			FROM hits h JOIN cand c ON c.item_id = h.item_id
			ORDER BY c.workspace_id, c.project_id, c.number`, reminderHour, maxRemindersPerDay)
		if err != nil {
			return err
		}
		type hit struct {
			item, ws, project, notify uuid.UUID
			email                     *string
			mode, today               string
			names                     []string
		}
		hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hit, error) {
			var h hit
			return h, r.Scan(&h.item, &h.ws, &h.project, &h.notify, &h.email, &h.mode, &h.today, &h.names)
		})
		if err != nil {
			return err
		}
		mails := map[uuid.UUID]*DateReminderMail{}
		var order []uuid.UUID
		for _, h := range hits {
			name := strings.Join(h.names, ", ")
			if err := appendEvent(ctx, tx, h.ws, uuid.Nil, "item", h.item, EventDateReminder, map[string]any{
				"kind": ReminderKindFlags, "field": flagRunKey, "field_name": name, "fields": h.names,
				"date": h.today, "days_left": 0, "notify": h.mode, "notify_project_id": h.notify,
			}); err != nil {
				return err
			}
			if h.email == nil {
				continue
			}
			m, ok := mails[h.project]
			if !ok {
				// The first item's run key is unique, so a retried tick never
				// queues the mail twice, and a later run the same day (a new
				// item) gets its own.
				m = &DateReminderMail{WorkspaceID: h.ws, To: *h.email, key: "frm:" + h.item.String() + ":" + h.today}
				mails[h.project] = m
				order = append(order, h.project)
			}
			m.Items = append(m.Items, DateReminderLine{ItemID: h.item, FieldName: name, Date: h.today, Kind: ReminderKindFlags})
		}
		n = len(hits)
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
