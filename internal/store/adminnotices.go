package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Admin notices (ADR-0149): the workspace's admins hear in the app when a
// person changes a field marked "tell the admins" or deletes an item. What
// rules and the system change is not announced: one tick would otherwise
// ring once per rule that follows it.

// byPerson reports whether a person made the change directly.
func byPerson(e Event) bool {
	return e.ActorID != nil && e.RuleID == nil && e.Source != "automation" && e.Source != "system"
}

// changedFields returns the keys of the custom fields among an event's changes.
func changedFields(changes map[string]any) []string {
	var keys []string
	for k := range changes {
		if f, ok := strings.CutPrefix(k, "fields."); ok {
			keys = append(keys, f)
		}
	}
	return keys
}

// adminKind returns what an item.updated event is to the admins:
// NotifyItemDeleted, NotifyFieldChanged or "" (nothing).
func adminKind(ctx context.Context, tx pgx.Tx, e Event, projectID uuid.UUID, changes map[string]any) (string, error) {
	if !byPerson(e) {
		return "", nil
	}
	if status, ok := changes["status_id"].(map[string]any); ok {
		if to := payloadUUID(status["to"]); to != nil {
			var deleted bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects p JOIN statuses s ON s.id = $2 AND s.category = 'canceled'
				WHERE p.id = $1 AND p.strict_cancel)`, projectID, *to).Scan(&deleted); err != nil {
				return "", err
			}
			if deleted {
				return NotifyItemDeleted, nil
			}
		}
	}
	keys := changedFields(changes)
	if len(keys) == 0 {
		return "", nil
	}
	var marked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM field_definitions
		WHERE workspace_id = $1 AND key = ANY($2) AND archived_at IS NULL AND options @> '{"notify_admins": true}')`,
		e.WorkspaceID, keys).Scan(&marked); err != nil || !marked {
		return "", err
	}
	return NotifyFieldChanged, nil
}

// addAdmins adds the workspace's admins and owner with the given kind ("" adds nobody).
func addAdmins(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, kind string, add func(*uuid.UUID, string)) error {
	if kind == "" {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT user_id FROM workspace_members
		WHERE workspace_id = $1 AND role IN ('admin', 'owner') ORDER BY user_id LIMIT $2`, wsID, maxAnniversaryRecipients)
	if err != nil {
		return err
	}
	admins, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for i := range admins {
		add(&admins[i], kind)
	}
	return nil
}

// NotificationChange is one marked field of a field_changed notification.
// Choices are given by label; other values as stored.
type NotificationChange struct {
	Name string `json:"name"`
	From any    `json:"from"`
	To   any    `json:"to"`
}

// addNotificationChanges fills Changes of the field_changed entries from
// their events: the fields marked today, by their current name.
func (s *Store) addNotificationChanges(ctx context.Context, list []Notification) error {
	at := map[int64]int{}
	var ids []int64
	for i, n := range list {
		if n.Kind == NotifyFieldChanged {
			at[n.ID] = i
			ids = append(ids, n.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `SELECT n.id, f.name, f.options, c.value -> 'from', c.value -> 'to'
		FROM notifications n
		JOIN events e ON e.id = n.event_id
		CROSS JOIN LATERAL jsonb_each(e.payload -> 'changes') c
		JOIN field_definitions f ON f.workspace_id = n.workspace_id AND 'fields.' || f.key = c.key
		WHERE n.id = ANY($1) AND f.options @> '{"notify_admins": true}'
		ORDER BY n.id, f.name`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var ch NotificationChange
		var opts FieldOptions
		var from, to []byte
		if err := rows.Scan(&id, &ch.Name, &opts, &from, &to); err != nil {
			return err
		}
		if ch.From, err = noticeValue(from, opts.Choices); err != nil {
			return err
		}
		if ch.To, err = noticeValue(to, opts.Choices); err != nil {
			return err
		}
		list[at[id]].Changes = append(list[at[id]].Changes, ch)
	}
	return rows.Err()
}

// noticeValue decodes a stored value, replacing choice ids by their labels.
func noticeValue(raw []byte, choices []Choice) (any, error) {
	if raw == nil {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	label := func(x any) any {
		for _, c := range choices {
			if x == any(c.ID) {
				return c.Label
			}
		}
		return x
	}
	if many, ok := v.([]any); ok {
		for i := range many {
			many[i] = label(many[i])
		}
		return many, nil
	}
	return label(v), nil
}
