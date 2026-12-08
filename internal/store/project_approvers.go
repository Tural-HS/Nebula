package store

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Project approvers (ADR-0091): a project may name its own approvers for a
// status whose workflow requires approval. Workflows are shared by projects
// (through item types), so without this every project using a workflow had
// the same approvers. The workflow keeps the rule itself (minimum approvals,
// re-approval, deadline); the project replaces only who may approve.

// ApproverSet is who may approve: roles, named users, or both.
type ApproverSet struct {
	Roles   []string    `json:"approver_roles"`
	UserIDs []uuid.UUID `json:"approver_user_ids"`
}

// ProjectApproverRule is one approval-guarded status as a project sees it:
// the workflow's approvers and, when set, the project's own.
type ProjectApproverRule struct {
	WorkflowID   uuid.UUID    `json:"workflow_id"`
	WorkflowName string       `json:"workflow_name"`
	StatusID     uuid.UUID    `json:"status_id"`
	StatusName   string       `json:"status_name"`
	MinApprovals int          `json:"min_approvals"`
	Workflow     ApproverSet  `json:"workflow"`
	Project      *ApproverSet `json:"project"` // nil: the workflow's approvers apply
	// InUse: the project uses this workflow (an item in it, its default type)
	// or has its own approvers for the status. Item types are workspace-wide,
	// so every policy is listed; the UI shows the unused ones collapsed.
	InUse bool `json:"in_use"`
}

const projectApproverSelect = `SELECT w.id, w.name, s.id, s.name, ap.min_approvals, ap.approver_roles, ap.approver_user_ids,
		pa.approver_roles, pa.approver_user_ids,
	(pa.project_id IS NOT NULL
	 OR EXISTS (SELECT 1 FROM projects p JOIN item_types t ON t.id = p.default_type_id
	            WHERE p.id = $2 AND t.workflow_id = ap.workflow_id)
	 OR EXISTS (SELECT 1 FROM items i JOIN statuses st ON st.id = i.status_id
	            WHERE i.project_id = $2 AND i.deleted_at IS NULL AND st.workflow_id = ap.workflow_id)) AS in_use
	FROM approval_policies ap
	JOIN workflows w ON w.id = ap.workflow_id
	JOIN statuses s ON s.id = ap.status_id
	LEFT JOIN project_approvers pa ON pa.status_id = ap.status_id AND pa.project_id = $2
	WHERE ap.workspace_id = $1`

func scanProjectApproverRule(row pgx.Row) (ProjectApproverRule, error) {
	var r ProjectApproverRule
	var pRoles []string
	var pUsers []uuid.UUID
	if err := row.Scan(&r.WorkflowID, &r.WorkflowName, &r.StatusID, &r.StatusName, &r.MinApprovals,
		&r.Workflow.Roles, &r.Workflow.UserIDs, &pRoles, &pUsers, &r.InUse); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return r, ErrNotFound
		}
		return r, err
	}
	if pRoles != nil || pUsers != nil {
		r.Project = &ApproverSet{Roles: nonNilSlice(pRoles), UserIDs: nonNilSlice(pUsers)}
	}
	r.Workflow.Roles, r.Workflow.UserIDs = nonNilSlice(r.Workflow.Roles), nonNilSlice(r.Workflow.UserIDs)
	return r, nil
}

// ListProjectApprovers returns every approval-guarded status of the
// workspace with the project's approvers, if any. Workflows are not tied to
// projects, so all of them are listed (a workspace has a handful).
func (s *Store) ListProjectApprovers(ctx context.Context, wsID, projectID uuid.UUID) ([]ProjectApproverRule, error) {
	rows, err := s.pool.Query(ctx, projectApproverSelect+` ORDER BY in_use DESC, w.name, s.position, s.name`, wsID, projectID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProjectApproverRule, error) { return scanProjectApproverRule(r) })
	return nonNilSlice(out), err
}

// SetProjectApprovers sets the project's approvers for one guarded status.
// Every named user must be able to see the project (a private project's
// members, admins and owners); together they must be able to reach the
// workflow's minimum number of approvals.
func (s *Store) SetProjectApprovers(ctx context.Context, wsID, projectID, actorID, statusID uuid.UUID, in ApproverSet) (ProjectApproverRule, error) {
	roles := []string{}
	for _, r := range in.Roles {
		if !slices.Contains(approverRoles, r) {
			return ProjectApproverRule{}, invalid("approver_roles", "must be member, admin or owner (guests never approve)")
		}
		if !slices.Contains(roles, r) {
			roles = append(roles, r)
		}
	}
	users := []uuid.UUID{}
	for _, u := range in.UserIDs {
		if !slices.Contains(users, u) {
			users = append(users, u)
		}
	}
	if len(users) > maxPolicyUsers {
		return ProjectApproverRule{}, invalid("approver_user_ids", "at most %d users", maxPolicyUsers)
	}
	if len(roles) == 0 && len(users) == 0 {
		return ProjectApproverRule{}, invalid("approver_user_ids", "name at least one approver role or user")
	}
	var out ProjectApproverRule
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var workflowID uuid.UUID
		var minApprovals int
		err := tx.QueryRow(ctx, `SELECT workflow_id, min_approvals FROM approval_policies WHERE workspace_id = $1 AND status_id = $2 FOR SHARE`,
			wsID, statusID).Scan(&workflowID, &minApprovals)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid("status_id", "this status needs no approval in its workflow; set an approval rule there first")
		}
		if err != nil {
			return err
		}
		if len(roles) == 0 && len(users) < minApprovals {
			return invalid("approver_user_ids", "the workflow needs %d approvals: name at least that many approvers", minApprovals)
		}
		for _, u := range users {
			var member bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members WHERE workspace_id = $1 AND user_id = $2 AND role <> 'guest')`,
				wsID, u).Scan(&member); err != nil {
				return err
			}
			sees, err := canSeeProject(ctx, tx, wsID, projectID, u)
			if err != nil {
				return err
			}
			if !member || !sees {
				return invalid("approver_user_ids", "every approver must be a workspace member (not a guest) who can see this project")
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_approvers (workspace_id, project_id, status_id, approver_roles, approver_user_ids, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (project_id, status_id) DO UPDATE SET approver_roles = EXCLUDED.approver_roles,
				approver_user_ids = EXCLUDED.approver_user_ids, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			wsID, projectID, statusID, roles, users, actorID); err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, wsID, actorID, "project", projectID, "project.approvers_set",
			map[string]any{"workflow_id": workflowID, "status_id": statusID, "approver_roles": roles, "approver_user_ids": users}); err != nil {
			return err
		}
		out, err = scanProjectApproverRule(tx.QueryRow(ctx, projectApproverSelect+` AND ap.status_id = $3`, wsID, projectID, statusID))
		return err
	})
	return out, err
}

// ClearProjectApprovers returns a status to the workflow's approvers.
func (s *Store) ClearProjectApprovers(ctx context.Context, wsID, projectID, actorID, statusID uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM project_approvers WHERE workspace_id = $1 AND project_id = $2 AND status_id = $3`,
			wsID, projectID, statusID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return appendEvent(ctx, tx, wsID, actorID, "project", projectID, "project.approvers_cleared",
			map[string]any{"status_id": statusID})
	})
}

// projectPolicyOf is policyOf with the project's approvers in place of the
// workflow's, when the project names its own. The request snapshots the
// result, so everything downstream (deciding, the inbox, delegation, chat
// cards) follows the project's approvers without further changes.
func projectPolicyOf(ctx context.Context, q querier, projectID, workflowID, statusID uuid.UUID) (ApprovalPolicy, bool, error) {
	pol, ok, err := policyOf(ctx, q, workflowID, statusID)
	if err != nil || !ok {
		return pol, ok, err
	}
	var roles []string
	var users []uuid.UUID
	err = q.QueryRow(ctx, `SELECT approver_roles, approver_user_ids FROM project_approvers WHERE project_id = $1 AND status_id = $2`,
		projectID, statusID).Scan(&roles, &users)
	if errors.Is(err, pgx.ErrNoRows) {
		return pol, true, nil
	}
	if err != nil {
		return pol, false, err
	}
	if len(roles) == 0 && len(users) < pol.MinApprovals {
		// The workflow's minimum was raised after the project named fewer people.
		return pol, false, &ConflictError{Code: "project_approvers_too_few",
			Message: "this project names fewer approvers than the workflow requires; an admin must update the project's approvers"}
	}
	pol.ApproverRoles, pol.ApproverUserIDs = roles, users
	return pol, true, nil
}
