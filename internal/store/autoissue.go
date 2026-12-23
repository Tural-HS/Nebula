package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
	"github.com/Tural-HS/Nebula/internal/recur"
)

// issue_document (ADR-0097): when a rule matches, issue a document from a
// template for the trigger item's source record (the trigger item itself,
// or the items of the template's source project that share a match field
// value, e.g. a monthly payment and its lease by contract number), for the
// source and, optionally, every holder subtask (drivers). With approve, the
// document is moved into the template's signed status on the spot: an
// approval request is recorded as approved by the admin who saved the rule
// (the approval_requests row, so re-approval on later edits, ADR-0034, and
// the signed-render gate work unchanged).

// EventDocumentReady is written when an issued document was approved automatically and its
// signed version can be downloaded. It notifies the document project's
// members (document_ready).
const EventDocumentReady = "document.ready"

// Holders of an issue_document action.
const (
	HoldersSource = "source" // the source item only (default)
	HoldersAll    = "all"    // the source item and every holder subtask
	// HoldersTrigger: the trigger item is a holder subtask (a driver just
	// added); the document is for it alone, from its parent as the source.
	HoldersTrigger = "trigger"
)

const (
	// maxAutoSources bounds the source items one action issues for (a match
	// value shared by more items is a data error; the first ones by number).
	maxAutoSources = 5
	// maxAutoHolders bounds the holder subtasks per source.
	maxAutoHolders = 20
)

// validateIssueDocument checks an issue_document action at rule save time.
func validateIssueDocument(ctx context.Context, q querier, wsID uuid.UUID, path, trigger string, a Action) error {
	if trigger != TriggerItemCreated && trigger != TriggerItemUpdated {
		return invalid(path+".type", "issue_document is only allowed on item.created and item.updated")
	}
	if a.TemplateID == nil {
		return invalid(path+".template_id", "is required")
	}
	t, err := liveTemplate(ctx, q, wsID, *a.TemplateID)
	if err != nil {
		return asField(err, path+".template_id")
	}
	if t.sourceID == nil {
		return invalid(path+".template_id", "the template has no source project")
	}
	switch a.Holders {
	case "", HoldersSource:
	case HoldersAll, HoldersTrigger:
		if t.HolderTypeKey == "" {
			return invalid(path+".holders", "the template has no holders")
		}
		if a.Holders == HoldersTrigger && a.Match != "" {
			return invalid(path+".match", "holders trigger takes the source from the trigger's parent: leave match empty")
		}
	default:
		return invalid(path+".holders", "must be source, all or trigger")
	}
	if a.Match != "" {
		if !fieldKeyRe.MatchString(a.Match) {
			return invalid(path+".match", "must be a field key")
		}
		var typ string
		err := q.QueryRow(ctx, `SELECT field_type FROM field_definitions WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
			wsID, a.Match).Scan(&typ)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid(path+".match", "unknown field")
		}
		if err != nil {
			return err
		}
		if !slices.Contains(copyMatchTypes, typ) {
			return invalid(path+".match", "must be a text or number field")
		}
	}
	if a.StartOn != "" {
		if !fieldKeyRe.MatchString(a.StartOn) {
			return invalid(path+".start_on", "must be a field key")
		}
		var typ string
		err := q.QueryRow(ctx, `SELECT field_type FROM field_definitions WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
			wsID, a.StartOn).Scan(&typ)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid(path+".start_on", "unknown field")
		}
		if err != nil {
			return err
		}
		if typ != FieldBoolean {
			return invalid(path+".start_on", "must be a yes/no field")
		}
	}
	if a.StartFrom != "" && a.StartFrom != StartFromDueDate {
		if !fieldKeyRe.MatchString(a.StartFrom) {
			return invalid(path+".start_from", "must be due_date or a field key")
		}
		var typ string
		err := q.QueryRow(ctx, `SELECT field_type FROM field_definitions WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`,
			wsID, a.StartFrom).Scan(&typ)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid(path+".start_from", "unknown field")
		}
		if err != nil {
			return err
		}
		if typ != FieldDate {
			return invalid(path+".start_from", "must be due_date or a date field")
		}
	}
	if a.Exclusive && a.Holders == HoldersTrigger {
		return invalid(path+".exclusive", "a rule that issues to the trigger item's holder issues no source document")
	}
	if a.StartFrom != "" && t.ValidMonths == nil {
		return invalid(path+".start_from", "the template has no validity period")
	}
	if a.Approve {
		if t.Signatures == 0 || len(t.SignedStatusIDs) == 0 {
			return invalid(path+".approve", "the template has no signature or no signed status")
		}
		var guarded bool
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM approval_policies WHERE status_id = ANY($1))`,
			t.SignedStatusIDs).Scan(&guarded); err != nil {
			return err
		}
		if !guarded {
			return invalid(path+".approve", "the template's signed status requires no approval")
		}
	}
	return nil
}

// stampApprovers records who answers for the automatic approvals of a
// rule's issue_document actions: the admin who saves it. A client cannot
// name someone else; an action without approve carries nobody.
func stampApprovers(actions []Action, actorID uuid.UUID) {
	for i := range actions {
		actions[i].ApprovedBy = nil
		if actions[i].Type == ActionIssueDocument && actions[i].Approve {
			id := actorID
			actions[i].ApprovedBy = &id
		}
	}
}

// AutoIssueParams is one issue_document action applied to its trigger item.
type AutoIssueParams struct {
	WorkspaceID uuid.UUID
	RuleID      uuid.UUID
	RuleName    string
	Trigger     Item
	Action      Action
}

// AutoIssued is one document an issue_document action created.
type AutoIssued struct {
	Item     Item
	Approved bool
	// NotApproved says why an approve action left the document for a
	// person to approve (the admin is no longer one, the workflow has no
	// transition, the policy was removed).
	NotApproved string
}

// AutoIssueDocuments runs an issue_document action, as the system. It is
// idempotent per (template, trigger item, period, source, holder): the
// period is the trigger item's due date (a monthly payment's month), else
// the workspace's current month. A document of the same series that is
// still live is renewed (the new one starts the day after it ends), as the
// "renew" button does. ErrNotFound: the template is gone; a
// ValidationError: the configuration no longer fits (logged, not retried).
func (s *Store) AutoIssueDocuments(ctx context.Context, p AutoIssueParams) ([]AutoIssued, error) {
	var out []AutoIssued
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		out = nil
		// A payment's documents (ADR-0135) are journaled; one reverted
		// meanwhile issues nothing.
		if _, err := paymentGuard(ctx, tx); err != nil {
			return err
		}
		if p.Action.TemplateID == nil {
			return invalid("template_id", "is required")
		}
		t, err := liveTemplate(ctx, tx, p.WorkspaceID, *p.Action.TemplateID)
		if err != nil {
			return err
		}
		if t.sourceID == nil {
			return invalid("template_id", "the template has no source project")
		}
		// A passive trigger (ADR-0131), e.g. a finished customer's monthly
		// payment, issues nothing, whoever changed it.
		if passive, err := itemIsPassive(ctx, tx, p.Trigger.ID); err != nil || passive {
			return err
		}
		var sources []uuid.UUID
		var triggerHolder *issueSource
		if p.Action.Holders == HoldersTrigger {
			src, h, err := triggerAsHolder(ctx, tx, p, t)
			if err != nil || h == nil {
				return err
			}
			sources, triggerHolder = []uuid.UUID{src}, h
		} else if sources, err = autoSources(ctx, tx, p, *t.sourceID); err != nil {
			return err
		}
		today, err := workspaceToday(ctx, tx, p.WorkspaceID)
		if err != nil {
			return err
		}
		var paidOn *time.Time
		var anchor *time.Time
		if p.Action.StartFrom != "" && t.ValidMonths != nil {
			if d, ok := anchorOf(p.Trigger.DueDate, p.Trigger.Fields, p.Action.StartFrom); ok {
				anchor = &d
			}
		} else if p.Action.StartOn != "" {
			if paidOn, err = switchedOnDay(ctx, tx, p.WorkspaceID, p.Trigger.ID, p.Action.StartOn); err != nil {
				return err
			}
		}
		period := today.Format("2006-01")
		if p.Trigger.DueDate != nil {
			period = *p.Trigger.DueDate
		}
		for _, srcID := range sources {
			var src issueSource
			err := tx.QueryRow(ctx, `SELECT id, project_id, title, fields FROM items
				WHERE id = $1 AND deleted_at IS NULL AND passive_at IS NULL FOR UPDATE`, srcID).
				Scan(&src.id, &src.projectID, &src.title, &src.fields)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			// The schedule-anchored start (ADR-0106) counts the source's own
			// months (ADR-0134).
			startOn := paidOn
			var sched *schedule
			if anchor != nil {
				months, _, err := sourceMonths(ctx, tx, p.WorkspaceID, t, src.fields)
				if err != nil {
					return err
				}
				s := scheduleStart(*anchor, months, today)
				startOn = &s
				sched = &schedule{anchor: *anchor, today: today}
			}
			holders := []*issueSource{nil}
			if triggerHolder != nil {
				holders = []*issueSource{triggerHolder}
			} else if p.Action.Holders == HoldersAll && t.HolderTypeKey != "" {
				hs, err := autoHolders(ctx, tx, src, t.HolderTypeKey)
				if err != nil {
					return err
				}
				holders = append(holders, hs...)
			}
			for _, h := range holders {
				got, done, err := s.autoIssueOne(ctx, tx, p, t, src, h, period, today, startOn, sched)
				if err != nil {
					return err
				}
				if done {
					out = append(out, got)
				}
			}
		}
		return nil
	})
	return out, err
}

// autoSources finds the source items of the trigger item.
func autoSources(ctx context.Context, tx pgx.Tx, p AutoIssueParams, sourceProject uuid.UUID) ([]uuid.UUID, error) {
	if p.Action.Match == "" {
		if p.Trigger.ProjectID != sourceProject {
			return nil, nil // the rule matched an item of another project
		}
		return []uuid.UUID{p.Trigger.ID}, nil
	}
	v, ok := p.Trigger.Fields[p.Action.Match]
	if !ok || v == nil || v == "" {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM items
		WHERE workspace_id = $1 AND project_id = $2 AND deleted_at IS NULL AND passive_at IS NULL
		  AND parent_id IS NULL AND id <> $3
		  AND fields @> jsonb_build_object($4::text, $5::jsonb)
		  -- ADR-0144: a closed contract (done or canceled) gets no document,
		  -- e.g. a car's earlier lease with the same number plate.
		  AND status_id IN (SELECT id FROM statuses WHERE category NOT IN ('done', 'canceled'))
		ORDER BY number LIMIT $6`, p.WorkspaceID, sourceProject, p.Trigger.ID, p.Action.Match, string(raw), maxAutoSources)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// autoHolders lists the source's live holder subtasks, by number.
func autoHolders(ctx context.Context, tx pgx.Tx, src issueSource, holderType string) ([]*issueSource, error) {
	rows, err := tx.Query(ctx, `SELECT i.id, i.project_id, i.title, i.fields FROM items i JOIN item_types t ON t.id = i.item_type_id
		JOIN statuses st ON st.id = i.status_id
		WHERE i.parent_id = $1 AND i.deleted_at IS NULL AND t.key = $2 AND st.category <> 'canceled'
		ORDER BY i.number LIMIT $3 FOR SHARE OF i`, src.id, holderType, maxAutoHolders)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*issueSource, error) {
		var h issueSource
		err := r.Scan(&h.id, &h.projectID, &h.title, &h.fields)
		return &h, err
	})
}

// autoIssueOne issues the document of one (source, holder) unless this
// period's one exists, and approves it if the action says so.
func (s *Store) autoIssueOne(ctx context.Context, tx pgx.Tx, p AutoIssueParams, t DocumentTemplate, src issueSource,
	holder *issueSource, period string, today time.Time, startOn *time.Time, sched *schedule) (AutoIssued, bool, error) {
	var holderID *uuid.UUID
	holderKey := "-"
	if holder != nil {
		holderID, holderKey = &holder.id, holder.id.String()
	}
	if sched != nil {
		// No new document while the holder's current one still covers the
		// paid period (ADR-0134): a 3-month power of attorney is not
		// reissued on each monthly payment, and no number is spent.
		end, err := seriesEnd(ctx, tx, p.WorkspaceID, t, src.id, holderID)
		if err != nil {
			return AutoIssued{}, false, err
		}
		if end != nil && !end.Before(sched.paidUntil()) {
			return AutoIssued{}, false, nil
		}
	}
	key := strings.Join([]string{t.ID.String(), p.Trigger.ID.String(), period, src.id.String(), holderKey}, ":")
	// The lock and the check inside it keep a retried and a running job
	// (and a rule chain) from issuing the same document twice; the unique
	// index is the backstop.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "auto_issue:"+key); err != nil {
		return AutoIssued{}, false, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_issues WHERE workspace_id = $1 AND auto_key = $2)`,
		p.WorkspaceID, key).Scan(&exists); err != nil {
		return AutoIssued{}, false, err
	}
	if exists {
		return AutoIssued{}, false, nil
	}
	// A person may issue by hand on the payment day too (ADR-0147): a live
	// document they issued for this holder today stands, the rule does not
	// issue a second one.
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_issues d
		JOIN items i ON i.id = d.item_id JOIN statuses st ON st.id = i.status_id
		JOIN workspaces w ON w.id = d.workspace_id
		WHERE d.workspace_id = $1 AND d.template_id = $2 AND d.source_item_id = $3
		  AND d.holder_item_id IS NOT DISTINCT FROM $4 AND d.auto_key IS NULL
		  AND i.deleted_at IS NULL AND st.category <> 'canceled'
		  AND (i.created_at AT TIME ZONE w.timezone)::date = $5::date)`,
		p.WorkspaceID, t.ID, src.id, holderID, today.Format(time.DateOnly)).Scan(&exists); err != nil {
		return AutoIssued{}, false, err
	}
	if exists {
		return AutoIssued{}, false, nil
	}

	// The series' latest live, not cancelled, not yet renewed document:
	// the new one continues it.
	start := today
	var prevID *uuid.UUID
	var prevFields map[string]any
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT i.id, i.fields FROM document_issues d
		JOIN items i ON i.id = d.item_id JOIN statuses st ON st.id = i.status_id
		WHERE d.workspace_id = $1 AND d.template_id = $2 AND d.source_item_id = $3
		  AND d.holder_item_id IS NOT DISTINCT FROM $4
		  AND i.deleted_at IS NULL AND st.category <> 'canceled'
		  AND NOT EXISTS (SELECT 1 FROM document_issues n JOIN items ni ON ni.id = n.item_id
		                  WHERE n.renewed_from = d.item_id AND ni.deleted_at IS NULL)
		ORDER BY i.created_at DESC, i.id DESC LIMIT 1`, p.WorkspaceID, t.ID, src.id, holderID).Scan(&id, &prevFields)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return AutoIssued{}, false, err
	default:
		prevID = &id
		if t.ValidMonths != nil {
			if s, ok := prevFields[t.EndField].(string); ok {
				if end, err := time.Parse(time.DateOnly, s); err == nil && !end.Before(start) {
					start = end.AddDate(0, 0, 1)
				}
			}
		}
	}

	var end *time.Time
	if startOn != nil {
		// The action dates the document from the trigger (the payment day),
		// not from where the series left off.
		start = *startOn
	} else if p.Action.Holders == HoldersTrigger && prevID == nil {
		// A holder added mid-period gets the source's own current document
		// period, so it ends with the customer's, whatever its length.
		if cur, err := sourceCurrentPeriod(ctx, tx, p.WorkspaceID, t, src.id, today); err != nil {
			return AutoIssued{}, false, err
		} else if cur != nil {
			start, end = cur.start, &cur.end
		}
	}
	item, err := issueTx(ctx, tx, p.WorkspaceID, Viewer{}, t, src, holder, start, end, prevID)
	if err != nil {
		return AutoIssued{}, false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE document_issues SET auto_key = $2, issued_rule = left($3, 200) WHERE item_id = $1`, item.ID, key, p.RuleName); err != nil {
		return AutoIssued{}, false, err
	}
	if pid := paymentFrom(ctx); pid != 0 {
		if err := recordPaymentEffect(ctx, tx, pid, effectDocumentIssued, item.ID, map[string]any{"key": item.Key}); err != nil {
			return AutoIssued{}, false, err
		}
	}
	got := AutoIssued{Item: item}
	var why string
	switch {
	case t.DirectSign:
		// The template signs without an approval (ADR-0103); a rule's
		// approve has nothing to approve then.
		why, err = signDirect(ctx, tx, p.WorkspaceID, uuid.Nil, t, item,
			map[string]any{"template_id": t.ID, "template": t.Name, "rule_id": p.RuleID, "rule": p.RuleName})
	case p.Action.Approve:
		why, err = autoApprove(ctx, tx, p, t, item)
	case t.AutoApprove:
		// The template approves its documents itself (ADR-0100).
		why, err = approveIssued(ctx, tx, p.WorkspaceID, t.AutoApprovedBy, "the template has no approving admin; turn automatic approval on again",
			t, item, map[string]any{"template_id": t.ID, "template": t.Name, "rule_id": p.RuleID, "rule": p.RuleName})
	default:
		return got, true, nil
	}
	if err != nil {
		return AutoIssued{}, false, err
	}
	if why != "" {
		got.NotApproved = why
		return got, true, nil
	}
	got.Approved = true
	return got, true, nil
}

// autoApprove moves a freshly issued document into the template's signed
// status through an approval request that is approved at once, on behalf
// of the admin who saved the rule. It returns why it did not (the document
// then waits for a person), or "".
func autoApprove(ctx context.Context, tx pgx.Tx, p AutoIssueParams, t DocumentTemplate, item Item) (string, error) {
	return approveIssued(ctx, tx, p.WorkspaceID, p.Action.ApprovedBy, "the rule has no approving admin; save it again",
		t, item, map[string]any{"rule_id": p.RuleID, "rule": p.RuleName})
}

// templateAutoApprove signs (ADR-0103) or approves (ADR-0100) a document
// issued by hand (or renewed) from a template that does so itself, and
// reloads it. actorID is the person who issued it. When it cannot (the
// admin is no longer one, the policy was removed or added), the document
// waits for a person as before.
func templateAutoApprove(ctx context.Context, tx pgx.Tx, wsID, actorID uuid.UUID, t DocumentTemplate, item *Item) error {
	var why string
	var err error
	switch {
	case t.DirectSign:
		why, err = signDirect(ctx, tx, wsID, actorID, t, *item, map[string]any{"template_id": t.ID, "template": t.Name})
	case t.AutoApprove:
		why, err = approveIssued(ctx, tx, wsID, t.AutoApprovedBy, "the template has no approving admin",
			t, *item, map[string]any{"template_id": t.ID, "template": t.Name})
	default:
		return nil
	}
	if err != nil || why != "" {
		return err
	}
	got, err := scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, item.ID))
	if err != nil {
		return err
	}
	*item = got
	return nil
}

// approveIssued moves a freshly issued document into the template's signed
// status through an approval request approved at once on behalf of approver.
// auto says what approved it (a rule, a template), for the audit trail. It
// returns why it did not, or "".
func approveIssued(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, approverID *uuid.UUID, noApprover string,
	t DocumentTemplate, item Item, auto map[string]any) (string, error) {
	if approverID == nil {
		return noApprover, nil
	}
	approver := *approverID
	// The admin answers for every automatic approval: once they are no
	// longer an active admin, the documents wait for a person again.
	var admin bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1 AND m.user_id = $2 AND u.is_active AND m.role IN ('admin', 'owner'))`,
		wsID, approver).Scan(&admin); err != nil {
		return "", err
	}
	if !admin {
		return "the admin who enabled automatic approval is no longer an admin", nil
	}
	it, err := lockItemRow(ctx, tx, wsID, item.ProjectID, item.Number)
	if err != nil {
		return "", err
	}
	var to *uuid.UUID
	var pol ApprovalPolicy
	for _, st := range t.SignedStatusIDs {
		var inWorkflow bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM statuses WHERE id = $1 AND workflow_id = $2)`,
			st, it.workflow).Scan(&inWorkflow); err != nil {
			return "", err
		}
		if !inWorkflow {
			continue
		}
		got, ok, err := projectPolicyOf(ctx, tx, item.ProjectID, it.workflow, st)
		if err != nil {
			return "", err
		}
		if ok {
			to, pol = &st, got
			break
		}
	}
	if to == nil {
		return "the signed status of the template requires no approval in this workflow", nil
	}
	if err := checkTransition(ctx, tx, it.workflow, it.status, *to); err != nil {
		return "the workflow has no transition into the signed status", nil
	}
	reqID := newID()
	row, err := insertRequest(ctx, tx, openParams{id: reqID, ws: wsID, item: it.id, from: it.status, to: *to, actor: approver}, pol, nil)
	if err != nil {
		return "", err
	}
	upd := UpdateItemParams{WorkspaceID: wsID, ProjectID: item.ProjectID, Number: item.Number,
		ActorID: approver, Version: it.version, StatusID: opt.Of(*to), approvalApply: reqID}
	if _, _, err := updateItemTx(ctx, tx, upd, checkedUpdate{}, map[string]any{"approval": map[string]any{"request_id": reqID, "auto": auto}}); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE approval_requests SET approvals = min_approvals, state = 'approved', closed_at = now(), closed_by = $2
		WHERE id = $1`, reqID, approver); err != nil {
		return "", err
	}
	row.approvals = row.minApprovals
	if err := appendEvent(ctx, tx, wsID, approver, "item", it.id, EventApprovalApplied,
		approvalPayload(row, map[string]any{"auto": auto})); err != nil {
		return "", err
	}
	// The system announces it: the approving admin is notified too.
	return "", appendEvent(ctx, tx, wsID, uuid.Nil, "item", it.id, EventDocumentReady, map[string]any{
		"template_id": t.ID, "template": t.Name, "auto": auto,
	})
}

// signDirect moves a freshly issued document into the template's signed
// status without an approval (ADR-0103): an ordinary status change, so the
// document project's rules run on it as on a person's move (the etibarnamə
// rule ticks the payment and the lease). actorID is who issued it (uuid.Nil:
// the system, for a rule). The status must require no approval: once an
// admin puts an approval on it, the approval decides and the document waits
// for a person. It returns why it did not sign, or "".
func signDirect(ctx context.Context, tx pgx.Tx, wsID, actorID uuid.UUID, t DocumentTemplate, item Item,
	direct map[string]any) (string, error) {
	// The admin who turned it on answers for every document signed so: once
	// they are no longer an active admin, documents wait for a person.
	if t.DirectSignBy == nil {
		return "the template has no admin who turned on signing without approval", nil
	}
	var admin bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1 AND m.user_id = $2 AND u.is_active AND m.role IN ('admin', 'owner'))`,
		wsID, *t.DirectSignBy).Scan(&admin); err != nil {
		return "", err
	}
	if !admin {
		return "the admin who turned on signing without approval is no longer an admin", nil
	}
	it, err := lockItemRow(ctx, tx, wsID, item.ProjectID, item.Number)
	if err != nil {
		return "", err
	}
	var to uuid.UUID
	err = tx.QueryRow(ctx, `SELECT s.id FROM statuses s
		WHERE s.workflow_id = $1 AND s.id = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM approval_policies ap WHERE ap.status_id = s.id)
		ORDER BY s.position, s.id LIMIT 1`, it.workflow, t.SignedStatusIDs).Scan(&to)
	if errors.Is(err, pgx.ErrNoRows) {
		return "every signed status of the template requires approval in this workflow", nil
	}
	if err != nil {
		return "", err
	}
	if it.status == to {
		return "", nil
	}
	if err := checkTransition(ctx, tx, it.workflow, it.status, to); err != nil {
		return "the workflow has no transition into the signed status", nil
	}
	direct["by"] = *t.DirectSignBy
	upd := UpdateItemParams{WorkspaceID: wsID, ProjectID: item.ProjectID, Number: item.Number,
		ActorID: actorID, Version: it.version, StatusID: opt.Of(to)}
	if _, _, err := updateItemTx(ctx, tx, upd, checkedUpdate{}, map[string]any{"direct_sign": direct}); err != nil {
		return "", err
	}
	return "", appendEvent(ctx, tx, wsID, uuid.Nil, "item", it.id, EventDocumentReady, map[string]any{
		"template_id": t.ID, "template": t.Name, "direct_sign": direct,
	})
}

// autoIssueDedupe is the duplicate key of an issue_document action in a rule.
func autoIssueDedupe(a Action) string {
	if a.TemplateID == nil {
		return a.Type
	}
	return fmt.Sprintf("%s:%s", a.Type, a.TemplateID)
}

// autoApproves reports whether a rule approves documents automatically
// (recorded in the rule's audit events).
func autoApproves(actions []Action) bool {
	return slices.ContainsFunc(actions, func(a Action) bool { return a.Type == ActionIssueDocument && a.Approve })
}

// switchedOnDay is the day (workspace time zone) the item's yes/no field was
// last switched on: from the item's audit events, the latest update that set
// it to true or its creation with it true. nil when it never was.
func switchedOnDay(ctx context.Context, q querier, wsID, itemID uuid.UUID, key string) (*time.Time, error) {
	var day time.Time
	err := q.QueryRow(ctx, `SELECT (e.occurred_at AT TIME ZONE w.timezone)::date
		FROM events e JOIN workspaces w ON w.id = e.workspace_id
		WHERE e.workspace_id = $1 AND e.entity_type = 'item' AND e.entity_id = $2
		  AND ((e.action = 'item.updated' AND e.payload->'changes'->('fields.' || $3)->'to' = 'true'::jsonb)
		    OR (e.action = 'item.created' AND e.payload->'fields'->$3 = 'true'::jsonb))
		ORDER BY e.occurred_at DESC, e.id DESC LIMIT 1`, wsID, itemID, key).Scan(&day)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // never switched on: the caller keeps its default
	}
	if err != nil {
		return nil, err
	}
	day = recur.Date(day)
	return &day, nil
}

// StartFromDueDate is the issue_document start_from value for the trigger
// item's own due date (ADR-0106).
const StartFromDueDate = "due_date"

// anchorOf reads a start_from anchor: the due date or a date field.
func anchorOf(due *string, fields map[string]any, from string) (time.Time, bool) {
	var raw string
	if from == StartFromDueDate {
		if due == nil {
			return time.Time{}, false
		}
		raw = *due
	} else {
		v, ok := fields[from].(string)
		if !ok {
			return time.Time{}, false
		}
		raw = v
	}
	d, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return time.Time{}, false
	}
	return d, true
}

// scheduleStart is where a schedule-anchored document starts (ADR-0106):
// the anchor itself (an installment's due date, paid early or late), or,
// when that period already ended before today, the latest monthly
// repetition of it whose period still covers today. Months are counted from
// the anchor, so a 31st stays the month's last day without drifting.
func scheduleStart(anchor time.Time, months int, today time.Time) time.Time {
	n := 0
	for n < 1200 && addMonths(anchor, n+months).Before(today) {
		n += months
	}
	return addMonths(anchor, n)
}

// ruleStartDay is where a document issued by hand starts, so that it matches
// what the template's enabled issue_document rules would issue:
//
//   - a rule with start_from (ADR-0106) dates it from the payment schedule:
//     with match, the latest due date (or date field) among the items
//     sharing the source's value whose start_on field, if any, is ticked
//     (the last paid installment); without match, the source's own anchor
//     (a new contract's loan date);
//   - a rule with only start_on and match (ADR-0104) starts it on the last
//     day that field was switched on, while that document is still in force.
//
// The latest candidate wins; none, or one whose period ends today: today.
func ruleStartDay(ctx context.Context, q querier, wsID uuid.UUID, t DocumentTemplate, src issueSource, today time.Time) (time.Time, error) {
	months, ok, err := sourceMonths(ctx, q, wsID, t, src.fields)
	if err != nil || !ok {
		return today, err
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT coalesce(a->>'match', ''), coalesce(a->>'start_on', ''), coalesce(a->>'start_from', '')
		FROM automation_rules r, jsonb_array_elements(r.actions) a
		WHERE r.workspace_id = $1 AND r.is_enabled AND a->>'type' = $2 AND a->>'template_id' = $3
		  AND (coalesce(a->>'start_from', '') <> '' OR (coalesce(a->>'match', '') <> '' AND coalesce(a->>'start_on', '') <> ''))`,
		wsID, ActionIssueDocument, t.ID.String())
	if err != nil {
		return today, err
	}
	type rule struct{ match, startOn, startFrom string }
	rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (rule, error) {
		var x rule
		err := r.Scan(&x.match, &x.startOn, &x.startFrom)
		return x, err
	})
	if err != nil {
		return today, err
	}
	var best *time.Time
	consider := func(d time.Time) {
		if best == nil || d.After(*best) {
			best = &d
		}
	}
	for _, r := range rules {
		// Saved rules were validated; skip anything that is not a field key
		// rather than build SQL from it.
		if (r.match != "" && !fieldKeyRe.MatchString(r.match)) || (r.startOn != "" && !fieldKeyRe.MatchString(r.startOn)) ||
			(r.startFrom != "" && r.startFrom != StartFromDueDate && !fieldKeyRe.MatchString(r.startFrom)) {
			continue
		}
		switch {
		case r.startFrom != "" && r.match == "":
			// The source itself is the trigger (a new contract).
			if d, ok := anchorOf(nil, src.fields, r.startFrom); ok && r.startFrom != StartFromDueDate {
				consider(scheduleStart(d, months, today))
			}
		case r.startFrom != "":
			v, ok := src.fields[r.match]
			if !ok || v == nil || v == "" {
				continue
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return today, err
			}
			args := []any{wsID, src.id, r.match, string(raw)}
			anchor := "i.due_date"
			if r.startFrom != StartFromDueDate {
				args = append(args, r.startFrom)
				n := strconv.Itoa(len(args))
				anchor = "(CASE WHEN i.fields->>$" + n + " ~ '^\\d{4}-\\d{2}-\\d{2}$' THEN (i.fields->>$" + n + ")::date END)"
			}
			paid := ""
			if r.startOn != "" {
				// Only paid installments count.
				args = append(args, r.startOn)
				paid = " AND i.fields->$" + strconv.Itoa(len(args)) + " = 'true'::jsonb"
			}
			var day *time.Time
			err = q.QueryRow(ctx, `SELECT max(`+anchor+`) FROM items i
				WHERE i.workspace_id = $1 AND i.deleted_at IS NULL AND i.id <> $2
				  AND i.fields @> jsonb_build_object($3::text, $4::jsonb)`+paid, args...).Scan(&day)
			if err != nil {
				return today, err
			}
			if day != nil {
				consider(scheduleStart(recur.Date(*day), months, today))
			}
		default:
			// start_on alone (ADR-0104): the day the field was last ticked.
			v, ok := src.fields[r.match]
			if !ok || v == nil || v == "" {
				continue
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return today, err
			}
			var day *time.Time
			err = q.QueryRow(ctx, `SELECT max((e.occurred_at AT TIME ZONE w.timezone)::date)
				FROM items i
				JOIN events e ON e.workspace_id = i.workspace_id AND e.entity_type = 'item' AND e.entity_id = i.id
				JOIN workspaces w ON w.id = i.workspace_id
				WHERE i.workspace_id = $1 AND i.deleted_at IS NULL AND i.id <> $2
				  AND i.fields @> jsonb_build_object($3::text, $4::jsonb)
				  AND ((e.action = 'item.updated' AND e.payload->'changes'->('fields.' || $5)->'to' = 'true'::jsonb)
				    OR (e.action = 'item.created' AND e.payload->'fields'->$5 = 'true'::jsonb))`,
				wsID, src.id, r.match, string(raw), r.startOn).Scan(&day)
			if err != nil {
				return today, err
			}
			if day == nil {
				continue
			}
			d := recur.Date(*day)
			if d.After(today) || addMonths(d, months).Before(today) {
				continue
			}
			consider(d)
		}
	}
	if best == nil {
		return today, nil
	}
	return handStart(*best, months, today), nil
}

// handStart is where a document issued by hand starts, given the start of
// the period that covers today. On the payment day that period ends today,
// so its document would expire the day it is issued: the next one starts
// today instead (ADR-0106 addendum).
func handStart(start time.Time, months int, today time.Time) time.Time {
	if addMonths(start, months).After(today) {
		return start
	}
	return today
}

// triggerAsHolder resolves a holders "trigger" action: the trigger must be a
// live, not cancelled holder subtask whose parent is a top-level item of the
// template's source project. nil holder: nothing to issue.
func triggerAsHolder(ctx context.Context, tx pgx.Tx, p AutoIssueParams, t DocumentTemplate) (uuid.UUID, *issueSource, error) {
	var h issueSource
	var parent uuid.UUID
	err := tx.QueryRow(ctx, `SELECT i.id, i.project_id, i.title, i.fields, par.id
		FROM items i
		JOIN item_types ty ON ty.id = i.item_type_id
		JOIN statuses st ON st.id = i.status_id
		JOIN items par ON par.id = i.parent_id
		WHERE i.id = $1 AND i.deleted_at IS NULL AND ty.key = $2 AND st.category <> 'canceled'
		  AND par.deleted_at IS NULL AND par.passive_at IS NULL AND par.parent_id IS NULL AND par.project_id = $3
		FOR SHARE OF i`, p.Trigger.ID, t.HolderTypeKey, *t.sourceID).Scan(&h.id, &h.projectID, &h.title, &h.fields, &parent)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, nil
	}
	if err != nil {
		return uuid.Nil, nil, err
	}
	return parent, &h, nil
}

// docPeriod is a document's first and last day.
type docPeriod struct{ start, end time.Time }

// schedule is a schedule-anchored issue (ADR-0106): the installment's due
// date and the workspace's today.
type schedule struct{ anchor, today time.Time }

// paidUntil is the next due date after the paid installment: the end of
// its one-month period (the period covering today, for an old anchor). A
// document valid through it needs no successor yet (ADR-0134).
func (s schedule) paidUntil() time.Time {
	return addMonths(scheduleStart(s.anchor, 1, s.today), 1)
}

// sourceCurrentPeriod is the period of the source's own (holder-less)
// latest live document of the template while it is still valid today; nil
// if none.
func sourceCurrentPeriod(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, t DocumentTemplate, srcID uuid.UUID, today time.Time) (*docPeriod, error) {
	if t.StartField == "" || t.EndField == "" {
		return nil, nil //nolint:nilnil // the template keeps no period
	}
	var fields map[string]any
	err := tx.QueryRow(ctx, `SELECT i.fields FROM document_issues d
		JOIN items i ON i.id = d.item_id JOIN statuses st ON st.id = i.status_id
		WHERE d.workspace_id = $1 AND d.template_id = $2 AND d.source_item_id = $3 AND d.holder_item_id IS NULL
		  AND i.deleted_at IS NULL AND st.category <> 'canceled'
		ORDER BY i.created_at DESC, i.id DESC LIMIT 1`, wsID, t.ID, srcID).Scan(&fields)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // the source has no document yet
	}
	if err != nil {
		return nil, err
	}
	startS, _ := fields[t.StartField].(string)
	endS, _ := fields[t.EndField].(string)
	start, err1 := time.Parse(time.DateOnly, startS)
	end, err2 := time.Parse(time.DateOnly, endS)
	if err1 != nil || err2 != nil || end.Before(today) || !end.After(start) {
		return nil, nil //nolint:nilnil // no usable current period
	}
	return &docPeriod{start: start, end: end}, nil
}
