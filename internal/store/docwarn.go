package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// warn_documents (ADR-0134): when a customer falls into the risk project
// (item.late) while a document of theirs is still in force (a power of
// attorney for 3 or 6 months), the people of that project are told until
// when, so they can decide to revoke it. Nothing is revoked automatically.

// ActionWarnDocuments is the automation action of ADR-0134.
const ActionWarnDocuments = "warn_documents"

// EventDocumentValidWarning is written on the warned item (the risk entry):
// its project's members are notified (document_valid), chat webhooks get
// a line, the project's reminder address a mail.
const EventDocumentValidWarning = "document.valid_warning"

// maxWarnDocuments bounds the documents one warning lists.
const maxWarnDocuments = 20

// validateWarnDocuments checks a warn_documents action at rule save time:
// a template with a period, an optional match field (as issue_document) and
// an optional project whose linked items get the warning.
func validateWarnDocuments(ctx context.Context, q querier, wsID uuid.UUID, path, trigger string, a Action) error {
	if trigger != TriggerItemLate && trigger != TriggerItemOverdue && trigger != TriggerItemUpdated {
		return invalid(path+".type", "warn_documents is only allowed on item.late, item.overdue and item.updated")
	}
	if a.Key != "" || len(a.Fields) > 0 || a.Holders != "" || a.Approve || a.StartOn != "" || a.StartFrom != "" || a.Exclusive {
		return invalid(path, "warn_documents takes only template_id, match and project")
	}
	if a.TemplateID == nil {
		return invalid(path+".template_id", "is required")
	}
	t, err := liveTemplate(ctx, q, wsID, *a.TemplateID)
	if err != nil {
		return asField(err, path+".template_id")
	}
	if t.sourceID == nil || t.ValidMonths == nil {
		return invalid(path+".template_id", "the template has no source project or no validity period")
	}
	if a.Match != "" {
		var typ string
		err := q.QueryRow(ctx, `SELECT field_type FROM field_definitions WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
			wsID, a.Match).Scan(&typ)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !fieldKeyRe.MatchString(a.Match)) {
			return invalid(path+".match", "unknown field")
		}
		if err != nil {
			return err
		}
		if !slices.Contains(copyMatchTypes, typ) {
			return invalid(path+".match", "must be a text or number field")
		}
	}
	if a.Project != "" {
		return validateLinkedProject(ctx, q, wsID, path, a.Project)
	}
	return nil
}

// WarnDocumentsParams is one warn_documents action applied to its trigger.
type WarnDocumentsParams struct {
	WorkspaceID uuid.UUID
	RuleID      uuid.UUID
	RuleName    string
	Trigger     Item
	Action      Action
}

// ValidDocument is a document still in force, listed in a warning.
type ValidDocument struct {
	Key       string  `json:"key"`
	Title     string  `json:"title"`
	DocNumber *string `json:"doc_number"`
	Start     string  `json:"start"`
	End       string  `json:"end"`
}

// DocumentWarning is one warning written.
type DocumentWarning struct {
	ItemKey   string
	Until     string
	Documents []ValidDocument
}

// WarnValidDocuments runs a warn_documents action, as the system: for the
// trigger's source items (by match, else the trigger itself) it lists the
// template's documents in force through today or later. With any, each
// target (the live items of Action.Project linked to the trigger, else the
// trigger) gets once per latest end date: a comment by the system on the
// card, a document.valid_warning event (in-app, chat) and a mail to its
// project's reminder address.
func (s *Store) WarnValidDocuments(ctx context.Context, p WarnDocumentsParams) ([]DocumentWarning, error) {
	var out []DocumentWarning
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		out = nil
		if p.Action.TemplateID == nil {
			return invalid("template_id", "is required")
		}
		t, err := liveTemplate(ctx, tx, p.WorkspaceID, *p.Action.TemplateID)
		if err != nil {
			return err
		}
		if t.sourceID == nil || t.EndField == "" {
			return invalid("template_id", "the template has no source project or no validity period")
		}
		if passive, err := itemIsPassive(ctx, tx, p.Trigger.ID); err != nil || passive {
			return err
		}
		sources, err := autoSources(ctx, tx, AutoIssueParams{WorkspaceID: p.WorkspaceID, Trigger: p.Trigger, Action: p.Action}, *t.sourceID)
		if err != nil || len(sources) == 0 {
			return err
		}
		today, err := workspaceToday(ctx, tx, p.WorkspaceID)
		if err != nil {
			return err
		}
		docs, err := documentsInForce(ctx, tx, p.WorkspaceID, t, sources, today)
		if err != nil || len(docs) == 0 {
			return err
		}
		until := docs[0].End
		targets, err := warnTargets(ctx, tx, p)
		if err != nil {
			return err
		}
		for _, tg := range targets {
			w, done, err := warnOne(ctx, tx, p, t, tg, docs, until, today)
			if err != nil {
				return err
			}
			if done {
				out = append(out, w)
			}
		}
		return nil
	})
	return out, err
}

// documentsInForce lists the template's live documents of the sources
// (holders included) in a status that is in force (a signed or the
// uploaded status; any not cancelled one when the template names none)
// whose end date is today or later, latest end first.
func documentsInForce(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, t DocumentTemplate, sources []uuid.UUID, today time.Time) ([]ValidDocument, error) {
	inForce := append([]uuid.UUID{}, t.SignedStatusIDs...)
	if t.UploadedStatusID != nil {
		inForce = append(inForce, *t.UploadedStatusID)
	}
	rows, err := tx.Query(ctx, `SELECT p.key || '-' || i.number, i.title, d.doc_number,
			COALESCE(i.fields->>NULLIF($5, ''), ''), i.fields->>$6
		FROM document_issues d
		JOIN items i ON i.id = d.item_id AND i.deleted_at IS NULL
		JOIN projects p ON p.id = i.project_id
		JOIN statuses st ON st.id = i.status_id
		WHERE d.workspace_id = $1 AND d.template_id = $2 AND d.source_item_id = ANY($3)
		  AND st.category <> 'canceled' AND (cardinality($7::uuid[]) = 0 OR i.status_id = ANY($7))
		  AND jsonb_typeof(i.fields->$6) = 'string' AND (i.fields->>$6) ~ '^\d{4}-\d{2}-\d{2}$'
		  AND (i.fields->>$6)::date >= $4
		ORDER BY (i.fields->>$6)::date DESC, i.number LIMIT $8`,
		wsID, t.ID, sources, today, t.StartField, t.EndField, inForce, maxWarnDocuments)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ValidDocument, error) {
		var d ValidDocument
		return d, r.Scan(&d.Key, &d.Title, &d.DocNumber, &d.Start, &d.End)
	})
}

// warnTarget is an item a warning is written on.
type warnTarget struct {
	id, projectID uuid.UUID
	key           string
}

// warnTargets: the live items of the action's project linked to the
// trigger (the risk entry create_linked just made), else the trigger.
func warnTargets(ctx context.Context, tx pgx.Tx, p WarnDocumentsParams) ([]warnTarget, error) {
	if p.Action.Project == "" {
		return []warnTarget{{id: p.Trigger.ID, projectID: p.Trigger.ProjectID, key: p.Trigger.Key}}, nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT o.id, o.project_id, pr.key || '-' || o.number, o.number FROM item_links l
		JOIN items o ON o.id = CASE WHEN l.source_id = $2 THEN l.target_id ELSE l.source_id END
		JOIN projects pr ON pr.id = o.project_id
		WHERE (l.source_id = $2 OR l.target_id = $2) AND l.type = 'relates' AND l.workspace_id = $1
		  AND pr.key = $3 AND o.deleted_at IS NULL
		ORDER BY o.number LIMIT $4`, p.WorkspaceID, p.Trigger.ID, p.Action.Project, MaxDeleteLinked)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (warnTarget, error) {
		var t warnTarget
		var n int64
		return t, r.Scan(&t.id, &t.projectID, &t.key, &n)
	})
}

// dotDay formats YYYY-MM-DD as DD.MM.YYYY (unchanged when not a date).
func dotDay(s string) string {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return d.Format("02.01.2006")
}

// warningText is the system comment of a warning, in Azerbaijani (the
// workspace's language; chat lines and mails are too).
func warningText(template, until string, docs []ValidDocument) string {
	var b strings.Builder
	fmt.Fprintf(&b, "⚠️ Müştərinin «%s» sənədi hələ qüvvədədir: %s tarixinə qədər.\n\n", template, dotDay(until))
	for _, d := range docs {
		no := d.Key
		if d.DocNumber != nil && *d.DocNumber != "" {
			no = *d.DocNumber + " (" + d.Key + ")"
		}
		period := dotDay(d.End)
		if d.Start != "" {
			period = dotDay(d.Start) + " – " + period
		}
		fmt.Fprintf(&b, "- %s — %s, %s\n", no, d.Title, period)
	}
	b.WriteString("\nAvtomatik ləğv edilmir: lazımdırsa, sənədi əl ilə ləğv edin.")
	return b.String()
}

// warnOne writes one target's warning unless it was written for this end
// date already (date_reminder_runs, key "doc_valid:<template>").
func warnOne(ctx context.Context, tx pgx.Tx, p WarnDocumentsParams, t DocumentTemplate, tg warnTarget,
	docs []ValidDocument, until string, today time.Time) (DocumentWarning, bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO date_reminder_runs (item_id, field_key, due) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, tg.id, "doc_valid:"+t.ID.String(), until)
	if err != nil || tag.RowsAffected() == 0 {
		return DocumentWarning{}, false, err
	}
	body := warningText(t.Name, until, docs)
	commentID := newID()
	// The system writes it (no author), as the card's record of the warning.
	if _, err := tx.Exec(ctx, `INSERT INTO comments (id, workspace_id, item_id, author_id, body) VALUES ($1, $2, $3, NULL, $4)`,
		commentID, p.WorkspaceID, tg.id, body); err != nil {
		return DocumentWarning{}, false, err
	}
	end, err := time.Parse(time.DateOnly, until)
	if err != nil {
		return DocumentWarning{}, false, err
	}
	left := int(end.Sub(today).Hours() / 24)
	if err := appendEvent(ctx, tx, p.WorkspaceID, uuid.Nil, "item", tg.id, EventDocumentValidWarning, map[string]any{
		"template_id": t.ID, "template": t.Name, "until": until, "days_left": left, "documents": docs,
		"comment_id": commentID, "trigger_item_id": p.Trigger.ID, "rule_id": p.RuleID, "rule": p.RuleName,
	}); err != nil {
		return DocumentWarning{}, false, err
	}
	// The mail goes where the project's date reminders go (ADR-0070).
	var email *string
	err = tx.QueryRow(ctx, `SELECT remind_email FROM project_rules WHERE project_id = $1`, tg.projectID).Scan(&email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DocumentWarning{}, false, err
	}
	if email != nil && *email != "" {
		m := DateReminderMail{WorkspaceID: p.WorkspaceID, To: *email, Items: []DateReminderLine{{
			ItemID: tg.id, FieldName: t.Name + " qüvvədədir", Date: until, DaysLeft: left,
		}}}
		if err := enqueueJob(ctx, tx, JobDateReminderMail, m, 8, "dvw:"+tg.id.String()+":"+t.ID.String()+":"+until); err != nil {
			return DocumentWarning{}, false, err
		}
	}
	return DocumentWarning{ItemKey: tg.key, Until: until, Documents: docs}, true, nil
}
