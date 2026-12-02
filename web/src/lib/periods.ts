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

// A mapped column's copy for a later year (ADR-0083): "y2:field.kasko_end".
// Year 1 is the column itself.
const YEAR_COLUMN = /^y(\d+):(.+)$/;

export function yearColumn(year: number, col: string): string {
  return year <= 1 ? col : `y${String(year)}:${col}`;
}

export function parseYearColumn(col: string): { year: number; col: string } {
  const m = YEAR_COLUMN.exec(col);
  return m?.[1] && m[2] ? { year: Number(m[1]), col: m[2] } : { year: 1, col };
}

// A closed year's strip column (ADR-0083): "years:2".
export function closedYearColumn(year: number): string {
  return `years:${String(year)}`;
}

export function parseClosedYear(col: string): number | undefined {
  const m = /^years:(\d+)$/.exec(col);
  return m?.[1] ? Number(m[1]) : undefined;
}

// How many year groups a mapped table shows (ADR-0083): at least three,
// more when the periods reach further or the viewer added one ("+ İl",
// kept per browser and project).
export const MIN_YEARS = 3;
export const MAX_YEARS = 10;
const YEARS_KEY = "nebula.years.";

export function storedYears(scope: string): number {
  try {
    const n = Number(localStorage.getItem(YEARS_KEY + scope));
    return Number.isInteger(n) && n > 0 ? Math.min(n, MAX_YEARS) : 0;
  } catch {
    return 0;
  }
}

export function storeYears(scope: string, n: number): void {
  try {
    localStorage.setItem(YEARS_KEY + scope, String(Math.min(n, MAX_YEARS)));
  } catch {
    // private mode or blocked storage: the added year lasts until reload
  }
}
