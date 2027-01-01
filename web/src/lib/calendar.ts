// Calendar view helpers (ADR-0023): month grids, Monday first, on plain
// YYYY-MM-DD dates. Due dates are calendar dates in the workspace's time
// zone (ADR-0009), so all arithmetic here is on UTC dates: no local time
// zone or DST can shift a day.

import type { Item } from "../api/types";
import { tc } from "../i18n-calendar";

/** A month as "YYYY-MM". */
export type Month = string;

const MONTH = /^(\d{4})-(0[1-9]|1[0-2])$/;
const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** The month in the URL (?cal=YYYY-MM) or null when absent or malformed. */
export function parseMonth(v: string | null | undefined): Month | null {
  const m = v ? MONTH.exec(v) : null;
  if (!m) return null;
  const y = Number(m[1]);
  return y >= 1900 && y <= 2200 ? v ?? null : null;
}

/** Today's date (YYYY-MM-DD) in an IANA time zone; falls back to UTC for an unknown zone. */
export function todayIn(timeZone: string | undefined, now: Date = new Date()): string {
  try {
    // en-CA formats as YYYY-MM-DD.
    return new Intl.DateTimeFormat("en-CA", { timeZone: timeZone || "UTC", year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
  } catch {
    return now.toISOString().slice(0, 10);
  }
}

const utc = (d: string) => new Date(d + "T00:00:00Z");
const iso = (d: Date) => d.toISOString().slice(0, 10);

export function addDays(day: string, n: number): string {
  const d = utc(day);
  d.setUTCDate(d.getUTCDate() + n);
  return iso(d);
}

export function shiftMonth(m: Month, n: number): Month {
  const [y = 1970, mo = 1] = m.split("-").map(Number);
  const d = new Date(Date.UTC(y, mo - 1 + n, 1));
  return iso(d).slice(0, 7);
}

export const monthOf = (day: string): Month => day.slice(0, 7);

/** Monday = 0 … Sunday = 6. */
export const weekday = (day: string) => (utc(day).getUTCDay() + 6) % 7;

export interface MonthGrid {
  /** Every day shown, whole weeks Monday to Sunday (5 or 6 rows). */
  days: string[];
  first: string;
  last: string;
}

/** The weeks that cover a month, Monday first. */
export function monthGrid(m: Month): MonthGrid {
  const start = m + "-01";
  const first = addDays(start, -weekday(start));
  const end = addDays(shiftMonth(m, 1) + "-01", -1);
  const last = addDays(end, 6 - weekday(end));
  const days: string[] = [];
  for (let d = first; d <= last; d = addDays(d, 1)) days.push(d);
  return { days, first, last };
}

/** Days of the month itself (the phone agenda lists only these). */
export function monthDays(m: Month): string[] {
  const out: string[] = [];
  for (let d = m + "-01"; monthOf(d) === m; d = addDays(d, 1)) out.push(d);
  return out;
}

/** Items by due date, each day ordered as given (the list is sorted by due, then number). */
export function byDay(items: readonly Item[]): Map<string, Item[]> {
  const out = new Map<string, Item[]>();
  for (const it of items) {
    if (!it.due_date || !DAY.test(it.due_date)) continue;
    const list = out.get(it.due_date);
    if (list) list.push(it);
    else out.set(it.due_date, [it]);
  }
  return out;
}

/** Splits a day's items into the ones shown and how many are left for "+N more". */
export function overflow<T>(list: readonly T[], max: number): { shown: T[]; more: number } {
  if (list.length <= max) return { shown: [...list], more: 0 };
  // "+1 more" takes the place of an item, so it never hides just one.
  const keep = Math.max(0, max - 1);
  return { shown: list.slice(0, keep), more: list.length - keep };
}

/**
 * Whether an item would be overdue on a new due date, as the server decides
 * (ADR-0009): past due and not done or canceled. Used for the optimistic
 * card while a drop is saved.
 */
export function overdueOn(it: Pick<Item, "status">, due: string | null, today: string): boolean {
  return due !== null && due < today && (it.status.category === "todo" || it.status.category === "in_progress");
}

/** A real day in the URL (?week=YYYY-MM-DD), else null. */
export function parseDay(v: string | null | undefined): string | null {
  return v && DAY.test(v) && parseMonth(v.slice(0, 7)) && !Number.isNaN(utc(v).getTime()) && iso(utc(v)) === v ? v : null;
}

/** "21–27 Dekabr 2026"; over a month's end "28 Dekabr 2026 – 3 Yanvar 2027". */
export function weekTitle(first: string, last: string): string {
  const d = (x: string) => String(Number(x.slice(8)));
  return monthOf(first) === monthOf(last) ? `${d(first)}–${d(last)} ${monthTitle(monthOf(first))}`
    : `${d(first)} ${monthTitle(monthOf(first))} – ${d(last)} ${monthTitle(monthOf(last))}`;
}

/** "Dekabr 2026". */
export function monthTitle(m: Month): string {
  const [y, mo] = m.split("-").map(Number);
  return `${tc.months[(mo ?? 1) - 1] ?? ""} ${String(y)}`;
}

/** How many months after this one the calendar shows expected payments for. */
export const PLAN_MONTHS = 12;

/** A payment day after the one its item is on. */
export interface NextDue {
  /** The item; for a planned day, as the monthly cycle will reset it. */
  item: Item;
  day: string;
  /** A coming month: nothing is owed for it yet. */
  planned: boolean;
}

export interface CycleDays {
  enabled: boolean;
  due_day_field: string | null;
  due_start_field?: string | null;
  paid_field: string | null;
  clear_fields?: string[];
  include_closed?: boolean;
  ended?: readonly { number: number; on: string }[];
}

/**
 * The day an item is paid on, by month: the due-day field, else the start
 * field, clamped to the month's length. Null without a usable date.
 */
export function payDayIn(item: Pick<Item, "fields">, cycle: Pick<CycleDays, "due_day_field" | "due_start_field">): ((m: Month) => string) | null {
  const dates = [cycle.due_day_field, cycle.due_start_field].map((k) => (k ? item.fields[k] : undefined));
  const source = dates.find((v): v is string => typeof v === "string" && DAY.test(v));
  if (!source) return null;
  return (m) => {
    const end = monthDays(m).at(-1) ?? m + "-28";
    const wanted = `${m}-${source.slice(8, 10)}`;
    return wanted < end ? wanted : end;
  };
}

/** The day an item's lease closed (ADR-0157); null while it is open. */
export const endedOn = (item: Pick<Item, "number">, cycle: Pick<CycleDays, "ended">): string | null =>
  cycle.ended?.find((e) => e.number === item.number)?.on ?? null;

/**
 * The payment days after the one each item is on (ADR-0148), on the day the
 * cycle itself would use: the due-day field, else the start field, clamped to
 * the month. Up to today's month only for an unpaid late item: the cycle
 * leaves it on its old date (ADR-0055). In the PLAN_MONTHS after it for every
 * item the cycle will move: active, not deleted, and not closed unless the
 * cycle takes closed ones. Nothing after the day the item's lease closed.
 */
export function nextDues(
  items: readonly Item[],
  cycle: CycleDays | undefined,
  first: string,
  last: string,
  today: string,
): Map<string, NextDue[]> {
  const out = new Map<string, NextDue[]>();
  if (!cycle?.enabled || !cycle.due_day_field || !cycle.paid_field) return out;
  const now = monthOf(today);
  const lastPlan = shiftMonth(now, PLAN_MONTHS);
  const until = monthOf(last) < lastPlan ? monthOf(last) : lastPlan;
  for (const item of items) {
    if (!item.due_date) continue;
    const owes = item.overdue && item.fields[cycle.paid_field] !== true;
    const goesOn = !item.passive && item.status.category !== "canceled" && (item.status.category !== "done" || cycle.include_closed === true);
    if (!owes && !goesOn) continue;
    const payDay = payDayIn(item, cycle);
    if (!payDay) continue;
    const ended = endedOn(item, cycle);
    const after = shiftMonth(monthOf(item.due_date), 1);
    for (let m = after > monthOf(first) ? after : monthOf(first); m <= until; m = shiftMonth(m, 1)) {
      const planned = m > now;
      if (planned ? !goesOn : !owes) continue;
      const day = payDay(m);
      if (day < first || day > last || (ended !== null && day > ended)) continue;
      const next = { item: planned ? resetByCycle(item, owes, cycle.paid_field, cycle.clear_fields) : item, day, planned };
      const list = out.get(day);
      if (list) list.push(next);
      else out.set(day, [next]);
    }
  }
  return out;
}

/** A paid item is open and unpaid again in a coming month, and late only if it still owes an earlier one. */
function resetByCycle(item: Item, owes: boolean, paid: string, clear: readonly string[] = []): Item {
  const cleared = new Set([paid, ...clear]);
  const fields = Object.fromEntries(Object.entries(item.fields).filter(([k]) => !cleared.has(k)));
  return { ...item, overdue: owes, fields, status: item.status.category === "done" ? { ...item.status, name: "", category: "todo" } : item.status };
}
