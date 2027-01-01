package store

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	maxCompleteFields = 5
	maxLateFields     = 10
	maxCardFields     = 4 // ADR-0153
	maxSummaryItems   = 6
	maxReminders      = 5
	maxReminderDays   = 60
	maxRenewClear     = 20
	maxFlagFields     = 5
)

// Flag reminder recipients of the in-app notification (ADR-0133).
const (
	FlagNotifyAssignee = "assignee" // the item's assignee only
	FlagNotifyViewers  = "viewers"  // the viewers of RemindProject, like date reminders
)

// FlagReminder (ADR-0133) announces every day each open item whose item
// type carries one of Fields (boolean) and has it not ticked, until all are
// ticked, e.g. a contract's "SMS Radar" and "Portal registration". It goes
// to webhooks subscribed to item.date_reminder, to RemindEmail and in the
// app to Notify.
type FlagReminder struct {
	Fields []string `json:"fields"`
	Notify string   `json:"notify"`
}

// ReminderRule announces items `Days` before the date in their date field
// Field (ADR-0069), e.g. a KASKO end date seven days ahead. Field
// ReminderDueDate is the item's own due date (ADR-0124).
type ReminderRule struct {
	Field string `json:"field"`
	Days  int    `json:"days"`
	// Workdays (ADR-0124): Days counts working days of the workspace
	// calendar (weekend and holidays skipped), not calendar days.
	Workdays bool `json:"workdays,omitempty"`
	// StatusField (ADR-0071): an optional select field tracking the renewal.
	// When set, every reminder sets it to the Pending choice, and the
	// reminder repeats every day, past the date too, until people set it to
	// the Done choice (or close the item).
	StatusField string `json:"status_field,omitempty"`
	Pending     string `json:"pending,omitempty"`
	Done        string `json:"done,omitempty"`
	// RenewFrom (ADR-0073): the period's start date field. When set, Done
	// renews the item: a copy for the next period, both dates moved on by
	// the period's length, the status and RenewClear emptied, linked to
	// the original and to what it is linked to in other projects.
	RenewFrom  string   `json:"renew_from,omitempty"`
	RenewClear []string `json:"renew_clear,omitempty"`
}

// PeriodsConfig shows, per row, the linked items of Project that hold one
// period each (renewal chains, ADR-0073), year by year (ADR-0075): grouped
// by the select field GroupField, with Columns per group.
//
// Map (ADR-0077) instead overlays the row table itself: each entry shows,
// in the row's own column Field, the value of From on the row's period of
// group Group for the chosen year, so the table keeps its layout and only
// those cells change from year to year.
type PeriodsConfig struct {
	Project    uuid.UUID   `json:"project"`
	GroupField string      `json:"group_field"`
	Columns    []string    `json:"columns"`
	Map        []PeriodMap `json:"map,omitempty"`
	// Sync (ADR-0080): the row is the source. The map's row fields are
	// copied to the row's current period item of each group (created when
	// missing) and the table shows the row's own values, not an overlay.
	Sync bool `json:"sync,omitempty"`
	// End (with Sync): the period item's end date field. A row end date
	// later than the current period's starts the next period.
	End string `json:"end,omitempty"`
	// Advance (ADR-0143, with Sync and End): Days before the current
	// period's end the row's next period starts by itself.
	Advance *PeriodAdvance `json:"advance,omitempty"`
}

// PeriodAdvance starts a row's next period ahead of the current one's end
// (ADR-0143), e.g. next year's KASKO a week before this year's ends. The
// row's fields of the group become the new period's: the dates moved on,
// Keep carried over, Status set to Pending, the rest empty. The current
// period stays open until its end date has passed. Rows that are done or
// canceled (a closed lease) start no period.
type PeriodAdvance struct {
	Days    int      `json:"days"`
	Start   string   `json:"start,omitempty"` // the period's start date field
	Keep    []string `json:"keep,omitempty"`  // period fields carried over
	Status  string   `json:"status,omitempty"`
	Pending string   `json:"pending,omitempty"` // a choice of Status
}

// maxAdvanceDays caps PeriodAdvance.Days.
const maxAdvanceDays = 90

// PeriodMap is one overlaid column (ADR-0077).
type PeriodMap struct {
	Field string `json:"field"` // the row's column (a field of the row project)
	Group string `json:"group"` // a choice of GroupField
	From  string `json:"from"`  // the period item's field shown and edited there
}

const (
	maxPeriodColumns = 12
	maxPeriodMap     = 30
)

// SummaryItem is one total of the summary bar above a project's table
// (ADR-0064): the sum of Field over the listed items, minus the sum of
// Minus when set, shown as "Label: value Unit".
type SummaryItem struct {
	Label string `json:"label"`
	Field string `json:"field"`
	Minus string `json:"minus,omitempty"`
	Unit  string `json:"unit,omitempty"`
}

// ProjectRules are a project's item rules (ADR-0061).
//
// CompleteFields: boolean fields that must all be true before people move an
// item to a done status, and that keep a closed item closed while all are
// true. LateFields: fields whose table cells take the overdue band colour.
type ProjectRules struct {
	CompleteFields []string      `json:"complete_fields"`
	LateFields     []string      `json:"late_fields"`
	Summary        []SummaryItem `json:"summary"`
	// Queues: the quick-filter counters the list shows, in order; empty =
	// the default set (ADR-0065).
	Queues []string `json:"queues"`
	// Report: the monthly report panel above the table (ADR-0066); nil = none.
	Report *ReportConfig `json:"report"`
	// Reminders (ADR-0069): date fields announced ahead of time to the
	// viewers of RemindProject (nil = this project) in the app, by email and
	// to webhooks subscribed to item.date_reminder.
	Reminders     []ReminderRule `json:"reminders"`
	RemindProject *uuid.UUID     `json:"remind_project"`
	// Periods (ADR-0075): year tabs above the table; nil = none.
	Periods *PeriodsConfig `json:"periods"`
	// RemindEmail receives one message with all of a run's reminders
	// (ADR-0070); nil = no email, only the app and webhooks.
	RemindEmail *string `json:"remind_email"`
	// MailOnly (ADR-0129): the project's mail goes only to RemindEmail,
	// right away, never to the workspace's notification address or its
	// daily mail; without RemindEmail it is not mailed at all.
	MailOnly bool `json:"mail_only"`
	// QueueScope "month": the counters count this month's list (due by the
	// end of the month, ADR-0060) instead of every item (ADR-0069).
	QueueScope string `json:"queue_scope"`
	// GraceDays (ADR-0120): days after the due date that do not count as
	// late for risk and item.late; nil = DefaultGraceDays.
	GraceDays *int `json:"grace_days"`
	// FlagReminder (ADR-0133): daily reminder of unticked boolean fields;
	// nil = none.
	FlagReminder *FlagReminder `json:"flag_reminder"`
	// CardFields (ADR-0153): the fields a phone's list card shows, in
	// order; empty = the view's first columns.
	CardFields []string `json:"card_fields"`
	// Followed (ADR-0160): the fields whose values come from another
	// project's rule. Read-only: ignored when the rules are saved.
	Followed []FollowedField `json:"followed,omitempty"`
}

// ReportConfig names the fields of the report panel: the plan (e.g. monthly
// payment), what is still to collect (balance) and an optional select
// field to split the plan by (payment method).
type ReportConfig struct {
	PlanField      string `json:"plan_field"`
	RemainingField string `json:"remaining_field"`
	BreakdownField string `json:"breakdown_field,omitempty"`
}

// queueKeys are the counters a project can show (web/src/lib/queues.ts).
var queueKeys = map[string]bool{"all": true, "mine": true, "overdue": true, "approval": true, "blocked": true, "week": true,
	"sla_breached": true, "sla_at_risk": true, "todo": true, "done": true, "month": true}

// GetProjectRules returns the project's rules (empty lists when none).
func (s *Store) GetProjectRules(ctx context.Context, wsID, projectID uuid.UUID) (ProjectRules, error) {
	out := ProjectRules{CompleteFields: []string{}, LateFields: []string{}, Summary: []SummaryItem{}, Queues: []string{}, Reminders: []ReminderRule{}, CardFields: []string{}}
	err := s.pool.QueryRow(ctx, `SELECT complete_fields, late_fields, summary, queues, report, reminders, remind_project, queue_scope, remind_email, periods, grace_days, mail_only, flag_reminder, card_fields
		FROM project_rules WHERE workspace_id = $1 AND project_id = $2`,
		wsID, projectID).Scan(&out.CompleteFields, &out.LateFields, &out.Summary, &out.Queues, &out.Report, &out.Reminders, &out.RemindProject, &out.QueueScope, &out.RemindEmail, &out.Periods, &out.GraceDays, &out.MailOnly, &out.FlagReminder, &out.CardFields)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	out.Followed, err = followedFields(ctx, s.pool, wsID, projectID)
	return out, err
}

// SaveProjectRules replaces the rules. Complete fields must be active boolean
// fields; late fields any active fields; both unique.
func (s *Store) SaveProjectRules(ctx context.Context, wsID, projectID, actorID uuid.UUID, in ProjectRules) (ProjectRules, error) {
	if in.CompleteFields == nil {
		in.CompleteFields = []string{}
	}
	if in.LateFields == nil {
		in.LateFields = []string{}
	}
	if in.CardFields == nil {
		in.CardFields = []string{}
	}
	if in.Summary == nil {
		in.Summary = []SummaryItem{}
	}
	if err := s.checkSummary(ctx, wsID, in.Summary); err != nil {
		return ProjectRules{}, err
	}
	if in.Queues == nil {
		in.Queues = []string{}
	}
	if len(in.Queues) > len(queueKeys) {
		return ProjectRules{}, invalid("queues", "too many counters")
	}
	if in.Report != nil {
		keys := []string{in.Report.PlanField, in.Report.RemainingField}
		types, err := fieldTypesByKey(ctx, s.pool, wsID, append(keys, in.Report.BreakdownField))
		if err != nil {
			return ProjectRules{}, err
		}
		for _, k := range keys {
			switch types[k] {
			case FieldNumber, FieldMoney, "formula:number":
			default:
				return ProjectRules{}, invalid("report", "%q must be a number, money or number formula field", k)
			}
		}
		if b := in.Report.BreakdownField; b != "" && types[b] != FieldSelect {
			return ProjectRules{}, invalid("report.breakdown_field", "must be a select field")
		}
	}
	if in.QueueScope != "" && in.QueueScope != "month" {
		return ProjectRules{}, invalid("queue_scope", `must be "" or "month"`)
	}
	if in.GraceDays != nil && (*in.GraceDays < 0 || *in.GraceDays > MaxGraceDays) {
		return ProjectRules{}, invalid("grace_days", "must be 0 to %d days", MaxGraceDays)
	}
	if in.Reminders == nil {
		in.Reminders = []ReminderRule{}
	}
	if err := s.checkReminders(ctx, wsID, in.Reminders, in.RemindProject); err != nil {
		return ProjectRules{}, err
	}
	if err := s.checkFlagReminder(ctx, wsID, in.FlagReminder, in.RemindProject); err != nil {
		return ProjectRules{}, err
	}
	if in.RemindEmail != nil {
		addr, err := mail.ParseAddress(strings.TrimSpace(*in.RemindEmail))
		if err != nil || len(addr.Address) > 254 || addr.Address == "" {
			return ProjectRules{}, invalid("remind_email", "must be an email address")
		}
		in.RemindEmail = &addr.Address
	}
	if in.Periods != nil {
		if err := s.checkPeriods(ctx, wsID, projectID, in.Periods); err != nil {
			return ProjectRules{}, err
		}
	}
	seenQ := map[string]bool{}
	for i, q := range in.Queues {
		if !queueKeys[q] || seenQ[q] {
			return ProjectRules{}, invalid("queues", "queues[%d] is unknown or listed twice", i)
		}
		seenQ[q] = true
	}
	if err := s.checkRuleFields(ctx, wsID, "complete_fields", in.CompleteFields, maxCompleteFields, FieldBoolean); err != nil {
		return ProjectRules{}, err
	}
	if err := s.checkRuleFields(ctx, wsID, "late_fields", in.LateFields, maxLateFields, ""); err != nil {
		return ProjectRules{}, err
	}
	if err := s.checkRuleFields(ctx, wsID, "card_fields", in.CardFields, maxCardFields, ""); err != nil {
		return ProjectRules{}, err
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		// A grace change moves linked risk values (ADR-0120): lock the
		// workspace like a formula change does, then restart the pass.
		var curGrace *int
		if err := tx.QueryRow(ctx, `SELECT r.grace_days FROM workspaces w
			LEFT JOIN project_rules r ON r.project_id = $2 WHERE w.id = $1 FOR NO KEY UPDATE OF w`, wsID, projectID).Scan(&curGrace); err != nil {
			return err
		}
		if graceOf(curGrace) != graceOf(in.GraceDays) {
			if err := requestFormulaRecompute(ctx, tx, wsID, ""); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO project_rules (project_id, workspace_id, complete_fields, late_fields, summary, queues, report,
				reminders, remind_project, queue_scope, remind_email, periods, updated_by, grace_days, mail_only, flag_reminder, card_fields)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $9, $10, $11, $12, $13, $8, $14, $15, $16, $17)
			ON CONFLICT (project_id) DO UPDATE SET complete_fields = EXCLUDED.complete_fields,
				late_fields = EXCLUDED.late_fields, summary = EXCLUDED.summary, queues = EXCLUDED.queues,
				report = EXCLUDED.report, reminders = EXCLUDED.reminders, remind_project = EXCLUDED.remind_project,
				queue_scope = EXCLUDED.queue_scope, remind_email = EXCLUDED.remind_email, periods = EXCLUDED.periods,
				updated_by = EXCLUDED.updated_by, grace_days = EXCLUDED.grace_days, mail_only = EXCLUDED.mail_only,
				flag_reminder = EXCLUDED.flag_reminder, card_fields = EXCLUDED.card_fields`,
			projectID, wsID, in.CompleteFields, in.LateFields, in.Summary, in.Queues, in.Report, nullUUID(actorID),
			in.Reminders, in.RemindProject, in.QueueScope, in.RemindEmail, in.Periods, in.GraceDays, in.MailOnly, in.FlagReminder, in.CardFields); err != nil {
			return err
		}
		return appendEvent(ctx, tx, wsID, actorID, "project", projectID, "project_rules.updated",
			map[string]any{"complete_fields": in.CompleteFields, "late_fields": in.LateFields, "summary": in.Summary, "queues": in.Queues, "report": in.Report,
				"reminders": in.Reminders, "remind_project": in.RemindProject, "queue_scope": in.QueueScope, "remind_email": in.RemindEmail, "periods": in.Periods,
				"grace_days": in.GraceDays, "mail_only": in.MailOnly, "flag_reminder": in.FlagReminder, "card_fields": in.CardFields})
	})
	if err != nil {
		return ProjectRules{}, err
	}
	return in, nil
}

// checkReminders: up to maxReminders distinct active date fields, 1 to
// maxReminderDays days ahead, and a live project of the workspace to notify.
func (s *Store) checkReminders(ctx context.Context, wsID uuid.UUID, rules []ReminderRule, project *uuid.UUID) error {
	if len(rules) > maxReminders {
		return invalid("reminders", "at most %d reminders", maxReminders)
	}
	keys := make([]string, 0, len(rules))
	var statusKeys []string
	dueRules := 0
	for i, r := range rules {
		if r.Days < 1 || r.Days > maxReminderDays {
			return invalid("reminders", "reminders[%d].days must be 1 to %d", i, maxReminderDays)
		}
		if r.Field == ReminderDueDate {
			// The due date (ADR-0124): once per project, and without a
			// renewal status: the monthly cycle moves the date itself.
			if dueRules++; dueRules > 1 {
				return invalid("reminders", "%q is listed twice", r.Field)
			}
			if r.StatusField != "" || r.Pending != "" || r.Done != "" || r.RenewFrom != "" || len(r.RenewClear) > 0 {
				return invalid("reminders", "reminders[%d]: a due date reminder has no status field or renewal", i)
			}
			continue
		}
		keys = append(keys, r.Field)
		if r.StatusField == "" {
			if r.Pending != "" || r.Done != "" || r.RenewFrom != "" || len(r.RenewClear) > 0 {
				return invalid("reminders", "reminders[%d]: pending, done and renewal need a status_field", i)
			}
			continue
		}
		if err := s.checkRenewal(ctx, wsID, i, r); err != nil {
			return err
		}
		statusKeys = append(statusKeys, r.StatusField)
		if err := s.checkReminderStatus(ctx, wsID, i, r); err != nil {
			return err
		}
	}
	if err := s.checkRuleFields(ctx, wsID, "reminders", keys, maxReminders, FieldDate); err != nil {
		return err
	}
	if err := s.checkRuleFields(ctx, wsID, "reminders", statusKeys, maxReminders, FieldSelect); err != nil {
		return err
	}
	if project != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2 AND archived_at IS NULL)`,
			*project, wsID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return invalid("remind_project", "must be an active project of this workspace")
		}
	}
	return nil
}

// checkFlagReminder: 1 to maxFlagFields distinct active boolean fields and
// a known recipient; "viewers" needs the same live project as date
// reminders (checked there when RemindProject is set).
func (s *Store) checkFlagReminder(ctx context.Context, wsID uuid.UUID, f *FlagReminder, project *uuid.UUID) error {
	if f == nil {
		return nil
	}
	if len(f.Fields) == 0 {
		return invalid("flag_reminder.fields", "must list 1 to %d boolean fields", maxFlagFields)
	}
	if f.Notify != FlagNotifyAssignee && f.Notify != FlagNotifyViewers {
		return invalid("flag_reminder.notify", `must be "assignee" or "viewers"`)
	}
	if err := s.checkRuleFields(ctx, wsID, "flag_reminder.fields", f.Fields, maxFlagFields, FieldBoolean); err != nil {
		return err
	}
	if project != nil {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2 AND archived_at IS NULL)`,
			*project, wsID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return invalid("remind_project", "must be an active project of this workspace")
		}
	}
	return nil
}

// checkPeriods: another live project of the workspace, an active select
// field to group by and up to maxPeriodColumns distinct active fields.
func (s *Store) checkPeriods(ctx context.Context, wsID, projectID uuid.UUID, p *PeriodsConfig) error {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id = $1 AND workspace_id = $2 AND archived_at IS NULL)`,
		p.Project, wsID).Scan(&ok); err != nil {
		return err
	}
	if !ok || p.Project == projectID {
		return invalid("periods.project", "must be another active project of this workspace")
	}
	if err := s.checkRuleFields(ctx, wsID, "periods.group_field", []string{p.GroupField}, 1, FieldSelect); err != nil {
		return err
	}
	if len(p.Columns) == 0 && len(p.Map) == 0 {
		return invalid("periods.columns", "must list 1 to %d fields, or give a map", maxPeriodColumns)
	}
	if err := s.checkRuleFields(ctx, wsID, "periods.columns", p.Columns, maxPeriodColumns, ""); err != nil {
		return err
	}
	if len(p.Map) > maxPeriodMap {
		return invalid("periods.map", "at most %d entries", maxPeriodMap)
	}
	var opts FieldOptions
	if err := s.pool.QueryRow(ctx, `SELECT options FROM field_definitions WHERE workspace_id = $1 AND key = $2`,
		wsID, p.GroupField).Scan(&opts); err != nil {
		return err
	}
	groups := map[string]bool{}
	for _, c := range opts.Choices {
		groups[c.ID] = !c.Archived
	}
	targets := make([]string, len(p.Map))
	froms := map[string]bool{}
	for i, m := range p.Map {
		if !groups[m.Group] {
			return invalid("periods.map", "map[%d].group must be an active choice of %q", i, p.GroupField)
		}
		targets[i] = m.Field
		froms[m.From] = true
	}
	if err := s.checkRuleFields(ctx, wsID, "periods.map", targets, maxPeriodMap, ""); err != nil {
		return err
	}
	for k := range froms {
		if err := s.checkRuleFields(ctx, wsID, "periods.map", []string{k}, 1, ""); err != nil {
			return err
		}
	}
	if p.Sync && len(p.Map) == 0 {
		return invalid("periods.sync", "needs a map")
	}
	if p.End != "" {
		if !p.Sync || !froms[p.End] {
			return invalid("periods.end", "must be a mapped period field of a synced config")
		}
		if err := s.checkRuleFields(ctx, wsID, "periods.end", []string{p.End}, 1, FieldDate); err != nil {
			return err
		}
	}
	return s.checkAdvance(ctx, wsID, p)
}

// checkAdvance (ADR-0143): a synced config with an end date; distinct
// fields; Pending an active choice of the select field Status.
func (s *Store) checkAdvance(ctx context.Context, wsID uuid.UUID, p *PeriodsConfig) error {
	a := p.Advance
	if a == nil {
		return nil
	}
	if !p.Sync || p.End == "" {
		return invalid("periods.advance", "needs sync and end")
	}
	if a.Days < 1 || a.Days > maxAdvanceDays {
		return invalid("periods.advance.days", "must be 1 to %d", maxAdvanceDays)
	}
	if a.Start != "" {
		if a.Start == p.End {
			return invalid("periods.advance.start", "must differ from end")
		}
		if err := s.checkRuleFields(ctx, wsID, "periods.advance.start", []string{a.Start}, 1, FieldDate); err != nil {
			return err
		}
	}
	for _, k := range a.Keep {
		if k == p.End || k == a.Start || k == a.Status || k == p.GroupField {
			return invalid("periods.advance.keep", "cannot keep the dates, the status or the group")
		}
	}
	if err := s.checkRuleFields(ctx, wsID, "periods.advance.keep", a.Keep, maxPeriodMap, ""); err != nil {
		return err
	}
	if a.Status == "" {
		if a.Pending != "" {
			return invalid("periods.advance.pending", "needs a status field")
		}
		return nil
	}
	if err := s.checkRuleFields(ctx, wsID, "periods.advance.status", []string{a.Status}, 1, FieldSelect); err != nil {
		return err
	}
	var opts FieldOptions
	if err := s.pool.QueryRow(ctx, `SELECT options FROM field_definitions WHERE workspace_id = $1 AND key = $2`,
		wsID, a.Status).Scan(&opts); err != nil {
		return err
	}
	for _, c := range opts.Choices {
		if c.ID == a.Pending && !c.Archived {
			return nil
		}
	}
	return invalid("periods.advance.pending", "must be an active choice of %q", a.Status)
}

// checkRenewal: the start date field differs from the reminder's date and
// the fields to empty are distinct active fields (other than the dates).
func (s *Store) checkRenewal(ctx context.Context, wsID uuid.UUID, i int, r ReminderRule) error {
	if r.RenewFrom == "" {
		if len(r.RenewClear) > 0 {
			return invalid("reminders", "reminders[%d]: renew_clear needs renew_from", i)
		}
		return nil
	}
	if r.RenewFrom == r.Field {
		return invalid("reminders", "reminders[%d]: renew_from must differ from field", i)
	}
	if err := s.checkRuleFields(ctx, wsID, "reminders", []string{r.RenewFrom}, 1, FieldDate); err != nil {
		return err
	}
	for _, k := range r.RenewClear {
		if k == r.Field || k == r.RenewFrom {
			return invalid("reminders", "reminders[%d]: renew_clear cannot empty the period's dates", i)
		}
	}
	return s.checkRuleFields(ctx, wsID, "reminders", r.RenewClear, maxRenewClear, "")
}

// checkReminderStatus: the status field's Pending and Done are two distinct
// active choices of it (the field itself is checked by checkRuleFields).
func (s *Store) checkReminderStatus(ctx context.Context, wsID uuid.UUID, i int, r ReminderRule) error {
	if r.Pending == "" || r.Done == "" || r.Pending == r.Done {
		return invalid("reminders", "reminders[%d]: pending and done must be two different choices", i)
	}
	var opts FieldOptions
	err := s.pool.QueryRow(ctx, `SELECT options FROM field_definitions WHERE workspace_id = $1 AND key = $2`,
		wsID, r.StatusField).Scan(&opts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // reported by checkRuleFields
	}
	if err != nil {
		return err
	}
	active := map[string]bool{}
	for _, c := range opts.Choices {
		active[c.ID] = !c.Archived
	}
	if !active[r.Pending] || !active[r.Done] {
		return invalid("reminders", "reminders[%d]: pending and done must be active choices of %q", i, r.StatusField)
	}
	return nil
}

func (s *Store) checkRuleFields(ctx context.Context, wsID uuid.UUID, path string, keys []string, limit int, typ string) error {
	if len(keys) > limit {
		return invalid(path, "at most %d fields", limit)
	}
	seen := map[string]bool{}
	for i, k := range keys {
		if seen[k] {
			return invalid(path, "%q is listed twice", k)
		}
		seen[k] = true
		var t string
		var archived bool
		err := s.pool.QueryRow(ctx, `SELECT field_type, archived_at IS NOT NULL FROM field_definitions WHERE workspace_id = $1 AND key = $2`,
			wsID, k).Scan(&t, &archived)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (archived || (typ != "" && t != typ))) {
			if typ != "" {
				return invalid(path, "%s[%d] must be an active %s field", path, i, typ)
			}
			return invalid(path, "%s[%d] must be an active field", path, i)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// checkSummary validates the summary bar: labels of 1-60 characters, number,
// money or number-formula fields, units of up to 8 characters.
func (s *Store) checkSummary(ctx context.Context, wsID uuid.UUID, items []SummaryItem) error {
	if len(items) > maxSummaryItems {
		return invalid("summary", "at most %d entries", maxSummaryItems)
	}
	for i := range items {
		it := &items[i]
		path := "summary[" + strconv.Itoa(i) + "]"
		label, err := text(path+".label", it.Label, 1, 60)
		if err != nil {
			return err
		}
		it.Label = label
		if it.Unit, err = text(path+".unit", it.Unit, 0, 8); err != nil {
			return err
		}
		keys := []string{it.Field}
		if it.Minus != "" {
			keys = append(keys, it.Minus)
		}
		types, err := fieldTypesByKey(ctx, s.pool, wsID, keys)
		if err != nil {
			return err
		}
		for _, k := range keys {
			switch types[k] {
			case FieldNumber, FieldMoney, "formula:number":
			default:
				return invalid(path, "%q must be a number, money or number formula field", k)
			}
		}
	}
	return nil
}

// checkCompleteFields applies a project's complete fields to a status move
// by a person (ADR-0061), on the item's new values: a move into a done
// status needs every field true; a move from done/canceled to an open
// status is refused while every field is true (clear one first, possibly
// in the same change). A zero actor is the system: always allowed.
func checkCompleteFields(ctx context.Context, q querier, wsID, projectID, from, to, actor uuid.UUID, fields map[string]any) error {
	if actor == uuid.Nil || from == to {
		return nil
	}
	var keys []string
	var fromCat, toCat string
	err := q.QueryRow(ctx, `SELECT r.complete_fields,
			(SELECT category FROM statuses WHERE id = $3), (SELECT category FROM statuses WHERE id = $4)
		FROM project_rules r WHERE r.workspace_id = $1 AND r.project_id = $2`, wsID, projectID, from, to).Scan(&keys, &fromCat, &toCat)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(keys) == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	all := true
	for _, k := range keys {
		if v, _ := fields[k].(bool); !v {
			all = false
			break
		}
	}
	closed := func(c string) bool { return c == "done" || c == "canceled" }
	switch {
	case toCat == "done" && fromCat != "done" && !all:
		return &ConflictError{Code: "complete_requires", Message: "tick every one of these fields before completing: " + strings.Join(keys, ", ")}
	case closed(fromCat) && !closed(toCat) && all:
		return &ConflictError{Code: "close_lock", Message: "these fields are all set, clear one before reopening: " + strings.Join(keys, ", ")}
	}
	return nil
}
