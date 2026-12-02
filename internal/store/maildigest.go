package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// One mail a day (ADR-0081): when a workspace sends all notification mail
// to one address (ADR-0078), that mail is held and sent once a day as one
// combined message, after the morning digest and the date reminders.

const (
	// digestDelay: the combined mail leaves this long after the workspace's
	// morning digest time, so that day's reminder and birthday mail is in it.
	digestDelay = "15 minutes"
	// maxDigestParts bounds one combined mail; more stay for the next day.
	maxDigestParts = 500
)

// HoldDigestMail keeps one notification mail for the workspace's daily
// combined mail.
func (s *Store) HoldDigestMail(ctx context.Context, wsID uuid.UUID, subject, body string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO mail_digest (workspace_id, subject, body) VALUES ($1, $2, $3)`, wsID, subject, body)
	return err
}

// FlushMailDigests sends each workspace's held mail as one message once a
// day, after its digest time: the parts in order, each under its subject.
// It runs in the scheduler tick on every replica; a workspace row lock
// (SKIP LOCKED) and mail_digest_on keep it to one mail a day.
func (s *Store) FlushMailDigests(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT w.id FROM workspaces w JOIN mail_digest d ON d.workspace_id = w.id
		WHERE w.notify_email IS NOT NULL
		  AND (w.mail_digest_on IS NULL OR w.mail_digest_on < (now() AT TIME ZONE w.timezone)::date)
		  AND (now() AT TIME ZONE w.timezone)::time >= make_time(COALESCE(w.overdue_digest_hour, $1), w.overdue_digest_minute, 0) + $2::interval`,
		reminderHour, digestDelay)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, ws := range ids {
		ok, err := s.flushDigest(ctx, ws)
		if err != nil {
			return sent, err
		}
		if ok {
			sent++
		}
	}
	return sent, nil
}

func (s *Store) flushDigest(ctx context.Context, ws uuid.UUID) (bool, error) {
	sent := false
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var (
			addr  string
			today time.Time
		)
		err := tx.QueryRow(ctx, `SELECT notify_email, (now() AT TIME ZONE timezone)::date FROM workspaces
			WHERE id = $1 AND notify_email IS NOT NULL AND (mail_digest_on IS NULL OR mail_digest_on < (now() AT TIME ZONE timezone)::date)
			FOR UPDATE SKIP LOCKED`, ws).Scan(&addr, &today)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another replica has it, or it was sent today
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, subject, body FROM mail_digest WHERE workspace_id = $1 ORDER BY id LIMIT $2`, ws, maxDigestParts)
		if err != nil {
			return err
		}
		type part struct {
			id            int64
			subject, body string
		}
		parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
			var p part
			return p, r.Scan(&p.id, &p.subject, &p.body)
		})
		if err != nil {
			return err
		}
		if len(parts) == 0 {
			return nil
		}
		var b strings.Builder
		ids := make([]int64, len(parts))
		for i, p := range parts {
			ids[i] = p.id
			if i > 0 {
				b.WriteString("\n\n──────────\n\n")
			}
			b.WriteString(p.subject)
			b.WriteString("\n\n")
			b.WriteString(strings.TrimSpace(p.body))
		}
		subject := fmt.Sprintf("📬 Nebula — %s: %d bildiriş", today.Format("02.01.2006"), len(parts))
		job := EmailJob{WorkspaceID: &ws, To: []string{addr}, Subject: subject, Body: b.String() + "\n", Digest: true}
		if err := enqueueJob(ctx, tx, JobSendEmail, job, 5, fmt.Sprintf("md:%s:%s", ws, today.Format(time.DateOnly))); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM mail_digest WHERE id = ANY($1)`, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE workspaces SET mail_digest_on = $2 WHERE id = $1`, ws, today); err != nil {
			return err
		}
		sent = true
		return nil
	})
	return sent, err
}
