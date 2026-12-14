package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Tural-HS/Nebula/internal/formula"
	"github.com/Tural-HS/Nebula/internal/recur"
)

// Formula fields (ADR-0030). A formula is compiled when its definition is
// saved and again whenever values are computed; the stored options carry
// the derived facts (result type, references, volatile, calendar) so SQL can
// find dependents without parsing.
//
// Values are computed on write: every item create, update, import, bulk
// edit and recurring item runs the workspace's active formulas over the
// item's new fields and stores the results in items.fields. A background
// pass (RecomputeFormulas) rewrites existing items when a formula changes,
// when the working-day calendar or time zone changes, and once per local
// day for formulas that use today().

// FieldFormula is the formula field type. Its stored value is the result in
// the form of the matching plain type (JSON number, "YYYY-MM-DD", boolean),
// or {"error": code} when it cannot be computed (e.g. division by zero).
const FieldFormula = "formula"

const (
	defaultFormulaScale = 2
	// maxFormulaChain bounds formulas that use formulas: a -> b -> c ...
	maxFormulaChain = 10
	// formulaBatch is how many items one recompute transaction rewrites.
	formulaBatch = 500
)

// FormulaOptions is options.formula of a formula field. Expression, Scale,
// Link and Bands are set by admins; the rest is derived on save.
type FormulaOptions struct {
	Expression string       `json:"expression"`
	Scale      *int         `json:"scale,omitempty"` // decimals of a number result (0..10)
	Link       *FormulaLink `json:"link,omitempty"`  // ADR-0089: the project the link built-ins read
	Bands      []float64    `json:"bands,omitempty"` // ADR-0089: [green max, yellow max] of a number result
	ResultType string       `json:"result_type"`     // number, date or boolean
	Refs       []string     `json:"refs"`            // field keys and built-ins used
	Volatile   bool         `json:"volatile,omitempty"`
	Calendar   bool         `json:"calendar,omitempty"`
}

// FormulaLink ties a formula to the items of another project that share the
// value of a match field (ADR-0089), like copy_fields does (ADR-0056).
// ProjectID is derived on save; the database trigger that restarts the
// recompute when those items change looks it up.
type FormulaLink struct {
	Project   string    `json:"project"` // project key, e.g. "MAH"
	Match     string    `json:"match"`   // text or number field key, e.g. "nv_number"
	ProjectID uuid.UUID `json:"project_id"`
}

// FormulaLinkInput is the admin-editable part of a link.
type FormulaLinkInput struct {
	Project string `json:"project"`
	Match   string `json:"match"`
}

// FormulaInput is the admin-editable part of a formula.
type FormulaInput struct {
	Expression string            `json:"expression"`
	Scale      *int              `json:"scale"`
	Link       *FormulaLinkInput `json:"link"`
	Bands      []float64         `json:"bands"`
}

// LinkOverdueRef is the built-in a linked formula reads (ADR-0089): the most
// days any live linked item is overdue (0 when none is; empty when the item
// has no match value or no item shares it). Overdue means what it means
// everywhere else: a due date before the workspace's today and a status that
// is not done or cancelled.
const LinkOverdueRef = "@link_overdue"

// LinkLateTotalRef is the cumulative built-in of a linked formula
// (ADR-0102): the days late of every period of the linked items, summed.
// A period that ended late (paid late, or given its next due date by the
// monthly cycle while late) keeps its days in item_late_periods, so paying never lowers the value;
// the current period adds its overdue days while it is open. Empty exactly
// when @link_overdue is.
const LinkLateTotalRef = "@link_late_total"

// isLinkRef says whether ref is a built-in that reads the linked project.
func isLinkRef(ref string) bool { return ref == LinkOverdueRef || ref == LinkLateTotalRef }

// CardChildrenRef counts an item's card-only subtasks (ADR-0118): the live
// (not deleted) children whose type is shown only in the parent's card
// (item_types.card_only, ADR-0099, e.g. a lease's drivers) and whose status
// is not cancelled. 0 when there are none; empty for an item that is itself
// a subtask. It needs no link: the children are the item's own.
const CardChildrenRef = "@card_children"

// cardChildrenSQL counts the card-only children of $1 that are not
// cancelled (items_parent_idx).
const cardChildrenSQL = `SELECT count(*) FROM items c
	JOIN item_types t ON t.id = c.item_type_id
	JOIN statuses s ON s.id = c.status_id
	WHERE c.parent_id = $1 AND c.deleted_at IS NULL AND t.card_only AND s.category <> 'canceled'`

// formulaItem is the item a formula is computed for: its id (uuid.Nil for
// an item not inserted yet, which has no children) and whether it is a
// subtask.
type formulaItem struct {
	id      uuid.UUID
	subtask bool
}

// maxBand bounds band limits: a day count, not an amount.
const maxBand = 1e6

// input returns the admin-editable part of o, to recompile it.
func (o *FormulaOptions) input() FormulaInput {
	if o == nil {
		return FormulaInput{}
	}
	in := FormulaInput{Expression: o.Expression, Scale: o.Scale, Bands: o.Bands}
	if o.Link != nil {
		in.Link = &FormulaLinkInput{Project: o.Link.Project, Match: o.Link.Match}
	}
	return in
}

// FormulaError is a compile error with its position, so the UI can point at
// the problem. It is also a ValidationError for the API's 422 shape.
type FormulaError struct {
	Position int    `json:"position"`
	Message  string `json:"message"`
}

// formulaDef is the subset of a definition that compiling needs.
type formulaDef struct {
	key      string
	typ      string
	archived bool
	formula  *FormulaOptions
}

// loadFormulaDefs returns every definition of the workspace by key.
func loadFormulaDefs(ctx context.Context, q querier, wsID uuid.UUID) (map[string]formulaDef, error) {
	rows, err := q.Query(ctx, `SELECT key, field_type, archived_at IS NOT NULL, options FROM field_definitions WHERE workspace_id = $1`, wsID)
	if err != nil {
		return nil, err
	}
	defs := map[string]formulaDef{}
	var d formulaDef
	var opts FieldOptions
	_, err = pgx.ForEachRow(rows, []any{&d.key, &d.typ, &d.archived, &opts}, func() error {
		d.formula = opts.Formula
		defs[d.key] = d
		opts = FieldOptions{}
		return nil
	})
	return defs, err
}

// plainFormulaType maps a field type to the type a formula sees.
func plainFormulaType(t string) (formula.Type, bool) {
	switch t {
	case FieldNumber:
		return formula.TypeNumber, true
	case FieldDate:
		return formula.TypeDate, true
	case FieldBoolean:
		return formula.TypeBool, true
	}
	return 0, false
}

// formulaResolver resolves references against defs for the formula self;
// linked says whether it has a link (only then are the link built-ins known).
func formulaResolver(defs map[string]formulaDef, self string, linked bool) formula.Resolver {
	return func(ref string) (formula.Type, error) {
		if ref == formula.DueDateRef {
			return formula.TypeDate, nil
		}
		if ref == CardChildrenRef {
			return formula.TypeNumber, nil
		}
		if isLinkRef(ref) {
			if !linked {
				return 0, fmt.Errorf("%s needs a linked project (options.formula.link)", ref)
			}
			return formula.TypeNumber, nil
		}
		if strings.HasPrefix(ref, "@") {
			return 0, fmt.Errorf("unknown field %q (built-in fields: %s, %s, %s, %s)", ref, formula.DueDateRef, CardChildrenRef, LinkOverdueRef, LinkLateTotalRef)
		}
		if ref == self {
			return 0, errors.New("a formula cannot use its own value")
		}
		d, ok := defs[ref]
		switch {
		case !ok:
			return 0, fmt.Errorf("unknown field %q", ref)
		case d.archived:
			return 0, fmt.Errorf("field %q is archived", ref)
		case d.typ == FieldFormula:
			if d.formula != nil {
				if t, ok := formula.ParseType(d.formula.ResultType); ok {
					return t, nil
				}
			}
			return 0, fmt.Errorf("formula field %q is invalid", ref)
		}
		if t, ok := plainFormulaType(d.typ); ok {
			return t, nil
		}
		if d.typ == FieldMoney {
			// Amounts in different currencies must never be mixed, and a
			// formula has no currency of its own yet (ADR-0044).
			return 0, fmt.Errorf("field %q is a money field; formulas cannot use money fields yet (amounts may be in different currencies)", ref)
		}
		return 0, fmt.Errorf("field %q is a %s field; formulas can use number, date, boolean and formula fields", ref, d.typ)
	}
}

func formulaValidation(err error) error {
	var fe *formula.Error
	if errors.As(err, &fe) {
		return &ValidationError{Field: "options.formula.expression", Message: fe.Error()}
	}
	return err
}

// compileFormulaDef validates in for the field key against the workspace's
// definitions (and, for a link, its projects) and returns the options to
// store. The cycle check treats in as key's new expression.
func compileFormulaDef(ctx context.Context, q querier, wsID uuid.UUID, defs map[string]formulaDef, key string, in FormulaInput) (*FormulaOptions, *formula.Program, error) {
	expr := strings.TrimSpace(in.Expression)
	prog, err := formula.Compile(expr, formulaResolver(defs, key, in.Link != nil))
	if err != nil {
		return nil, nil, formulaValidation(err)
	}
	link, err := compileFormulaLink(ctx, q, wsID, defs, in.Link)
	if err != nil {
		return nil, nil, err
	}
	// A linked value changes with the date (overdue days) like today().
	usesLink := slices.ContainsFunc(prog.Refs, isLinkRef)
	if link != nil && !usesLink {
		return nil, nil, invalid("options.formula.link", "the expression does not use %s or %s; remove the link or use one", LinkOverdueRef, LinkLateTotalRef)
	}
	out := &FormulaOptions{Expression: expr, Link: link, ResultType: prog.Result.String(), Refs: prog.Refs,
		Volatile: prog.Volatile || usesLink, Calendar: prog.Calendar}
	if out.Refs == nil {
		out.Refs = []string{}
	}
	switch {
	case prog.Result == formula.TypeNumber:
		scale := defaultFormulaScale
		if in.Scale != nil {
			scale = *in.Scale
		}
		if scale < 0 || scale > formula.MaxScale {
			return nil, nil, invalid("options.formula.scale", "must be 0 to %d decimals", formula.MaxScale)
		}
		out.Scale = &scale
	case in.Scale != nil:
		return nil, nil, invalid("options.formula.scale", "only formulas with a number result have decimals")
	}
	if len(in.Bands) > 0 {
		if prog.Result != formula.TypeNumber {
			return nil, nil, invalid("options.formula.bands", "only formulas with a number result have bands")
		}
		if len(in.Bands) != 2 || in.Bands[0] < 0 || in.Bands[0] >= in.Bands[1] || in.Bands[1] > maxBand {
			return nil, nil, invalid("options.formula.bands", "must be two limits, 0 <= green < yellow <= %g", float64(maxBand))
		}
		out.Bands = slices.Clone(in.Bands)
	}
	next := maps.Clone(defs)
	next[key] = formulaDef{key: key, typ: FieldFormula, formula: out}
	if err := checkFormulaGraph(next, key); err != nil {
		return nil, nil, err
	}
	return out, prog, nil
}

// compileFormulaLink validates a link: a live project of the workspace and an
// active text or number match field (identifiers, as in copy_fields).
func compileFormulaLink(ctx context.Context, q querier, wsID uuid.UUID, defs map[string]formulaDef, in *FormulaLinkInput) (*FormulaLink, error) {
	if in == nil {
		return nil, nil
	}
	pk := strings.ToUpper(strings.TrimSpace(in.Project))
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM projects WHERE workspace_id = $1 AND key = $2 AND archived_at IS NULL`, wsID, pk).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid("options.formula.link.project", "unknown or archived project %q", pk)
	}
	if err != nil {
		return nil, err
	}
	match := strings.TrimSpace(in.Match)
	d, ok := defs[match]
	switch {
	case !ok:
		return nil, invalid("options.formula.link.match", "unknown field %q", match)
	case d.archived:
		return nil, invalid("options.formula.link.match", "field %q is archived", match)
	case d.typ != FieldText && d.typ != FieldNumber:
		return nil, invalid("options.formula.link.match", "must be a text or number field (an identifier such as a contract number)")
	}
	return &FormulaLink{Project: pk, Match: match, ProjectID: id}, nil
}

// checkFormulaGraph rejects a cycle through start and chains longer than
// maxFormulaChain among the active formulas of defs.
func checkFormulaGraph(defs map[string]formulaDef, start string) error {
	refsOf := func(k string) []string {
		d, ok := defs[k]
		if !ok || d.archived || d.typ != FieldFormula || d.formula == nil {
			return nil
		}
		var out []string
		for _, r := range d.formula.Refs {
			if rd, ok := defs[r]; ok && !rd.archived && rd.typ == FieldFormula {
				out = append(out, r)
			}
		}
		return out
	}
	var path []string
	var walk func(k string) error
	walk = func(k string) error {
		if i := slices.Index(path, k); i >= 0 {
			return invalid("options.formula.expression", "circular reference: %s", strings.Join(append(slices.Clone(path[i:]), k), " → "))
		}
		path = append(path, k)
		defer func() { path = path[:len(path)-1] }()
		if len(path) > maxFormulaChain {
			return invalid("options.formula.expression", "formulas may use other formulas at most %d levels deep", maxFormulaChain)
		}
		for _, r := range refsOf(k) {
			if err := walk(r); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(start); err != nil {
		return err
	}
	// Formulas that use start get longer chains too.
	for k := range defs {
		if slices.Contains(refsOf(k), start) {
			path = nil
			if err := walk(k); err != nil {
				return err
			}
		}
	}
	return nil
}

// formulaUsers lists active formulas (other than key itself) that use key.
func formulaUsers(ctx context.Context, q querier, wsID uuid.UUID, key string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT key FROM field_definitions
		WHERE workspace_id = $1 AND field_type = 'formula' AND archived_at IS NULL AND key <> $2
		  AND (options -> 'formula' -> 'refs' ? $2 OR options -> 'formula' -> 'link' ->> 'match' = $2) ORDER BY key`, wsID, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// requestFormulaRecompute (re)starts the background pass of a workspace.
// when narrows it: "" always, "volatile", "calendar" or "children" only if
// an active formula uses today(), workdays() or @card_children. Call it in
// the transaction that made the change, after locking the workspace row
// (see loadFormulaSet).
func requestFormulaRecompute(ctx context.Context, q querier, wsID uuid.UUID, when string) error {
	cond := "true"
	switch when {
	case "volatile":
		cond = "(f.options -> 'formula' ->> 'volatile')::boolean"
	case "calendar":
		cond = "(f.options -> 'formula' ->> 'calendar')::boolean"
	case "children":
		cond = "f.options -> 'formula' -> 'refs' ? '" + CardChildrenRef + "'"
	}
	_, err := q.Exec(ctx, `INSERT INTO formula_recompute (workspace_id)
		SELECT $1 WHERE EXISTS (SELECT 1 FROM field_definitions f
			WHERE f.workspace_id = $1 AND f.field_type = 'formula' AND f.archived_at IS NULL AND `+cond+`)
		ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, requested_at = now(), finished_at = NULL`, wsID)
	return err
}

// ---------------------------------------------------------------------------
// Computing values
// ---------------------------------------------------------------------------

type compiledFormula struct {
	key   string
	prog  *formula.Program
	scale int
	link  *FormulaLink
}

// formulaSet is the workspace's active formulas in dependency order, ready
// to compute values for any number of items.
type formulaSet struct {
	wsID               uuid.UUID
	list               []compiledFormula
	types              map[string]formula.Type // every reference's type
	today              time.Time
	cal                *recur.Calendar
	needCal, calLoaded bool
	children           bool                  // a formula uses @card_children
	linked             map[string]linkValues // link built-ins by project, match and value
}

// loadFormulaSet compiles the active formulas. With lock, it share-locks the
// workspace row: definition, calendar and time zone changes lock it
// exclusively (FOR NO KEY UPDATE), so they wait for in-flight item writes
// and every item write after them sees the new definitions. That is what
// makes a single recompute pass enough after a change.
func loadFormulaSet(ctx context.Context, q querier, wsID uuid.UUID, lock bool) (*formulaSet, error) {
	sql := `SELECT (now() AT TIME ZONE w.timezone)::date, f.key, f.field_type, f.options
		FROM workspaces w
		LEFT JOIN field_definitions f ON f.workspace_id = w.id AND f.archived_at IS NULL
			AND f.field_type IN ('number', 'date', 'boolean', 'formula')
		WHERE w.id = $1`
	if lock {
		sql += ` FOR SHARE OF w`
	}
	rows, err := q.Query(ctx, sql, wsID)
	if err != nil {
		return nil, err
	}
	fs := &formulaSet{wsID: wsID, types: map[string]formula.Type{formula.DueDateRef: formula.TypeDate}}
	defs := map[string]formulaDef{}
	var (
		today    time.Time
		key, typ *string
		opts     *FieldOptions
	)
	if _, err := pgx.ForEachRow(rows, []any{&today, &key, &typ, &opts}, func() error {
		fs.today = today
		if key != nil && typ != nil {
			d := formulaDef{key: *key, typ: *typ}
			if opts != nil {
				d.formula = opts.Formula
			}
			defs[*key] = d
		}
		opts = nil
		return nil
	}); err != nil {
		return nil, err
	}
	if fs.today.IsZero() {
		return nil, ErrNotFound
	}
	compiled := map[string]compiledFormula{}
	for k, d := range defs {
		if d.typ != FieldFormula {
			fs.types[k], _ = plainFormulaType(d.typ)
			continue
		}
		if d.formula == nil {
			continue
		}
		if t, ok := formula.ParseType(d.formula.ResultType); ok {
			fs.types[k] = t
		}
	}
	for k, d := range defs {
		if d.typ != FieldFormula || d.formula == nil {
			continue
		}
		// Validated on save; a stored formula that no longer compiles (a
		// manual SQL edit) is skipped and its values are left untouched.
		prog, err := formula.Compile(d.formula.Expression, formulaResolver(defs, k, d.formula.Link != nil))
		if err != nil || prog.Result.String() != d.formula.ResultType {
			continue
		}
		scale := defaultFormulaScale
		if d.formula.Scale != nil {
			scale = *d.formula.Scale
		}
		compiled[k] = compiledFormula{key: k, prog: prog, scale: scale, link: d.formula.Link}
	}
	// Dependency order: a formula is computed after the formulas it uses.
	// Formulas in a cycle (impossible through the API) are left out.
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(k string) bool
	visit = func(k string) bool {
		switch state[k] {
		case 1:
			return false
		case 2:
			return true
		}
		state[k] = 1
		c := compiled[k]
		for _, r := range c.prog.Refs {
			if _, ok := compiled[r]; ok && !visit(r) {
				return false
			}
		}
		state[k] = 2
		fs.list = append(fs.list, c)
		return true
	}
	keys := make([]string, 0, len(compiled))
	for k := range compiled {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		visit(k)
		fs.needCal = fs.needCal || compiled[k].prog.Calendar
		fs.children = fs.children || slices.Contains(compiled[k].prog.Refs, CardChildrenRef)
	}
	return fs, nil
}

// apply returns fields with every formula value recomputed (fields itself
// is not modified). due is the item's built-in due date; it is the item the
// values are for.
func (fs *formulaSet) apply(ctx context.Context, q querier, it formulaItem, fields map[string]any, due *string) (map[string]any, error) {
	if fs == nil || len(fs.list) == 0 {
		return fields, nil
	}
	children, err := fs.cardChildren(ctx, q, it)
	if err != nil {
		return nil, err
	}
	if fs.needCal && !fs.calLoaded {
		cal, err := loadCalendar(ctx, q, fs.wsID, false)
		if err != nil {
			return nil, err
		}
		fs.cal, fs.calLoaded = cal, true
	}
	out := maps.Clone(fields)
	if out == nil {
		out = map[string]any{}
	}
	computed := make(map[string]formula.Value, len(fs.list))
	var linked linkValues // the link built-ins of the formula being computed
	env := formula.Env{
		Today:    fs.today,
		Workdays: fs.cal.WorkdaysBetween,
		Ref: func(ref string) formula.Value {
			if isLinkRef(ref) {
				return linked.ref(ref)
			}
			if ref == CardChildrenRef {
				return children
			}
			t := fs.types[ref]
			if ref == formula.DueDateRef {
				if due == nil {
					return formula.Null(t)
				}
				return formula.FromJSON(t, *due)
			}
			if v, ok := computed[ref]; ok {
				return v
			}
			return formula.FromJSON(t, fields[ref])
		},
	}
	for _, c := range fs.list {
		linked = noLinkValues
		if c.link != nil {
			v, err := fs.linkValues(ctx, q, c.link, fields)
			if err != nil {
				return nil, err
			}
			linked = v
		}
		stored := c.prog.Eval(env).JSON(c.scale)
		// Later formulas read the stored (rounded) value: what users see is
		// what is used.
		computed[c.key] = formula.FromJSON(c.prog.Result, stored)
		if stored == nil {
			delete(out, c.key)
		} else {
			out[c.key] = stored
		}
	}
	return out, nil
}

// cardChildren is @card_children of it, or empty when no formula uses it.
func (fs *formulaSet) cardChildren(ctx context.Context, q querier, it formulaItem) (formula.Value, error) {
	if !fs.children || it.subtask {
		return formula.Null(formula.TypeNumber), nil
	}
	n := int64(0)
	if it.id != uuid.Nil {
		if err := q.QueryRow(ctx, cardChildrenSQL, it.id).Scan(&n); err != nil {
			return formula.Value{}, err
		}
	}
	return formula.FromJSON(formula.TypeNumber, float64(n)), nil
}

// refreshFormulaParents recomputes the formula values of the given parents
// right away when a formula counts card-only children (ADR-0118): a driver
// added or removed in the lease card shows in the lease's count at once,
// not only after the background pass the items_formula_card_children
// trigger starts. A parent locked by another transaction is skipped: that
// pass catches up within a minute. fs may be nil (loaded here).
func refreshFormulaParents(ctx context.Context, q querier, wsID uuid.UUID, fs *formulaSet, parents ...*uuid.UUID) error {
	seen := map[uuid.UUID]bool{}
	for _, p := range parents {
		if p == nil || seen[*p] {
			continue
		}
		seen[*p] = true
		if fs == nil {
			var err error
			if fs, err = loadFormulaSet(ctx, q, wsID, true); err != nil {
				return err
			}
		}
		if !fs.children {
			return nil
		}
		var fields map[string]any
		var due *string
		var subtask bool
		err := q.QueryRow(ctx, `SELECT fields, due_date::text, parent_id IS NOT NULL FROM items
			WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL FOR NO KEY UPDATE SKIP LOCKED`, *p, wsID).
			Scan(&fields, &due, &subtask)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if fields == nil {
			fields = map[string]any{}
		}
		next, err := fs.apply(ctx, q, formulaItem{id: *p, subtask: subtask}, fields, due)
		if err != nil {
			return err
		}
		if fs.formulaValuesDiffer(fields, next) {
			if err := writeComputedFields(ctx, q, *p, next); err != nil {
				return err
			}
		}
	}
	return nil
}

// linkValues is what the link built-ins read for one match value.
type linkValues struct {
	overdue, total formula.Value // @link_overdue, @link_late_total
}

var noLinkValues = linkValues{overdue: formula.Null(formula.TypeNumber), total: formula.Null(formula.TypeNumber)}

func (lv linkValues) ref(ref string) formula.Value {
	if ref == LinkLateTotalRef {
		return lv.total
	}
	return lv.overdue
}

// linkValuesSQL computes, over the live items of project $1 whose fields
// contain $2, as of the local day $3: how many there are, the most days one
// is late now (@link_overdue), and the days late of all their periods
// (@link_late_total). A period ended late is in item_late_periods; the
// current one counts its late days now, or its recorded days if it was
// already recorded (paid late and not yet given its next due date, or
// reopened: the larger of both).
//
// ADR-0120: days within the source project's grace (project_rules.grace_days,
// default DefaultGraceDays) do not count; a period late past the grace counts
// all its days from the due date. An open item whose paid field (the
// project's monthly cycle, ADR-0055) is true is not late now.
var linkValuesSQL = `WITH cfg AS (SELECT
		COALESCE((SELECT r.grace_days FROM project_rules r WHERE r.project_id = $1), ` + defaultGraceSQL + `) AS grace,
		(SELECT c.paid_field FROM period_cycles c WHERE c.project_id = $1) AS paid)
	SELECT count(*), max(x.cur), sum(GREATEST(x.cur, x.same) + x.past)
	FROM cfg, LATERAL (SELECT
			CASE WHEN s.category IN ('todo', 'in_progress') AND i.due_date < $3 AND $3 - i.due_date > cfg.grace
				AND (cfg.paid IS NULL OR i.fields -> cfg.paid IS DISTINCT FROM 'true'::jsonb)
				THEN $3 - i.due_date ELSE 0 END AS cur,
			COALESCE((SELECT l.days_late FROM item_late_periods l
				WHERE l.item_id = i.id AND l.due_date = i.due_date AND l.days_late > cfg.grace), 0) AS same,
			COALESCE((SELECT sum(l.days_late) FROM item_late_periods l
				WHERE l.item_id = i.id AND l.due_date IS DISTINCT FROM i.due_date AND l.days_late > cfg.grace), 0) AS past
		FROM items i JOIN statuses s ON s.id = i.status_id
		WHERE i.workspace_id = $4 AND i.project_id = $1 AND i.deleted_at IS NULL AND i.fields @> $2::jsonb) x`

// linkValues computes the link built-ins for an item with fields. One
// indexed query per distinct value (items_fields_idx, item_late_periods'
// primary key), memoized for the set.
func (fs *formulaSet) linkValues(ctx context.Context, q querier, l *FormulaLink, fields map[string]any) (linkValues, error) {
	v, ok := fields[l.Match]
	if s, isStr := v.(string); !ok || v == nil || (isStr && strings.TrimSpace(s) == "") {
		return noLinkValues, nil
	}
	probe, err := json.Marshal(map[string]any{l.Match: v})
	if err != nil {
		return linkValues{}, err
	}
	memo := l.ProjectID.String() + "\x00" + string(probe)
	if got, ok := fs.linked[memo]; ok {
		return got, nil
	}
	var n int
	var days, total *int64
	if err := q.QueryRow(ctx, linkValuesSQL, l.ProjectID, string(probe), fs.today, fs.wsID).Scan(&n, &days, &total); err != nil {
		return linkValues{}, err
	}
	out := noLinkValues
	if n > 0 && days != nil {
		out.overdue = formula.FromJSON(formula.TypeNumber, float64(*days))
		t := int64(0)
		if total != nil {
			t = *total
		}
		out.total = formula.FromJSON(formula.TypeNumber, float64(t))
	}
	if fs.linked == nil {
		fs.linked = map[string]linkValues{}
	}
	fs.linked[memo] = out
	return out, nil
}

// formulaValuesDiffer reports whether a and b store different formula values.
func (fs *formulaSet) formulaValuesDiffer(a, b map[string]any) bool {
	if fs == nil {
		return false
	}
	for _, c := range fs.list {
		if !sameStoredValue(c.prog.Result, a[c.key], b[c.key]) {
			return true
		}
	}
	return false
}

// sameStoredValue compares stored values; numbers by exact value, since a
// value read back from the database is a float64 and a fresh one a
// json.Number.
func sameStoredValue(t formula.Type, a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	if errA == nil && errB == nil && string(ja) == string(jb) {
		return true
	}
	if t == formula.TypeNumber {
		ra, rb := formula.FromJSON(t, a).Rat(), formula.FromJSON(t, b).Rat()
		return ra != nil && rb != nil && ra.Cmp(rb) == 0
	}
	return false
}

// writeComputedFields stores recomputed values without touching the
// version, updated_at or the event log (ADR-0030: computed values are not
// audited; their inputs and the formula are).
func writeComputedFields(ctx context.Context, q querier, id uuid.UUID, fields map[string]any) error {
	if _, err := q.Exec(ctx, `SELECT set_config('nebula.computed_only', 'on', true)`); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `UPDATE items SET fields = $1 WHERE id = $2`, fields, id); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `SELECT set_config('nebula.computed_only', 'off', true)`)
	return err
}

// ---------------------------------------------------------------------------
// Background recompute
// ---------------------------------------------------------------------------

// ScheduleVolatileFormulas starts the daily pass of every workspace with a
// formula that uses today() whose local date has moved on. Idempotent:
// call it every tick on every replica.
func (s *Store) ScheduleVolatileFormulas(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `INSERT INTO formula_recompute (workspace_id, volatile_day)
		SELECT w.id, (now() AT TIME ZONE w.timezone)::date FROM workspaces w
		WHERE w.archived_at IS NULL AND EXISTS (SELECT 1 FROM field_definitions f WHERE f.workspace_id = w.id AND f.field_type = 'formula'
			AND f.archived_at IS NULL AND (f.options -> 'formula' ->> 'volatile')::boolean)
		ON CONFLICT (workspace_id) DO UPDATE SET pending = true, after_id = NULL, requested_at = now(),
			finished_at = NULL, volatile_day = EXCLUDED.volatile_day
		WHERE formula_recompute.volatile_day IS DISTINCT FROM EXCLUDED.volatile_day`)
	return tag.RowsAffected(), err
}

// RecomputeFormulas runs one batch of the oldest pending pass and returns
// how many items it examined (0: nothing to do). Replicas skip each
// other's workspaces, and rows locked by a concurrent write are retried by
// the next batch instead of waited for, so the pass never deadlocks with
// bulk edits.
func (s *Store) RecomputeFormulas(ctx context.Context) (int, error) {
	examined := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var wsID uuid.UUID
		var after *uuid.UUID
		// Archived workspaces wait (ADR-0039); a restore resumes the pass.
		err := tx.QueryRow(ctx, `SELECT f.workspace_id, f.after_id FROM formula_recompute f
			JOIN workspaces w ON w.id = f.workspace_id AND w.archived_at IS NULL
			WHERE f.pending ORDER BY f.requested_at LIMIT 1 FOR UPDATE OF f SKIP LOCKED`).Scan(&wsID, &after)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		finish := func() error {
			_, err := tx.Exec(ctx, `UPDATE formula_recompute SET pending = false, after_id = NULL, finished_at = now()
				WHERE workspace_id = $1`, wsID)
			return err
		}
		fs, err := loadFormulaSet(ctx, tx, wsID, false)
		if err != nil {
			return err
		}
		if len(fs.list) == 0 {
			return finish()
		}
		rows, err := tx.Query(ctx, `SELECT id FROM items WHERE workspace_id = $1 AND ($2::uuid IS NULL OR id > $2)
			ORDER BY id LIMIT $3`, wsID, after, formulaBatch)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return finish()
		}
		rows, err = tx.Query(ctx, `SELECT id, fields, due_date::text, parent_id IS NOT NULL FROM items WHERE id = ANY($1) FOR UPDATE SKIP LOCKED`, ids)
		if err != nil {
			return err
		}
		type itemRow struct {
			id      uuid.UUID
			fields  map[string]any
			due     *string
			subtask bool
		}
		locked, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (itemRow, error) {
			var it itemRow
			return it, r.Scan(&it.id, &it.fields, &it.due, &it.subtask)
		})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('nebula.computed_only', 'on', true)`); err != nil {
			return err
		}
		got := make(map[uuid.UUID]bool, len(locked))
		batch := &pgx.Batch{}
		for _, it := range locked {
			got[it.id] = true
			if it.fields == nil {
				it.fields = map[string]any{}
			}
			next, err := fs.apply(ctx, tx, formulaItem{id: it.id, subtask: it.subtask}, it.fields, it.due)
			if err != nil {
				return err
			}
			if fs.formulaValuesDiffer(it.fields, next) {
				batch.Queue(`UPDATE items SET fields = $1 WHERE id = $2`, next, it.id)
			}
		}
		if batch.Len() > 0 {
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return err
			}
		}
		examined = len(locked)
		// Resume before the first row that was locked by someone else.
		pos := after
		skipped := false
		for i := range ids {
			if !got[ids[i]] {
				skipped = true
				break
			}
			pos = &ids[i]
		}
		if !skipped && len(ids) < formulaBatch {
			return finish()
		}
		examined = max(examined, 1) // locked rows still mean "more to do"
		_, err = tx.Exec(ctx, `UPDATE formula_recompute SET after_id = $2 WHERE workspace_id = $1`, wsID, pos)
		return err
	})
	return examined, err
}

// ---------------------------------------------------------------------------
// Preview
// ---------------------------------------------------------------------------

// FormulaPreviewParams describe a formula to try before saving it.
type FormulaPreviewParams struct {
	WorkspaceID uuid.UUID
	Viewer      Viewer
	Key         string // the field being edited, if it exists (for self and cycle checks)
	Formula     FormulaInput
	Item        string                     // optional sample item key, e.g. "FIN-12"
	Values      map[string]json.RawMessage // optional sample values; override the item's
}

// FormulaPreview is the result of a preview. On a compile error only Error
// is set.
type FormulaPreview struct {
	Valid      bool          `json:"valid"`
	Error      *FormulaError `json:"error,omitempty"`
	ResultType string        `json:"result_type,omitempty"`
	Refs       []string      `json:"refs,omitempty"`
	Volatile   bool          `json:"volatile"`
	Calendar   bool          `json:"calendar"`
	Value      any           `json:"value"` // stored form of the result
	Item       string        `json:"item,omitempty"`
}

// PreviewFormula compiles a formula and computes it for a sample item and/or
// sample values. It writes nothing.
func (s *Store) PreviewFormula(ctx context.Context, p FormulaPreviewParams) (FormulaPreview, error) {
	defs, err := loadFormulaDefs(ctx, s.pool, p.WorkspaceID)
	if err != nil {
		return FormulaPreview{}, err
	}
	key := p.Key
	if key == "" {
		key = "\x00new" // matches no reference
	} else if d, ok := defs[key]; !ok || d.typ != FieldFormula {
		return FormulaPreview{}, invalid("key", "unknown formula field")
	}
	if _, err := formula.Compile(strings.TrimSpace(p.Formula.Expression), formulaResolver(defs, key, p.Formula.Link != nil)); err != nil {
		var fe *formula.Error
		if errors.As(err, &fe) {
			return FormulaPreview{Error: &FormulaError{Position: fe.Pos, Message: fe.Msg}}, nil
		}
		return FormulaPreview{}, err
	}
	opts, prog, err := compileFormulaDef(ctx, s.pool, p.WorkspaceID, defs, key, p.Formula)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) { // scale, bands, link, cycles, chain depth
			return FormulaPreview{Error: &FormulaError{Message: ve.Message}}, nil
		}
		return FormulaPreview{}, err
	}
	out := FormulaPreview{Valid: true, ResultType: opts.ResultType, Refs: opts.Refs, Volatile: opts.Volatile, Calendar: opts.Calendar}

	fields := map[string]any{}
	var due *string
	var sample formulaItem
	if p.Item != "" {
		pk, number, ok := parseItemKey(p.Item)
		if !ok {
			return FormulaPreview{}, invalid("item", "must be an item key like FIN-12")
		}
		var projectID uuid.UUID
		err := s.pool.QueryRow(ctx, `SELECT i.project_id, i.fields, i.due_date::text, i.id, i.parent_id IS NOT NULL
			FROM items i JOIN projects pr ON pr.id = i.project_id
			WHERE i.workspace_id = $1 AND pr.key = $2 AND i.number = $3 AND i.deleted_at IS NULL`, p.WorkspaceID, pk, number).
			Scan(&projectID, &fields, &due, &sample.id, &sample.subtask)
		if err == nil {
			var visible bool
			if visible, err = canSeeProject(ctx, s.pool, p.WorkspaceID, projectID, p.Viewer.UserID); err == nil && !visible {
				err = pgx.ErrNoRows // a private project's items do not exist for this viewer (ADR-0013)
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return FormulaPreview{}, invalid("item", "item not found")
		}
		if err != nil {
			return FormulaPreview{}, err
		}
		if fields == nil {
			fields = map[string]any{}
		}
		out.Item = itemKey(pk, number)
	}
	if len(p.Values) > maxFieldsPerWrite {
		return FormulaPreview{}, invalid("values", "at most %d values", maxFieldsPerWrite)
	}
	for k, raw := range p.Values {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return FormulaPreview{}, invalid("values."+k, "invalid JSON value")
		}
		if k == formula.DueDateRef {
			if v == nil {
				due = nil
				continue
			}
			sv, ok := v.(string)
			if !ok {
				return FormulaPreview{}, invalid("values."+k, "must be a date (YYYY-MM-DD)")
			}
			due = &sv
			continue
		}
		if v == nil {
			delete(fields, k)
			continue
		}
		fields[k] = v
	}

	fs, err := loadFormulaSet(ctx, s.pool, p.WorkspaceID, false)
	if err != nil {
		return FormulaPreview{}, err
	}
	// Existing formulas the preview uses are computed first, from the same
	// sample, so a draft that uses "net" sees net's value for this sample.
	computed, err := fs.apply(ctx, s.pool, sample, fields, due)
	if err != nil {
		return FormulaPreview{}, err
	}
	if prog.Calendar && !fs.calLoaded {
		if fs.cal, err = loadCalendar(ctx, s.pool, p.WorkspaceID, false); err != nil {
			return FormulaPreview{}, err
		}
	}
	scale := defaultFormulaScale
	if opts.Scale != nil {
		scale = *opts.Scale
	}
	types := fs.types
	// The draft may be the first formula to count children.
	fs.children = true
	children, err := fs.cardChildren(ctx, s.pool, sample)
	if err != nil {
		return FormulaPreview{}, err
	}
	linked := noLinkValues
	if opts.Link != nil {
		if linked, err = fs.linkValues(ctx, s.pool, opts.Link, fields); err != nil {
			return FormulaPreview{}, err
		}
	}
	v := prog.Eval(formula.Env{
		Today:    fs.today,
		Workdays: fs.cal.WorkdaysBetween,
		Ref: func(ref string) formula.Value {
			if isLinkRef(ref) {
				return linked.ref(ref)
			}
			if ref == CardChildrenRef {
				return children
			}
			t, ok := types[ref]
			if !ok {
				t, _ = formulaResolver(defs, key, opts.Link != nil)(ref)
			}
			if ref == formula.DueDateRef {
				if due == nil {
					return formula.Null(t)
				}
				return formula.FromJSON(t, *due)
			}
			return formula.FromJSON(t, computed[ref])
		},
	})
	out.Value = v.JSON(scale)
	return out, nil
}

// formulaAudit is what field events record about a formula.
func formulaAudit(o *FormulaOptions) any {
	if o == nil {
		return nil
	}
	m := map[string]any{"expression": o.Expression, "result_type": o.ResultType}
	if o.Scale != nil {
		m["scale"] = *o.Scale
	}
	if o.Link != nil {
		m["link"] = map[string]any{"project": o.Link.Project, "match": o.Link.Match}
	}
	if len(o.Bands) > 0 {
		m["bands"] = o.Bands
	}
	return m
}
