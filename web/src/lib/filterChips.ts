import type { FieldDefinition, Member, Status } from "../api/types";
import { t } from "../i18n";
import { tap } from "../i18n-approvals";
import { tlg } from "../i18n-ledger";
import { tps } from "../i18n-passive";
import { valueType } from "./formula";
import { operatorText, pickedChoices } from "./columnFilter";
import { formatDate } from "./format";
import { tv } from "../i18n-views";
import type { PageState } from "./views";

// Active filters as removable chips (ADR-0035): label and the state patch
// that removes the filter.
export interface FilterChip {
  key: string;
  label: string;
  clear: Partial<PageState>;
}

const DUE_LABEL = (): Record<Exclude<PageState["due"], "">, string> => ({
  overdue: t.dueOverdue,
  today: t.dueToday,
  week: t.dueWeek,
  month: t.dueMonth,
  none: t.dueNone,
});

/** A field filter's value in words: "≥ 900", "boşdur", "PAŞA, Qala". */
export function filterValueText(f: FieldDefinition | undefined, v: string): string {
  // Column operators (ADR-0048): "~text" contains, "a..b" ranges (dates shown as dates).
  const bound = (b: string) => (f && valueType(f) === "date" ? formatDate(b) : b);
  const op = operatorText(v, bound, { contains: tv.chipContains, from: tv.chipFrom, to: tv.chipTo, empty: tv.chipEmpty, set: tv.chipSet });
  if (op !== null) return op;
  if (f && valueType(f) === "boolean") return v === "true" ? t.yes : t.no;
  const choice = (id: string) => f?.options.choices?.find((c) => c.id === id)?.label;
  return v.startsWith("in:") ? pickedChoices(v).map((id) => choice(id) ?? "?").join(", ") : (choice(v) ?? v);
}

export function filterChips(
  s: PageState,
  statuses: readonly Status[],
  fields: ReadonlyMap<string, FieldDefinition>,
  members: ReadonlyMap<string, Member>,
): FilterChip[] {
  const out: FilterChip[] = [];
  if (s.assignee) {
    const who = s.assignee === "me" ? t.filterMine : s.assignee === "none" ? t.filterNone : (members.get(s.assignee)?.display_name ?? "…");
    out.push({ key: "assignee", label: `${t.assignee}: ${who}`, clear: { assignee: "" } });
  }
  if (s.due) out.push({ key: "due", label: `${t.dueFilter}: ${DUE_LABEL()[s.due]}`, clear: { due: "" } });
  if (s.approval) out.push({ key: "approval", label: s.approval === "mine" ? tap.filter.mine : tap.filter.pending, clear: { approval: "" } });
  if (s.blocked) out.push({ key: "blocked", label: tlg.blockedChip, clear: { blocked: false } });
  if (s.state) out.push({ key: "state", label: tps.chip(s.state === "passive" ? tps.archive : tps.all), clear: { state: "" } });
  if (s.sla) out.push({ key: "sla", label: s.sla === "breached" ? tlg.queue.sla_breached : tlg.queue.sla_at_risk, clear: { sla: "" } });
  if (s.category) out.push({ key: "category", label: tlg.statuses(t.category[s.category]), clear: { category: "" } });
  if (s.status.length > 0) {
    // Statuses of several item types can share a name: list it once.
    const names = [...new Set(s.status.map((id) => statuses.find((x) => x.id === id)?.name ?? "…"))].join(", ");
    out.push({ key: "status", label: tlg.statuses(names), clear: { status: [] } });
  }
  for (const [k, v] of Object.entries(s.fields)) {
    const f = fields.get(k);
    const value = filterValueText(f, v);
    const rest = Object.fromEntries(Object.entries(s.fields).filter(([x]) => x !== k));
    out.push({ key: "field." + k, label: `${f?.name ?? k}: ${value}`, clear: { fields: rest } });
  }
  return out;
}

