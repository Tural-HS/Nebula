package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// Followed fields (ADR-0160). A copy_fields action may name some of its
// fields in Follow: in the target project these always hold the source
// item's value. A person cannot change them there while an open source item
// exists, and the source's monthly reset is copied for them too.

// FollowedField is a field whose value comes from another project.
type FollowedField struct {
	Key     string `json:"key"`
	Project string `json:"project"` // the source project's key
}

// followSQL lists the followed fields of project $2 with their source
// project (the rule's "project eq" condition) and match field.
const followSQL = `SELECT DISTINCT k AS key, sp.key AS source, sp.id AS source_id, act ->> 'match' AS match
	FROM automation_rules a
	CROSS JOIN LATERAL jsonb_array_elements(a.actions) act
	CROSS JOIN LATERAL jsonb_array_elements_text(act -> 'follow') k
	CROSS JOIN LATERAL jsonb_array_elements(a.conditions) co
	JOIN projects sp ON sp.workspace_id = a.workspace_id AND sp.key = co ->> 'value' AND sp.archived_at IS NULL
		AND sp.deletion_requested_at IS NULL
	WHERE a.workspace_id = $1 AND a.is_enabled AND act ->> 'type' = 'copy_fields'
	  AND act ->> 'project' = (SELECT key FROM projects WHERE id = $2)
	  AND co ->> 'field' = 'project' AND co ->> 'op' = 'eq'`

// followedFields are the fields of a project that follow another one.
func followedFields(ctx context.Context, q querier, wsID, projectID uuid.UUID) ([]FollowedField, error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT f.key, f.source FROM (`+followSQL+`) f ORDER BY 1, 2`, wsID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FollowedField
	for rows.Next() {
		var f FollowedField
		if err := rows.Scan(&f.Key, &f.Project); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// checkFollowed rejects a person's change of a followed field while an open
// source item holds its value. Without one (the customer is not in the
// source project, or the lease is closed) the field stays editable.
func checkFollowed(ctx context.Context, q querier, wsID, projectID uuid.UUID, changes, fields map[string]any) error {
	keys := []string{}
	for k := range changes {
		if key, ok := strings.CutPrefix(k, "fields."); ok {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	values, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	rows, err := q.Query(ctx, `SELECT f.key, f.source FROM (`+followSQL+`) f
		WHERE f.key = ANY($3) AND jsonb_typeof($4::jsonb -> f.match) IN ('string', 'number')
		  AND EXISTS (SELECT 1 FROM items i JOIN statuses s ON s.id = i.status_id
			WHERE i.workspace_id = $1 AND i.project_id = f.source_id AND i.deleted_at IS NULL
			  AND s.category IN ('todo', 'in_progress')
			  AND i.fields @> jsonb_build_object(f.match, $4::jsonb -> f.match))
		ORDER BY 1 LIMIT 1`, wsID, projectID, keys, string(values))
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var key, source string
		if err := rows.Scan(&key, &source); err != nil {
			return err
		}
		return &ConflictError{Code: "field_follows_source",
			Message: "field " + key + " follows project " + source + ": change it there"}
	}
	return rows.Err()
}
