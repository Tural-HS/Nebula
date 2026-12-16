package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// Payment journal and undo (ADR-0135). A tick of a project's cycle paid
// field (ADR-0055) from not true to true is a payment. It is recorded in
// item_payments, keyed by the tick's item.updated event, with the item's
// late history for the paid due date as it was before the tick (the
// items_record_late_period trigger changes it). Everything the payment then
// causes is recorded in item_payment_effects by the code that causes it, in
// the same transaction: the rules' and the monthly cycle's item edits, the
// linked items delete_linked removes, the documents issue_document issues.
// The payment travels in the context (WithPayment) and in the payload of
// every event written while acting on it (PaymentEventKey), so rules that
// run on those events, in later jobs, act for the same payment.
//
// RevertPayment undoes one payment from that record as one audited
// operation. Its writes carry PaymentRevertKey: no rule runs on them (the
// revert itself puts back what the rules did), webhooks and notifications
// see them like any other edit.

const (
	// PaymentTickKey marks the item.updated event of a payment's tick.
	PaymentTickKey = "payment_tick"
	// PaymentEventKey is the payment (its tick's event ID) an event was
	// written for.
	PaymentEventKey = "payment_event"
	// PaymentRevertKey marks events written by a revert; it holds the
	// reverted payment's event ID.
	PaymentRevertKey = "payment_revert"
	// ActionPaymentReverted is the event of a reverted payment, on the paid item.
	ActionPaymentReverted = "item.payment_reverted"
	// ActionLateHistoryCorrected records a correction of an item's late
	// history by an operator (CorrectLateHistory).
	ActionLateHistoryCorrected = "item.late_history_corrected"
	// PaymentUndoWindow is how long the person who ticked may undo the
	// payment themselves: the one minute of the "Geri al" toast plus a short
	// grace for a click sent in its last second. Admins may revert it all day.
	PaymentUndoWindow = time.Minute + 10*time.Second
)

// Payment effect kinds (item_payment_effects.kind).
const (
	effectItemUpdate     = "item_update"
	effectLinkedDeleted  = "linked_deleted"
	effectDocumentIssued = "document_issued"
)

// ErrPaymentReverted means the payment this work belongs to was reverted
// meanwhile; the work is not done (a job retried later finds it so).
var ErrPaymentReverted = errors.New("payment reverted")

// PaymentRef is the payment an update recorded (Item.Payment): the client
// offers to undo it.
type PaymentRef struct {
	EventID int64 `json:"event_id"`
}

type paymentKey struct{}

type revertKey struct{}

// WithPayment makes ctx act for the payment eventID (0: for none).
func WithPayment(ctx context.Context, eventID int64) context.Context {
	return context.WithValue(ctx, paymentKey{}, eventID)
}

func paymentFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(paymentKey{}).(int64)
	return id
}

func revertFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(revertKey{}).(int64)
	return id
}

// PaymentOfEvent is the payment ev belongs to: its own ID for a tick, the
// payment it was written for otherwise, 0 for none.
func PaymentOfEvent(ev Event) int64 {
	if b, _ := ev.Payload[PaymentTickKey].(bool); b {
		return ev.ID
	}
	return payloadInt(ev.Payload[PaymentEventKey])
}

// IsPaymentRevert reports an event written by a revert.
func IsPaymentRevert(ev Event) bool {
	_, ok := ev.Payload[PaymentRevertKey]
	return ok
}

func payloadInt(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

// PaymentReverted reports whether the payment eventID was reverted.
func (s *Store) PaymentReverted(ctx context.Context, eventID int64) (bool, error) {
	var reverted bool
	err := s.pool.QueryRow(ctx, `SELECT reverted_at IS NOT NULL FROM item_payments WHERE event_id = $1`, eventID).Scan(&reverted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return reverted, err
}

// paymentGuard share-locks the payment ctx acts for, if any: a revert
// (which locks it exclusively) waits for this transaction and then sees
// its effects, or this transaction sees the revert that committed first
// and stops with ErrPaymentReverted.
func paymentGuard(ctx context.Context, q querier) (int64, error) {
	pid := paymentFrom(ctx)
	if pid == 0 {
		return 0, nil
	}
	var reverted bool
	err := q.QueryRow(ctx, `SELECT reverted_at IS NOT NULL FROM item_payments WHERE event_id = $1 FOR SHARE`, pid).Scan(&reverted)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil // not a recorded payment: act as without one
	}
	if err != nil {
		return 0, err
	}
	if reverted {
		return 0, ErrPaymentReverted
	}
	return pid, nil
}

func recordPaymentEffect(ctx context.Context, q querier, pid int64, kind string, itemID uuid.UUID, data map[string]any) error {
	_, err := q.Exec(ctx, `INSERT INTO item_payment_effects (payment_event_id, kind, item_id, data) VALUES ($1, $2, $3, $4)`,
		pid, kind, itemID, data)
	return err
}

// lateBefore is an item's late history for the due date a tick paid, as it
// was before the tick.
type lateBefore struct {
	Due     *string    `json:"due"`      // the due date paid (before the write)
	Period  *int       `json:"period"`   // its item_late_periods days; nil: no row
	Mark    *time.Time `json:"mark"`     // its open item_late_marks row; nil: none
	PaidDue *string    `json:"paid_due"` // the due date the tick's paid mark is for
	PaidOn  *string    `json:"paid_on"`  // that paid mark's day before; nil: none
	Overdue *time.Time `json:"overdue"`  // the item_overdue_marks row of Due; nil: none
}

// paymentPlan is what updateItemTx does for the journal.
type paymentPlan struct {
	id     int64 // the payment this write belongs to (0: none)
	tick   bool  // this write is a new payment
	before lateBefore
}

func isTrueValue(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// planPayment classifies an item write before it is made: part of a
// payment (the context's, or the cycle's roll or reset of a paid item), a
// new payment (a tick), or neither. It returns the context to continue with.
func planPayment(ctx context.Context, tx pgx.Tx, projectID, itemID uuid.UUID, curDue, newDue *string,
	changes, extra map[string]any) (context.Context, paymentPlan, error) {
	if revertFrom(ctx) != 0 {
		return ctx, paymentPlan{}, nil
	}
	if paymentFrom(ctx) != 0 {
		pid, err := paymentGuard(ctx, tx)
		return ctx, paymentPlan{id: pid}, err
	}
	fieldChange := false
	for k := range changes {
		if strings.HasPrefix(k, "fields.") {
			fieldChange = true
			break
		}
	}
	if !fieldChange {
		return ctx, paymentPlan{}, nil
	}
	var paidKey *string
	err := tx.QueryRow(ctx, `SELECT paid_field FROM period_cycles WHERE project_id = $1`, projectID).Scan(&paidKey)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && paidKey == nil) {
		return ctx, paymentPlan{}, nil
	}
	if err != nil {
		return ctx, paymentPlan{}, err
	}
	ch, _ := changes["fields."+*paidKey].(map[string]any)
	if ch == nil {
		return ctx, paymentPlan{}, nil
	}
	from, to := isTrueValue(ch["from"]), isTrueValue(ch["to"])
	switch {
	case to && !from:
		b, err := lateSnapshot(ctx, tx, itemID, curDue, newDue)
		return ctx, paymentPlan{tick: true, before: b}, err
	case from && !to:
		// The monthly cycle resetting a paid item (the roll, or the close)
		// acts for the payment of its current due date. An untick by hand
		// is not part of any payment.
		if _, cycle := extra["cycle"]; !cycle {
			return ctx, paymentPlan{}, nil
		}
		var pid int64
		err := tx.QueryRow(ctx, `SELECT event_id FROM item_payments
			WHERE item_id = $1 AND reverted_at IS NULL AND due_date IS NOT DISTINCT FROM $2::date
			ORDER BY event_id DESC LIMIT 1 FOR SHARE`, itemID, curDue).Scan(&pid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ctx, paymentPlan{}, nil
		}
		if err != nil {
			return ctx, paymentPlan{}, err
		}
		return WithPayment(ctx, pid), paymentPlan{id: pid}, nil
	}
	return ctx, paymentPlan{}, nil
}

// lateSnapshot reads the late history a tick is about to change.
func lateSnapshot(ctx context.Context, q querier, itemID uuid.UUID, curDue, newDue *string) (lateBefore, error) {
	b := lateBefore{Due: curDue, PaidDue: newDue}
	if curDue != nil {
		err := q.QueryRow(ctx, `SELECT
				(SELECT days_late FROM item_late_periods WHERE item_id = $1 AND due_date = $2::date),
				(SELECT marked_at FROM item_late_marks WHERE item_id = $1 AND due_date = $2::date),
				(SELECT marked_at FROM item_overdue_marks WHERE item_id = $1 AND due_date = $2::date)`,
			itemID, *curDue).Scan(&b.Period, &b.Mark, &b.Overdue)
		if err != nil {
			return b, err
		}
	}
	if newDue != nil {
		err := q.QueryRow(ctx, `SELECT paid_on::text FROM item_paid_marks WHERE item_id = $1 AND due_date = $2::date`,
			itemID, *newDue).Scan(&b.PaidOn)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return b, err
		}
	}
	return b, nil
}

// recordPayment writes the journal row of a tick (eventID) or the effect of
// a write that belongs to a payment.
func recordPayment(ctx context.Context, tx pgx.Tx, plan paymentPlan, wsID, itemID, actorID uuid.UUID, eventID int64,
	changes map[string]any) (*PaymentRef, error) {
	var ref *PaymentRef
	pid := plan.id
	if plan.tick {
		before, err := json.Marshal(plan.before)
		if err != nil {
			return nil, err
		}
		var actor *uuid.UUID
		if actorID != uuid.Nil {
			actor = &actorID
		}
		if _, err := tx.Exec(ctx, `INSERT INTO item_payments (event_id, workspace_id, item_id, due_date, paid_on, actor_id, late_before)
			SELECT $1, $2, $3, $4::date, (now() AT TIME ZONE w.timezone)::date, $5, $6 FROM workspaces w WHERE w.id = $2`,
			eventID, wsID, itemID, plan.before.Due, actor, before); err != nil {
			return nil, err
		}
		pid, ref = eventID, &PaymentRef{EventID: eventID}
	}
	if pid == 0 {
		return nil, nil
	}
	return ref, recordPaymentEffect(ctx, tx, pid, effectItemUpdate, itemID, map[string]any{"event_id": eventID, "changes": changes})
}

// ---------------------------------------------------------------------------
// Revert
// ---------------------------------------------------------------------------

// RevertPaymentParams select the payment to revert and who reverts it.
type RevertPaymentParams struct {
	WorkspaceID uuid.UUID
	ProjectID   uuid.UUID
	Number      int64
	// EventID is the payment (its tick's event); 0: the item's last payment
	// that is not reverted.
	EventID int64
	ActorID uuid.UUID
	// Admin: a workspace admin reverts any payment of the item on the day it
	// was made (workspace time zone). Others revert only their own, within
	// PaymentUndoWindow.
	Admin bool
}

// PaymentRevert is the outcome of RevertPayment.
type PaymentRevert struct {
	PaymentEventID     int64               `json:"payment_event_id"`
	AlreadyReverted    bool                `json:"already_reverted"`
	Item               Item                `json:"item"`
	Restored           []string            `json:"restored"`
	CancelledDocuments []string            `json:"cancelled_documents"`
	Skipped            []PaymentRevertSkip `json:"skipped"`
}

// PaymentRevertSkip is an effect the revert left as it is, and why:
// already_live (restored by hand), replaced (a live linked item of the same
// project took its place), deleted / already_cancelled (a document removed
// by hand), or the conflict code that refused it.
type PaymentRevertSkip struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
	By     string `json:"by,omitempty"`
}

// LastPayment describes an item's last payment that is not reverted.
type LastPayment struct {
	EventID   int64      `json:"event_id"`
	DueDate   *string    `json:"due_date"`
	PaidOn    string     `json:"paid_on"`
	ActorID   *uuid.UUID `json:"actor_id"`
	CreatedAt time.Time  `json:"created_at"`
	// Revertible: it was made today (workspace time zone).
	Revertible bool `json:"revertible"`
}

// LastPayment returns the item's last payment that is not reverted;
// ErrNotFound when there is none.
func (s *Store) LastPayment(ctx context.Context, wsID, projectID uuid.UUID, number int64) (LastPayment, error) {
	var lp LastPayment
	err := s.pool.QueryRow(ctx, `SELECT p.event_id, p.due_date::text, p.paid_on::text, p.actor_id, p.created_at,
			p.paid_on = (now() AT TIME ZONE w.timezone)::date
		FROM items i
		JOIN item_payments p ON p.item_id = i.id AND p.reverted_at IS NULL
		JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL
		ORDER BY p.event_id DESC LIMIT 1`, wsID, projectID, number).
		Scan(&lp.EventID, &lp.DueDate, &lp.PaidOn, &lp.ActorID, &lp.CreatedAt, &lp.Revertible)
	if errors.Is(err, pgx.ErrNoRows) {
		return LastPayment{}, ErrNotFound
	}
	return lp, err
}

type paymentEffect struct {
	kind   string
	itemID uuid.UUID
	data   map[string]any
}

// RevertPayment undoes a payment and what it caused, as recorded, in one
// transaction (ADR-0135): the item's edits by the tick, the rules and the
// monthly cycle go back to their values before the payment; its late
// history for the paid due date is put back; linked items it deleted are
// restored with their link unless another live one replaced them; documents
// it issued are cancelled (strict projects) or deleted, which releases their
// numbers. Reverting a reverted payment returns it with AlreadyReverted.
func (s *Store) RevertPayment(ctx context.Context, p RevertPaymentParams) (PaymentRevert, error) {
	var out PaymentRevert
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		out = PaymentRevert{Restored: []string{}, CancelledDocuments: []string{}, Skipped: []PaymentRevertSkip{}}
		// The item first, then the payment: the order every writer of a
		// payment's effects on it takes (updateItemTx locks the item, then
		// share-locks the payment).
		var itemID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM items
			WHERE workspace_id = $1 AND project_id = $2 AND number = $3 AND deleted_at IS NULL FOR UPDATE`,
			p.WorkspaceID, p.ProjectID, p.Number).Scan(&itemID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var (
			eid             int64
			actor           *uuid.UUID
			beforeRaw       []byte
			reverted, today bool
			fresh           bool
		)
		err = tx.QueryRow(ctx, `SELECT p.event_id, p.actor_id, p.late_before, p.reverted_at IS NOT NULL,
				p.paid_on = (now() AT TIME ZONE w.timezone)::date, p.created_at > now() - $3::interval
			FROM item_payments p JOIN workspaces w ON w.id = p.workspace_id
			WHERE p.item_id = $1 AND (($2::bigint = 0 AND p.reverted_at IS NULL) OR p.event_id = $2)
			ORDER BY p.event_id DESC LIMIT 1 FOR UPDATE OF p`, itemID, p.EventID, PaymentUndoWindow.String()).
			Scan(&eid, &actor, &beforeRaw, &reverted, &today, &fresh)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out.PaymentEventID = eid
		if !p.Admin && (actor == nil || *actor != p.ActorID) {
			return ErrForbidden
		}
		if reverted {
			out.AlreadyReverted = true
			out.Item, err = scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, itemID))
			return err
		}
		var later bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM item_payments
			WHERE item_id = $1 AND event_id > $2 AND reverted_at IS NULL)`, itemID, eid).Scan(&later); err != nil {
			return err
		}
		if later {
			return &ConflictError{Code: "payment_not_last", Message: "a later payment of this item is not reverted; revert it first"}
		}
		if !today {
			return &ConflictError{Code: "payment_revert_window", Message: "a payment can be reverted only on the day it was made"}
		}
		if !p.Admin && !fresh {
			return &ConflictError{Code: "payment_undo_expired", Message: "the time to undo this payment is over; ask an admin"}
		}
		var before lateBefore
		if err := json.Unmarshal(beforeRaw, &before); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT kind, item_id, data FROM item_payment_effects
			WHERE payment_event_id = $1 ORDER BY id`, eid)
		if err != nil {
			return err
		}
		effects, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (paymentEffect, error) {
			var e paymentEffect
			return e, r.Scan(&e.kind, &e.itemID, &e.data)
		})
		if err != nil {
			return err
		}

		rctx := context.WithValue(WithPayment(ctx, 0), revertKey{}, eid)
		for _, e := range effects {
			if e.kind != effectDocumentIssued {
				continue
			}
			key, cancelled, skip, err := revertDocument(rctx, tx, p.WorkspaceID, p.ActorID, e.itemID)
			if err != nil {
				return err
			}
			if cancelled {
				out.CancelledDocuments = append(out.CancelledDocuments, key)
			} else if skip != "" {
				out.Skipped = append(out.Skipped, PaymentRevertSkip{Key: key, Reason: skip})
			}
		}
		for _, e := range effects {
			if e.kind != effectLinkedDeleted {
				continue
			}
			key, restored, skip, err := revertLinkedDeleted(rctx, tx, p.WorkspaceID, p.ActorID, itemID, e)
			if err != nil {
				return err
			}
			if restored {
				out.Restored = append(out.Restored, key)
			} else {
				out.Skipped = append(out.Skipped, skip)
			}
		}
		// The late history before the item edits: the item's own formulas,
		// computed by the edit, then read it as it was.
		if err := restoreLateHistory(ctx, tx, p.WorkspaceID, itemID, before, rolledDues(effects, itemID, before.Due)); err != nil {
			return err
		}
		if err := revertItemEdits(rctx, tx, p.WorkspaceID, p.ActorID, itemID, effects); err != nil {
			return err
		}
		if err := requestFormulaRecompute(ctx, tx, p.WorkspaceID, ""); err != nil {
			return err
		}
		revID, err := appendEventID(rctx, tx, p.WorkspaceID, p.ActorID, "item", itemID, ActionPaymentReverted, map[string]any{
			"payment_event_id": eid, "restored": out.Restored, "cancelled_documents": out.CancelledDocuments, "skipped": out.Skipped,
		})
		if err != nil {
			return err
		}
		var by *uuid.UUID
		if p.ActorID != uuid.Nil {
			by = &p.ActorID
		}
		if _, err := tx.Exec(ctx, `UPDATE item_payments SET reverted_at = now(), reverted_by = $2, revert_event_id = $3
			WHERE event_id = $1`, eid, by, revID); err != nil {
			return err
		}
		out.Item, err = scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, itemID))
		return err
	})
	return out, err
}

// rolledDues are the due dates the payment's cycle writes gave the item
// (the roll into the next month), other than the paid one.
func rolledDues(effects []paymentEffect, itemID uuid.UUID, paid *string) []string {
	var out []string
	for _, e := range effects {
		if e.kind != effectItemUpdate || e.itemID != itemID {
			continue
		}
		changes, _ := e.data["changes"].(map[string]any)
		ch, _ := changes["due_date"].(map[string]any)
		to, ok := ch["to"].(string)
		if ok && (paid == nil || to != *paid) {
			out = append(out, to)
		}
	}
	return out
}

// restoreLateHistory puts back the late history the tick changed and drops
// the marks of the due dates the payment's roll introduced: they belonged
// to a period the payment opened.
func restoreLateHistory(ctx context.Context, tx pgx.Tx, wsID, itemID uuid.UUID, b lateBefore, rolled []string) error {
	if b.Due != nil {
		if b.Period == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM item_late_periods WHERE item_id = $1 AND due_date = $2::date`, itemID, *b.Due); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `INSERT INTO item_late_periods (workspace_id, item_id, due_date, days_late) VALUES ($1, $2, $3::date, $4)
			ON CONFLICT (item_id, due_date) DO UPDATE SET days_late = EXCLUDED.days_late, recorded_at = now()`, wsID, itemID, *b.Due, *b.Period); err != nil {
			return err
		}
		if b.Mark != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO item_late_marks (workspace_id, item_id, due_date, marked_at) VALUES ($1, $2, $3::date, $4)
				ON CONFLICT DO NOTHING`, wsID, itemID, *b.Due, *b.Mark); err != nil {
				return err
			}
		}
		if b.Overdue != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO item_overdue_marks (workspace_id, item_id, due_date, marked_at) VALUES ($1, $2, $3::date, $4)
				ON CONFLICT DO NOTHING`, wsID, itemID, *b.Due, *b.Overdue); err != nil {
				return err
			}
		}
	}
	if b.PaidDue != nil {
		if b.PaidOn == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM item_paid_marks WHERE item_id = $1 AND due_date = $2::date`, itemID, *b.PaidDue); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `INSERT INTO item_paid_marks (workspace_id, item_id, due_date, paid_on) VALUES ($1, $2, $3::date, $4::date)
			ON CONFLICT (item_id, due_date) DO UPDATE SET paid_on = EXCLUDED.paid_on`, wsID, itemID, *b.PaidDue, *b.PaidOn); err != nil {
			return err
		}
	}
	for _, d := range rolled {
		for _, table := range []string{"item_late_marks", "item_overdue_marks", "item_paid_marks"} {
			if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE item_id = $1 AND due_date = $2::date`, itemID, d); err != nil {
				return err
			}
		}
	}
	return nil
}

// revertItemEdits sets every key the payment's item edits touched back to
// its value before the first of them, item by item (the paid item first).
func revertItemEdits(ctx context.Context, tx pgx.Tx, wsID, actorID, paidItem uuid.UUID, effects []paymentEffect) error {
	order := []uuid.UUID{paidItem}
	firstFrom := map[uuid.UUID]map[string]any{paidItem: {}}
	for _, e := range effects {
		if e.kind != effectItemUpdate {
			continue
		}
		changes, _ := e.data["changes"].(map[string]any)
		if _, seen := firstFrom[e.itemID]; !seen {
			firstFrom[e.itemID] = map[string]any{}
			order = append(order, e.itemID)
		}
		for k, v := range changes {
			ch, _ := v.(map[string]any)
			if ch == nil {
				continue
			}
			if _, set := firstFrom[e.itemID][k]; !set {
				firstFrom[e.itemID][k] = ch["from"]
			}
		}
	}
	for _, id := range order {
		back := firstFrom[id]
		if len(back) == 0 {
			continue
		}
		var projectID uuid.UUID
		var number int64
		var version int
		err := tx.QueryRow(ctx, `SELECT project_id, number, version FROM items WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id).
			Scan(&projectID, &number, &version)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // deleted since: nothing to put back
		}
		if err != nil {
			return err
		}
		u := UpdateItemParams{WorkspaceID: wsID, ProjectID: projectID, Number: number, ActorID: actorID, Version: version, revert: true}
		fields := map[string]json.RawMessage{}
		for k, v := range back {
			switch {
			case k == "status_id":
				if sid, err := uuid.Parse(fmt.Sprint(v)); err == nil {
					u.StatusID = opt.Of(sid)
				}
			case k == "due_date":
				u.DueDate = optString(v)
			case k == "title":
				if s, ok := v.(string); ok {
					u.Title = opt.Of(s)
				}
			case k == "description":
				u.Description = optString(v)
			case k == "assignee_id":
				if s, ok := v.(string); ok {
					if aid, err := uuid.Parse(s); err == nil {
						u.AssigneeID = opt.Of(aid)
					}
				} else if v == nil {
					u.AssigneeID = opt.Null[uuid.UUID]()
				}
			case strings.HasPrefix(k, "fields."):
				raw, err := json.Marshal(v)
				if err != nil {
					return err
				}
				fields[strings.TrimPrefix(k, "fields.")] = raw
			}
		}
		if len(fields) > 0 {
			u.Fields = opt.Of(fields)
		}
		in, err := checkUpdate(u)
		if err != nil {
			return err
		}
		if _, _, err := updateItemTx(ctx, tx, u, in, nil); err != nil {
			return err
		}
	}
	return nil
}

func optString(v any) opt.Field[string] {
	if s, ok := v.(string); ok {
		return opt.Of(s)
	}
	return opt.Null[string]()
}

// revertDocument cancels (strict project) or deletes a document the
// payment issued; either releases its number (ADR-0109, ADR-0121). A
// document already removed by hand is skipped, and so is one a conflict
// holds (e.g. waiting for approval): the reason is reported.
func revertDocument(ctx context.Context, tx pgx.Tx, wsID, actorID, docID uuid.UUID) (key string, cancelled bool, skip string, err error) {
	var projectID, workflowID uuid.UUID
	var number int64
	var version int
	var deleted, strict bool
	var category string
	err = tx.QueryRow(ctx, `SELECT i.project_id, i.number, i.version, p.key || '-' || i.number, i.deleted_at IS NOT NULL,
			s.category, t.workflow_id, p.strict_cancel
		FROM items i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id
		JOIN item_types t ON t.id = i.item_type_id
		WHERE i.id = $1 AND i.workspace_id = $2 FOR UPDATE OF i`, docID, wsID).
		Scan(&projectID, &number, &version, &key, &deleted, &category, &workflowID, &strict)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, "", nil
	}
	if err != nil {
		return "", false, "", err
	}
	// The action's dedupe key goes with the payment: the real payment of
	// the same month, ticked later, issues its document again.
	if _, err := tx.Exec(ctx, `UPDATE document_issues SET auto_key = NULL WHERE item_id = $1`, docID); err != nil {
		return key, false, "", err
	}
	if deleted {
		return key, false, "deleted", nil
	}
	if category == "canceled" {
		return key, false, "already_cancelled", nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return key, false, "", err
	}
	if strict {
		var cancel uuid.UUID
		err = sp.QueryRow(ctx, `SELECT id FROM statuses WHERE workflow_id = $1 AND category = 'canceled'
			ORDER BY position LIMIT 1`, workflowID).Scan(&cancel)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = sp.Rollback(ctx)
			return key, false, "no_cancel_status", nil
		}
		if err == nil {
			u := UpdateItemParams{WorkspaceID: wsID, ProjectID: projectID, Number: number, ActorID: actorID, Version: version,
				StatusID: opt.Of(cancel), revert: true}
			_, _, err = updateItemTx(ctx, sp, u, checkedUpdate{}, nil)
		}
	} else {
		err = deleteItemTx(ctx, sp, wsID, projectID, number, nil, actorID, nil)
	}
	var ce *ConflictError
	if errors.As(err, &ce) {
		_ = sp.Rollback(ctx)
		return key, false, ce.Code, nil
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		return key, false, "", err
	}
	return key, true, "", sp.Commit(ctx)
}

// revertLinkedDeleted restores a linked item the payment deleted, with its
// link, unless it is live again or another live item of its project is
// linked to the paid item now (it took its place).
func revertLinkedDeleted(ctx context.Context, tx pgx.Tx, wsID, actorID, paidItem uuid.UUID, e paymentEffect) (string, bool, PaymentRevertSkip, error) {
	var projectID uuid.UUID
	var number int64
	var key string
	var deleted bool
	err := tx.QueryRow(ctx, `SELECT i.project_id, i.number, p.key || '-' || i.number, i.deleted_at IS NOT NULL
		FROM items i JOIN projects p ON p.id = i.project_id WHERE i.id = $1 AND i.workspace_id = $2 FOR UPDATE OF i`,
		e.itemID, wsID).Scan(&projectID, &number, &key, &deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, PaymentRevertSkip{Reason: "not_found"}, nil
	}
	if err != nil {
		return "", false, PaymentRevertSkip{}, err
	}
	if !deleted {
		return key, false, PaymentRevertSkip{Key: key, Reason: "already_live"}, nil
	}
	var other string
	err = tx.QueryRow(ctx, `SELECT p.key || '-' || o.number FROM item_links l
		JOIN items o ON o.id = CASE WHEN l.source_id = $1 THEN l.target_id ELSE l.source_id END
		JOIN projects p ON p.id = o.project_id
		WHERE (l.source_id = $1 OR l.target_id = $1) AND l.workspace_id = $2 AND o.project_id = $3 AND o.deleted_at IS NULL
		ORDER BY o.number LIMIT 1`, paidItem, wsID, projectID).Scan(&other)
	if err == nil {
		return key, false, PaymentRevertSkip{Key: key, Reason: "replaced", By: other}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return key, false, PaymentRevertSkip{}, err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return key, false, PaymentRevertSkip{}, err
	}
	if err = restoreItemTx(ctx, sp, wsID, projectID, number, actorID); err == nil {
		err = relink(ctx, sp, wsID, actorID, e.data)
	}
	var ce *ConflictError
	if errors.As(err, &ce) {
		_ = sp.Rollback(ctx)
		return key, false, PaymentRevertSkip{Key: key, Reason: ce.Code}, nil
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		return key, false, PaymentRevertSkip{}, err
	}
	return key, true, PaymentRevertSkip{}, sp.Commit(ctx)
}

// relink adds back the link delete_linked removed with the item.
func relink(ctx context.Context, tx pgx.Tx, wsID, actorID uuid.UUID, data map[string]any) error {
	src, err1 := uuid.Parse(fmt.Sprint(data["source_id"]))
	dst, err2 := uuid.Parse(fmt.Sprint(data["target_id"]))
	typ, _ := data["type"].(string)
	if err1 != nil || err2 != nil || typ == "" {
		return nil
	}
	var by *uuid.UUID
	if actorID != uuid.Nil {
		by = &actorID
	}
	id := newID()
	tag, err := tx.Exec(ctx, `INSERT INTO item_links (id, workspace_id, source_id, target_id, type, created_by)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`, id, wsID, src, dst, typ, by)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return linkEvents(ctx, tx, wsID, actorID, "link.added", id, typ, src, dst)
}

// ---------------------------------------------------------------------------
// Correcting late history by hand
// ---------------------------------------------------------------------------

// LateHistoryCorrection lists the late-history rows to remove from one item
// and the open late mark to put back. Due dates are YYYY-MM-DD.
type LateHistoryCorrection struct {
	WorkspaceID        uuid.UUID
	ItemID             uuid.UUID
	ActorID            uuid.UUID // uuid.Nil: the system
	RemovePeriods      []string  // item_late_periods rows (periods recorded as ended late)
	RemovePaidMarks    []string  // item_paid_marks rows (first-tick days)
	RemoveLateMarks    []string  // item_late_marks rows (item.late already emitted)
	RemoveOverdueMarks []string  // item_overdue_marks rows (item.overdue already emitted)
	// AddLateMark: the due date whose item.late was emitted, with when.
	AddLateMark   *string
	AddLateMarkAt *time.Time
	// ReleaseAutoIssuePeriods: periods whose auto-issued documents (keyed
	// on this item as the trigger) were cancelled or deleted; their dedupe
	// keys are cleared so the genuine payment issues them again. A live
	// document of such a period refuses the whole correction.
	ReleaseAutoIssuePeriods []string
	Reason                  string
	DryRun                  bool
}

// LateHistory is an item's late-history rows.
type LateHistory struct {
	Periods      map[string]int    `json:"periods"`
	PaidMarks    map[string]string `json:"paid_marks"`
	LateMarks    []string          `json:"late_marks"`
	OverdueMarks []string          `json:"overdue_marks"`
	// AutoIssueKeys: "period:PROJECT-n" of documents whose auto-issue key
	// names this item as the trigger.
	AutoIssueKeys []string `json:"auto_issue_keys"`
}

func readLateHistory(ctx context.Context, q querier, itemID uuid.UUID) (LateHistory, error) {
	h := LateHistory{Periods: map[string]int{}, PaidMarks: map[string]string{}, LateMarks: []string{}, OverdueMarks: []string{}, AutoIssueKeys: []string{}}
	rows, err := q.Query(ctx, `SELECT 'p', due_date::text, days_late::text FROM item_late_periods WHERE item_id = $1
		UNION ALL SELECT 'm', due_date::text, paid_on::text FROM item_paid_marks WHERE item_id = $1
		UNION ALL SELECT 'l', due_date::text, '' FROM item_late_marks WHERE item_id = $1
		UNION ALL SELECT 'o', due_date::text, '' FROM item_overdue_marks WHERE item_id = $1
		UNION ALL SELECT 'k', split_part(d.auto_key, ':', 3), p.key || '-' || i.number FROM document_issues d
			JOIN items i ON i.id = d.item_id JOIN projects p ON p.id = i.project_id
			WHERE d.auto_key IS NOT NULL AND split_part(d.auto_key, ':', 2) = $1::uuid::text
		ORDER BY 1, 2, 3`, itemID)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, due, v string
		if err := rows.Scan(&kind, &due, &v); err != nil {
			return h, err
		}
		switch kind {
		case "p":
			var n int
			_, _ = fmt.Sscan(v, &n)
			h.Periods[due] = n
		case "m":
			h.PaidMarks[due] = v
		case "l":
			h.LateMarks = append(h.LateMarks, due)
		case "o":
			h.OverdueMarks = append(h.OverdueMarks, due)
		case "k":
			h.AutoIssueKeys = append(h.AutoIssueKeys, due+":"+v)
		}
	}
	return h, rows.Err()
}

// CorrectLateHistory removes late-history rows that wrong edits left (e.g.
// payments ticked by mistake before the journal of ADR-0135 existed, which
// RevertPayment cannot see), puts back an open late mark, records
// item.late_history_corrected with both states and restarts the formula
// recompute, so risk values follow. It changes no item field. With DryRun
// it returns the states and writes nothing.
func (s *Store) CorrectLateHistory(ctx context.Context, c LateHistoryCorrection) (before, after LateHistory, err error) {
	if c.AddLateMark != nil && c.AddLateMarkAt == nil {
		now := time.Now()
		c.AddLateMarkAt = &now
	}
	for _, list := range [][]string{c.RemovePeriods, c.RemovePaidMarks, c.RemoveLateMarks, c.RemoveOverdueMarks, c.ReleaseAutoIssuePeriods} {
		for _, d := range list {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return before, after, invalid("due_date", "%q is not a YYYY-MM-DD date", d)
			}
		}
	}
	if c.AddLateMark != nil {
		if _, err := time.Parse(time.DateOnly, *c.AddLateMark); err != nil {
			return before, after, invalid("due_date", "%q is not a YYYY-MM-DD date", *c.AddLateMark)
		}
	}
	errDry := errors.New("dry run")
	err = s.inTx(withSystem(ctx), func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE id = $1 AND workspace_id = $2 FOR UPDATE)`,
			c.ItemID, c.WorkspaceID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		var err error
		if before, err = readLateHistory(ctx, tx, c.ItemID); err != nil {
			return err
		}
		del := []struct {
			table string
			dues  []string
		}{
			{"item_late_periods", c.RemovePeriods}, {"item_paid_marks", c.RemovePaidMarks},
			{"item_late_marks", c.RemoveLateMarks}, {"item_overdue_marks", c.RemoveOverdueMarks},
		}
		for _, d := range del {
			if len(d.dues) == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `DELETE FROM `+d.table+` WHERE item_id = $1 AND due_date = ANY($2::date[])`, c.ItemID, d.dues); err != nil {
				return err
			}
		}
		if c.AddLateMark != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO item_late_marks (workspace_id, item_id, due_date, marked_at) VALUES ($1, $2, $3::date, $4)
				ON CONFLICT DO NOTHING`, c.WorkspaceID, c.ItemID, *c.AddLateMark, *c.AddLateMarkAt); err != nil {
				return err
			}
		}
		if len(c.ReleaseAutoIssuePeriods) > 0 {
			var live []string
			if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(p.key || '-' || i.number ORDER BY i.number), '{}')
				FROM document_issues d JOIN items i ON i.id = d.item_id JOIN projects p ON p.id = i.project_id
				JOIN statuses st ON st.id = i.status_id
				WHERE d.workspace_id = $1 AND d.auto_key IS NOT NULL AND split_part(d.auto_key, ':', 2) = $2::uuid::text
				  AND split_part(d.auto_key, ':', 3) = ANY($3::text[])
				  AND i.deleted_at IS NULL AND st.category <> 'canceled'`,
				c.WorkspaceID, c.ItemID, c.ReleaseAutoIssuePeriods).Scan(&live); err != nil {
				return err
			}
			if len(live) > 0 {
				return &ConflictError{Code: "document_live", Message: "cancel or delete these documents first: " + strings.Join(live, ", ")}
			}
			if _, err := tx.Exec(ctx, `UPDATE document_issues SET auto_key = NULL
				WHERE workspace_id = $1 AND auto_key IS NOT NULL AND split_part(auto_key, ':', 2) = $2::uuid::text
				  AND split_part(auto_key, ':', 3) = ANY($3::text[])`,
				c.WorkspaceID, c.ItemID, c.ReleaseAutoIssuePeriods); err != nil {
				return err
			}
		}
		if after, err = readLateHistory(ctx, tx, c.ItemID); err != nil {
			return err
		}
		if c.DryRun {
			return errDry
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM workspaces WHERE id = $1 FOR SHARE`, c.WorkspaceID); err != nil {
			return err
		}
		if err := requestFormulaRecompute(ctx, tx, c.WorkspaceID, ""); err != nil {
			return err
		}
		actx := ctx
		if c.ActorID == uuid.Nil {
			actx = withSystem(ctx)
		}
		return appendEvent(actx, tx, c.WorkspaceID, c.ActorID, "item", c.ItemID, ActionLateHistoryCorrected,
			map[string]any{"before": before, "after": after, "reason": c.Reason})
	})
	if errors.Is(err, errDry) {
		err = nil
	}
	return before, after, err
}
