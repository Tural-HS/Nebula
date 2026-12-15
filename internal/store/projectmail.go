package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ProjectMail is a project's mail routing (ADR-0129).
type ProjectMail struct {
	// MailOnly: the project's mail goes only to Address, never to the
	// workspace's notification address (ADR-0078) or its daily mail.
	MailOnly bool
	// Address: project_rules.remind_email; nil = none (a mail-only project
	// then gets no mail at all).
	Address *string
}

// ProjectMailOf returns a project's mail routing; a project without rules
// (or a deleted one) has the workspace's.
func (s *Store) ProjectMailOf(ctx context.Context, wsID, projectID uuid.UUID) (ProjectMail, error) {
	var m ProjectMail
	err := s.pool.QueryRow(ctx, `SELECT mail_only, remind_email FROM project_rules
		WHERE workspace_id = $1 AND project_id = $2`, wsID, projectID).Scan(&m.MailOnly, &m.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectMail{}, nil
	}
	return m, err
}

// MailOnlyProjects returns the workspace's mail-only projects (ADR-0129) by
// project key, with their own address (nil = none).
func (s *Store) MailOnlyProjects(ctx context.Context, wsID uuid.UUID) (map[string]*string, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.key, r.remind_email FROM project_rules r
		JOIN projects p ON p.id = r.project_id
		WHERE r.workspace_id = $1 AND r.mail_only`, wsID)
	if err != nil {
		return nil, err
	}
	out := map[string]*string{}
	var key string
	var addr *string
	_, err = pgx.ForEachRow(rows, []any{&key, &addr}, func() error {
		out[key] = addr
		return nil
	})
	return out, err
}
