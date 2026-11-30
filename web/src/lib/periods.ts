// Periods of renewal chains (ADR-0074) and year tabs (ADR-0075/0077).
import type { ProjectRules } from "../api/hooks";
import type { RenewalWatch } from "./overdue";

/** "2025–2026" from the period's dates; the end year alone without a start. */
export function periodLabel(p: { start: string | null; end: string | null }): string {
  const y = (d: string | null) => (d && /^\d{4}-/.test(d) ? d.slice(0, 4) : "");
  const from = y(p.start);
  const to = y(p.end);
  if (from && to && from !== to) return `${from}–${to}`;
  return to || from || "—";
}

/** The year a page shows: ?year=N, else the main table (0) or, with a column map, year 1. */
export function yearOf(param: string | null, overlay: boolean): number {
  const n = Number(param);
  return Number.isInteger(n) && n > 0 ? n : overlay ? 1 : 0;
}

/** Renewal colour rules of the period project, by date field. */
export function renewalWatches(rules: ProjectRules | undefined): Map<string, RenewalWatch> {
  const out = new Map<string, RenewalWatch>();
  for (const r of rules?.reminders ?? []) if (r.status_field && r.done) out.set(r.field, { statusField: r.status_field, done: r.done });
  return out;
}
