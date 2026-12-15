// Request performance panel helpers (ADR-0127): periods and sorting.
import type { RequestStatsRow } from "../api/requestStats";
import { todayIn } from "./calendar";

export type PeriodKind = "week" | "month" | "custom";

export interface Period {
  kind: PeriodKind;
  from: string;
  to: string;
}

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${String(d.getUTCFullYear())}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}`;

/** The week (Monday to Sunday) or month that holds today (YYYY-MM-DD). */
export function periodRange(kind: Exclude<PeriodKind, "custom">, today: string): { from: string; to: string } {
  const [y, m, d] = today.split("-").map(Number) as [number, number, number];
  if (kind === "month") {
    return { from: ymd(new Date(Date.UTC(y, m - 1, 1))), to: ymd(new Date(Date.UTC(y, m, 0))) };
  }
  const day = new Date(Date.UTC(y, m - 1, d));
  const back = (day.getUTCDay() + 6) % 7; // days since Monday
  const from = new Date(Date.UTC(y, m - 1, d - back));
  return { from: ymd(from), to: ymd(new Date(Date.UTC(y, m - 1, d - back + 6))) };
}

export type SortKey =
  | "display_name" | "received" | "resolved" | "open" | "overdue_now" | "on_time_pct"
  | "response_median" | "response_avg" | "resolution_median" | "resolution_avg" | "score" | "paused_minutes";

/** Sorted rows; empty values (nothing to measure) always go last. */
export function sortRows(rows: readonly RequestStatsRow[], key: SortKey, dir: "asc" | "desc"): RequestStatsRow[] {
  const sign = dir === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => {
    const x = a[key];
    const y = b[key];
    if (x == null && y == null) return a.display_name.localeCompare(b.display_name);
    if (x == null) return 1;
    if (y == null) return -1;
    const c = typeof x === "string" ? x.localeCompare(y as string) : x - (y as number);
    return c === 0 ? a.display_name.localeCompare(b.display_name) : sign * c;
  });
}

/** "66,7 %" style percentage with one decimal; "—" when empty. */
export function formatPct(v: number | null, lang: string): string {
  if (v == null) return "—";
  return new Intl.NumberFormat(lang === "en" ? "en-GB" : lang === "ru" ? "ru-RU" : "tr-TR", { maximumFractionDigits: 1 }).format(v) + " %";
}

/** This month in the workspace's time zone: the default period. */
export function defaultPeriod(tz: string | undefined): Period {
  return { kind: "month", ...periodRange("month", todayIn(tz)) };
}
