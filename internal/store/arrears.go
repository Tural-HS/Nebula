package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/opt"
)

// Arrears (ADR-0159). The balance field of a payment item is the current
// month's. When a month closes on an unpaid late item, what was left of that
// month moves to item_arrears and the balance is refilled for the new month,
// so on its first day the project's balances add up to its plan. The item
// stays on its first unpaid month (due_date, ADR-0055); rows before that day
// are paid history. A payment settles the first unpaid month: the daily step
// then moves the item to the next one, or to the current month.
//
// It applies to projects whose report names the plan and the balance
// (ADR-0066) and whose cycle refills the balance every month.

// debtFields are the field keys the debt is computed from.
type debtFields struct{ plan, rest string }

// debtFieldsOf returns nil when the project keeps no arrears.
func debtFieldsOf(ctx context.Context, q querier, projectID uuid.UUID, c CycleInput) (*debtFields, error) {
	if c.DueDayField == nil || c.PaidField == nil {
		return nil, nil
	}
	var f debtFields
	err := q.QueryRow(ctx, `SELECT coalesce(report ->> 'plan_field', ''), coalesce(report ->> 'remaining_field', '')
		FROM project_rules WHERE project_id = $1`, projectID).Scan(&f.plan, &f.rest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, r := range c.Refill {
		if f.plan != "" && r.Target == f.rest && r.Source == f.plan {
			return &f, nil
		}
	}
	return nil, nil
}

// Arrear is what is left of one month.
type Arrear struct {
	Day    string  `json:"day"` // the payment day, YYYY-MM-DD
	Amount float64 `json:"amount"`
	Partly bool    `json:"partly"` // part of the month is paid
	// Closed: kept in item_arrears, editable on its own; false: the amount
	// is still the item's balance field.
	Closed bool `json:"closed"`
}

// ItemDebt is what a late item owes up to today, by month.
type ItemDebt struct {
	Total  float64  `json:"total"`
	Months []Arrear `json:"months"`
}

func cents(v float64) float64 { return math.Round(v*100) / 100 }

// amountOf reads a number field; ok is false when it is empty.
func amountOf(v json.RawMessage) (float64, bool) {
	var n *float64
	if len(v) == 0 || json.Unmarshal(v, &n) != nil || n == nil {
		return 0, false
	}
	return *n, true
}

// unpaidMonths lists the payment days from it's first unpaid one on, to the
// last day allowed: the first month's rest is the balance (an empty one: the
// whole month), each later month owes the plan. Used until the item has rows.
func (f debtFields) unpaidMonths(c CycleInput, it cycleItem, last time.Time, ended string) []Arrear {
	plan, _ := amountOf(it.fields[f.plan])
	first, ok := amountOf(it.fields[f.rest])
	if !ok {
		first = plan
	}
	due, err := time.Parse(time.DateOnly, *it.due)
	if err != nil || due.After(last) {
		return nil
	}
	out := []Arrear{{Day: *it.due, Amount: first, Partly: first < plan}}
	for m := periodStart(due).AddDate(0, 1, 0); !m.After(last) && plan > 0; m = m.AddDate(0, 1, 0) {
		if day, ok := c.dueIn(it, m); ok && day[:7] == m.Format(periodLayout) && day <= last.Format(time.DateOnly) && (ended == "" || day <= ended) {
			out = append(out, Arrear{Day: day, Amount: plan})
		}
	}
	return out
}

// debt adds up what a late item owes up to today: its closed months and the
// current one once its payment day came. nil: nothing is late.
func (f debtFields) debt(c CycleInput, it cycleItem, closed []Arrear, today time.Time, ended string) *ItemDebt {
	if !c.carries(it, today) {
		return nil
	}
	plan, _ := amountOf(it.fields[f.plan])
	var months []Arrear
	if len(closed) == 0 {
		months = f.unpaidMonths(c, it, today, ended)
	} else {
		for _, a := range closed {
			a.Closed, a.Partly = true, a.Amount < plan
			months = append(months, a)
		}
		lastDay, err := time.Parse(time.DateOnly, closed[len(closed)-1].Day)
		if err != nil {
			return nil
		}
		cur := it
		cur.due = nil
		if day, ok := c.dueIn(it, periodStart(lastDay).AddDate(0, 1, 0)); ok {
			cur.due = &day
			months = append(months, f.unpaidMonths(c, cur, today, ended)...)
		}
	}
	out := &ItemDebt{Months: []Arrear{}}
	for _, m := range months {
		if m.Amount > 0 && m.Day <= today.Format(time.DateOnly) && (ended == "" || m.Day <= ended || m.Day == *it.due) {
			out.Months = append(out.Months, m)
			out.Total = cents(out.Total + m.Amount)
		}
	}
	if out.Total <= 0 {
		return nil
	}
	return out
}

// keepArrears saves what is left of the months of a carried item up to
// period, the month being closed (or the last closed one).
func (f debtFields) keepArrears(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, c CycleInput, it cycleItem, period time.Time, ended string) error {
	var last *time.Time
	if err := tx.QueryRow(ctx, `SELECT max(a.due_date) FROM item_arrears a JOIN items i ON i.id = a.item_id
		WHERE a.item_id = $1 AND a.due_date >= i.due_date`, it.id).Scan(&last); err != nil {
		return err
	}
	end := period.AddDate(0, 1, -1)
	if last != nil {
		// The balance is of the month after the last kept one.
		day, ok := c.dueIn(it, periodStart(*last).AddDate(0, 1, 0))
		if !ok {
			return nil
		}
		it.due = &day
	}
	for _, m := range f.unpaidMonths(c, it, end, ended) {
		if ended != "" && m.Day > ended {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO item_arrears (workspace_id, item_id, due_date, amount)
			VALUES ($1, $2, $3::date, $4::numeric) ON CONFLICT (item_id, due_date) DO NOTHING`,
			wsID, it.id, m.Day, strconv.FormatFloat(max(m.Amount, 0), 'f', -1, 64)); err != nil {
			return err
		}
	}
	return nil
}

// refillUpdate opens the new month's balance of a carried item; the rest of
// the item stays. A customer whose lease ended owes no new month.
func (f debtFields) refillUpdate(it cycleItem, ended string) (UpdateItemParams, bool) {
	want := it.fields[f.plan]
	if ended != "" || len(want) == 0 {
		want = json.RawMessage("null")
	}
	cur := it.fields[f.rest]
	if len(cur) == 0 {
		cur = json.RawMessage("null")
	}
	if jsonEqual(cur, want) {
		return UpdateItemParams{}, false
	}
	return UpdateItemParams{Number: it.number, Version: it.version,
		Fields: opt.Of(map[string]json.RawMessage{f.rest: want})}, true
}

// carryMonth closes period on an unpaid late item: keepArrears, then the new
// month's balance. An item that cannot be edited now (e.g. locked by an
// approval) keeps neither, and is tried again by the daily step.
func carryMonth(ctx context.Context, tx pgx.Tx, wsID, projectID, actorID uuid.UUID, f debtFields, c CycleInput, it cycleItem,
	period time.Time, ended string, extra map[string]any) (*CycleItemError, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sp.Rollback(ctx) }()
	if err := f.keepArrears(ctx, sp, wsID, c, it, period, ended); err != nil {
		return nil, err
	}
	if u, ok := f.refillUpdate(it, ended); ok {
		u.WorkspaceID, u.ProjectID, u.ActorID = wsID, projectID, actorID
		if _, ie, err := applyCycleUpdate(ctx, sp, u, checkedUpdate{}, extra); err != nil || ie != nil {
			return ie, err
		}
	}
	return nil, sp.Commit(ctx)
}

// unkeptLate selects the late items of closed months without arrears: late
// before this table existed, moved to an earlier month by hand, or locked
// when the month closed. The daily step keeps them as the close would.
// Aliases as in dueCandidates.
const unkeptLate = `i.deleted_at IS NULL AND i.passive_at IS NULL AND s.category IN ('todo', 'in_progress')
	AND c.paid_field IS NOT NULL AND i.fields -> c.paid_field IS DISTINCT FROM 'true'::jsonb
	AND EXISTS (SELECT 1 FROM project_rules r WHERE r.project_id = c.project_id AND r.report ->> 'remaining_field' <> '')
	AND EXISTS (SELECT 1 FROM period_closes pc WHERE pc.project_id = c.project_id
		AND pc.period >= date_trunc('month', i.due_date::timestamp)::date)
	AND NOT EXISTS (SELECT 1 FROM item_arrears a WHERE a.item_id = i.id AND a.due_date >= i.due_date)`

// keepLate applies carryMonth to the unkept late items up to the last
// closed month.
func keepLate(ctx context.Context, tx pgx.Tx, wsID, projectID uuid.UUID, c CycleInput, today time.Time, ended map[int64]string, limit int) (int, error) {
	f, err := debtFieldsOf(ctx, tx, projectID, c)
	if err != nil || f == nil {
		return 0, err
	}
	var last *time.Time
	if err := tx.QueryRow(ctx, `SELECT max(period) FROM period_closes WHERE project_id = $1`, projectID).Scan(&last); err != nil || last == nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT `+cycleItemCols+`
		FROM items i JOIN statuses s ON s.id = i.status_id JOIN period_cycles c ON c.project_id = i.project_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND `+unkeptLate+`
		ORDER BY i.number LIMIT $3 FOR UPDATE OF i SKIP LOCKED`, wsID, projectID, limit)
	if err != nil {
		return 0, err
	}
	items, err := scanCycleItems(rows)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if !c.carries(it, today) {
			continue
		}
		ie, err := carryMonth(ctx, tx, wsID, projectID, uuid.Nil, *f, c, it, *last, ended[it.number],
			map[string]any{"cycle": map[string]any{"carry": true, "period": last.Format(periodLayout)}})
		if err != nil {
			return n, err
		}
		if ie == nil {
			n++
		}
	}
	return n, nil
}

// keptRest is what is left of the current month when a payment settles an
// earlier one: a part of the current month may already be in. The rules that
// run on a payment may have emptied the field meanwhile, so an empty one is
// read from the payment's journal (ADR-0135). nil: the whole month is open.
func (f debtFields) keptRest(ctx context.Context, q querier, it cycleItem) (json.RawMessage, error) {
	var has bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM item_arrears WHERE item_id = $1 AND due_date >= $2::date)`,
		it.id, it.due).Scan(&has); err != nil || !has {
		return nil, err // the balance is still the paid month's own
	}
	raw := it.fields[f.rest]
	if _, ok := amountOf(raw); !ok {
		err := q.QueryRow(ctx, `SELECT e.data -> 'changes' -> $3 -> 'from' FROM item_payment_effects e
			WHERE e.item_id = $1 AND e.data -> 'changes' ? $3 AND e.payment_event_id = (SELECT max(event_id) FROM item_payments
				WHERE item_id = $1 AND reverted_at IS NULL AND due_date = $2::date)
			ORDER BY e.id LIMIT 1`, it.id, it.due, "fields."+f.rest).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	plan, _ := amountOf(it.fields[f.plan])
	if v, ok := amountOf(raw); ok && v > 0 && v < plan {
		return raw, nil
	}
	return nil, nil
}

// nextArrear is the first month still owed after the one the item is on.
func nextArrear(ctx context.Context, q querier, itemID uuid.UUID) (*string, error) {
	var day *string
	err := q.QueryRow(ctx, `SELECT min(a.due_date)::text FROM item_arrears a JOIN items i ON i.id = a.item_id
		WHERE a.item_id = $1 AND a.due_date > i.due_date AND a.amount > 0`, itemID).Scan(&day)
	return day, err
}

// loadArrears are the items' rows from their first unpaid month on.
func loadArrears(ctx context.Context, q querier, ids []uuid.UUID) (map[uuid.UUID][]Arrear, error) {
	rows, err := q.Query(ctx, `SELECT a.item_id, a.due_date::text, a.amount::float8
		FROM item_arrears a JOIN items i ON i.id = a.item_id
		WHERE a.item_id = ANY($1) AND a.due_date >= i.due_date ORDER BY a.item_id, a.due_date`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]Arrear{}
	for rows.Next() {
		var id uuid.UUID
		var a Arrear
		if err := rows.Scan(&id, &a.Day, &a.Amount); err != nil {
			return nil, err
		}
		out[id] = append(out[id], a)
	}
	return out, rows.Err()
}

// loadCycleInput reads a project's enabled cycle; nil when it has none.
func loadCycleInput(ctx context.Context, q querier, projectID uuid.UUID) (*CycleInput, error) {
	c := CycleInput{Enabled: true}
	var refill []byte
	err := q.QueryRow(ctx, `SELECT day_of_month, clear_fields, refill, include_closed, reset_status_id, due_day_field, due_start_field, paid_field
		FROM period_cycles WHERE project_id = $1 AND is_enabled`, projectID).
		Scan(&c.DayOfMonth, &c.ClearFields, &refill, &c.IncludeClosed, &c.ResetStatusID, &c.DueDayField, &c.DueStartField, &c.PaidField)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, json.Unmarshal(refill, &c.Refill)
}

// debtsOf computes the debts of the project's late items among ids (nil:
// all), by item.
func debtsOf(ctx context.Context, q querier, wsID, projectID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*ItemDebt, *debtFields, error) {
	c, err := loadCycleInput(ctx, q, projectID)
	if err != nil || c == nil {
		return nil, nil, err
	}
	f, err := debtFieldsOf(ctx, q, projectID, *c)
	if err != nil || f == nil {
		return nil, nil, err
	}
	today, err := workspaceToday(ctx, q, wsID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := q.Query(ctx, `SELECT `+cycleItemCols+` FROM items i JOIN statuses s ON s.id = i.status_id
		WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.deleted_at IS NULL AND i.due_date < $3
		  AND s.category IN ('todo', 'in_progress') AND ($4::uuid[] IS NULL OR i.id = ANY($4))`, wsID, projectID, today, ids)
	if err != nil {
		return nil, nil, err
	}
	items, err := scanCycleItems(rows)
	if err != nil || len(items) == 0 {
		return nil, f, err
	}
	late := make([]uuid.UUID, len(items))
	for i, it := range items {
		late[i] = it.id
	}
	closed, err := loadArrears(ctx, q, late)
	if err != nil {
		return nil, nil, err
	}
	ended, err := endedDates(ctx, q, wsID, projectID)
	if err != nil {
		return nil, nil, err
	}
	out := map[uuid.UUID]*ItemDebt{}
	for _, it := range items {
		if d := f.debt(*c, it, closed[it.id], today, ended[it.number]); d != nil {
			out[it.id] = d
		}
	}
	return out, f, nil
}

// fillDebts sets Item.Debt on items of one project.
func fillDebts(ctx context.Context, q querier, wsID, projectID uuid.UUID, items []Item) error {
	var ids []uuid.UUID
	for _, it := range items {
		if it.Overdue {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	debts, _, err := debtsOf(ctx, q, wsID, projectID, ids)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Debt = debts[items[i].ID]
	}
	return nil
}

// WithDebt returns the item with its debt filled in.
func (s *Store) WithDebt(ctx context.Context, it Item, wsID uuid.UUID) (Item, error) {
	one := []Item{it}
	err := fillDebts(ctx, s.pool, wsID, it.ProjectID, one)
	return one[0], err
}

// SetArrear corrects what is left of one closed month (a part payment), for
// a member. The month the item is on cannot become zero here: that is the
// paid mark's job, which also moves the item on.
func (s *Store) SetArrear(ctx context.Context, wsID, projectID, actorID uuid.UUID, number int64, day string, amount float64) (Item, error) {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return Item{}, ErrNotFound
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > 1e12 {
		return Item{}, invalid("amount", "must be zero or more")
	}
	var out []Item
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id uuid.UUID
		var first, passive bool
		var was float64
		err := tx.QueryRow(ctx, `SELECT i.id, a.due_date = i.due_date, i.passive_at IS NOT NULL, a.amount::float8
			FROM items i JOIN item_arrears a ON a.item_id = i.id AND a.due_date = $4::date AND a.due_date >= i.due_date
			WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.number = $3 AND i.deleted_at IS NULL
			FOR UPDATE OF i, a`, wsID, projectID, number, day).Scan(&id, &first, &passive, &was)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if passive {
			return &ConflictError{Code: "item_passive", Message: "the item is passive"}
		}
		if first && amount == 0 {
			return &ConflictError{Code: "arrear_first_zero", Message: "mark the item as paid instead: the first unpaid month is settled by the paid field"}
		}
		if was != amount {
			if _, err := tx.Exec(ctx, `UPDATE item_arrears SET amount = $3::numeric, updated_at = now() WHERE item_id = $1 AND due_date = $2::date`,
				id, day, strconv.FormatFloat(amount, 'f', -1, 64)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE items SET version = version + 1, updated_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
		}
		it, err := scanItem(tx.QueryRow(ctx, itemSelect+` WHERE i.id = $1`, id))
		if err != nil {
			return err
		}
		if was != amount {
			if err := appendEvent(ctx, tx, wsID, actorID, "item", id, "item.updated", map[string]any{
				"changes": map[string]any{"arrears." + day: diff(was, amount)}, "snapshot": Snapshot(it)}); err != nil {
				return err
			}
		}
		out = []Item{it}
		return fillDebts(ctx, tx, wsID, projectID, out)
	})
	if err != nil {
		return Item{}, err
	}
	return out[0], nil
}

// syncLateCopies writes the whole debt into the balance of the copies that
// the project's item.late rules keep of its late items (ADR-0079, ADR-0120):
// a copy is made once, and the debt grows with every month.
func (s *Store) syncLateCopies(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT p.workspace_id, p.id, tp.id
		FROM automation_rules a
		JOIN LATERAL jsonb_array_elements(a.actions) act ON act ->> 'type' = 'create_linked'
		JOIN projects tp ON tp.workspace_id = a.workspace_id AND tp.key = act ->> 'project' AND tp.archived_at IS NULL
		JOIN period_cycles c ON c.workspace_id = a.workspace_id AND c.is_enabled AND c.paid_field IS NOT NULL
		JOIN projects p ON p.id = c.project_id AND p.archived_at IS NULL AND p.id <> tp.id
		JOIN project_rules r ON r.project_id = p.id AND act -> 'fields' ? (r.report ->> 'remaining_field')
		WHERE a.is_enabled AND a.trigger = '`+TriggerItemLate+`'`)
	if err != nil {
		return 0, err
	}
	type pair struct{ WS, Source, Target uuid.UUID }
	pairs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pair])
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, p := range pairs {
		k, err := s.syncCopiesOf(withSystem(ctx), p.WS, p.Source, p.Target)
		n += k
		if err != nil {
			errs = append(errs, fmt.Errorf("project %s: %w", p.Target, err))
		}
	}
	return n, errors.Join(errs...)
}

func (s *Store) syncCopiesOf(ctx context.Context, wsID, source, target uuid.UUID) (int, error) {
	n := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		n = 0
		debts, f, err := debtsOf(ctx, tx, wsID, source, nil)
		if err != nil || len(debts) == 0 {
			return err
		}
		ids := make([]uuid.UUID, 0, len(debts))
		for id := range debts {
			ids = append(ids, id)
		}
		rows, err := tx.Query(ctx, `SELECT src.id, i.number, i.version, i.fields -> $4
			FROM item_links l
			JOIN items src ON src.id = ANY($3) AND src.id IN (l.source_id, l.target_id)
			JOIN items i ON i.id = CASE WHEN l.source_id = src.id THEN l.target_id ELSE l.source_id END
			WHERE l.workspace_id = $1 AND i.project_id = $2 AND i.deleted_at IS NULL AND i.passive_at IS NULL
			ORDER BY i.number FOR UPDATE OF i SKIP LOCKED`, wsID, target, ids, f.rest)
		if err != nil {
			return err
		}
		type copyRow struct {
			Source  uuid.UUID
			Number  int64
			Version int
			Value   json.RawMessage
		}
		copies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[copyRow])
		if err != nil {
			return err
		}
		for _, cp := range copies {
			total := debts[cp.Source].Total
			if cur, ok := amountOf(cp.Value); ok && cur == total {
				continue
			}
			raw, err := json.Marshal(total)
			if err != nil {
				return err
			}
			u := UpdateItemParams{WorkspaceID: wsID, ProjectID: target, Number: cp.Number, Version: cp.Version,
				Fields: opt.Of(map[string]json.RawMessage{f.rest: raw})}
			changed, _, err := applyCycleUpdate(ctx, tx, u, checkedUpdate{}, map[string]any{"cycle": map[string]any{"debt": true}})
			if err != nil {
				return err
			}
			if changed {
				n++
			}
		}
		return nil
	})
	return n, err
}
