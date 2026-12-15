// Helpers for issued documents (ADR-0092).
import type { RenderError } from "../api/documents";
import { tdoc } from "../i18n-documents";

/** "2026-12-08" → "08.12.2026", as on the paper. */
export function paperDate(d: string | null): string {
  const m = d ? /^(\d{4})-(\d{2})-(\d{2})/.exec(d) : null;
  return m ? `${m[3] ?? ""}.${m[2] ?? ""}.${m[1] ?? ""}` : "";
}

/** Missing placeholder names ("field.dl_number") as the fields' own names. */
export function missingText(err: RenderError, names: Map<string, string>): string {
  const list = (err.missing ?? []).map((n) => names.get(n.replace(/^field\./, "")) ?? n);
  return list.length > 0 ? tdoc.missing(list.join(", ")) : err.message;
}

/** The duration buttons, in months. */
export const ISSUE_MONTHS = [1, 3, 6, 12] as const;

/** Adds months to a YYYY-MM-DD date, clamping to the month's last day
 * (31.01 + 1 month = 28/29.02), as the server does. */
export function addMonths(day: string, months: number): string {
  const [y, m, d] = day.split("-").map(Number) as [number, number, number];
  const first = new Date(Date.UTC(y, m - 1 + months, 1));
  const last = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth() + 1, 0)).getUTCDate();
  const out = new Date(Date.UTC(first.getUTCFullYear(), first.getUTCMonth(), Math.min(d, last)));
  return out.toISOString().slice(0, 10);
}

/** The day after a YYYY-MM-DD date. */
export function nextDay(day: string): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toISOString().slice(0, 10);
}
