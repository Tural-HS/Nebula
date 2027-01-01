// The calendar's week (ADR-0161): every customer of a day with all that is
// known about the month's payment. A closed month is read from its snapshot,
// since the items themselves have moved on to the next month.

import type { CycleInput, EndedItem, SnapshotRow } from "../api/cycle";
import type { FieldValue, Item } from "../api/types";
import { addDays, monthOf, payDayIn, weekday, type Month, type NextDue } from "./calendar";
import type { Debt } from "./debt";
import { daysLate } from "./overdue";

/** The field keys a payment is read from. */
export interface PayKeys {
  plan: string;
  remaining: string;
  paid: string;
}

/** expected: its day is still to come; none: not a payment. */
export type PayState = "paid" | "partly" | "late" | "unpaid" | "expected" | "none";

export interface WeekEntry {
  number: number;
  key: string;
  title: string;
  state: PayState;
  /** Shown when the state is "none". */
  status: string;
  /** Days past the payment day; 0 when it is not late. */
  days: number;
  plan: number;
  paid: number;
  rest: number;
  /** What is owed over all months, when that is more than this month's rest. */
  debt: Debt | null;
  fields: Record<string, FieldValue>;
}

/** The Monday-to-Sunday week of a day. */
export function weekOf(day: string): string[] {
  const first = addDays(day, -weekday(day));
  return Array.from({ length: 7 }, (_, i) => addDays(first, i));
}

const num = (v: FieldValue | undefined): number | null => {
  const n = typeof v === "number" ? v : typeof v === "string" && v !== "" ? Number(v) : NaN;
  return Number.isFinite(n) ? n : null;
};

function amounts(fields: Record<string, FieldValue>, keys: PayKeys, left?: number) {
  const plan = num(fields[keys.plan]) ?? 0;
  const rest = fields[keys.paid] === true ? 0 : Math.max(0, left ?? num(fields[keys.remaining]) ?? plan);
  return { plan, rest, paid: Math.max(0, plan - rest) };
}

/** An item on its due date, or on a later payment day of it. */
export function liveEntry(item: Item, day: string, keys: PayKeys | null, today: string, planned = false): WeekEntry {
  const base = { number: item.number, key: item.key, title: item.title, status: item.status.name, fields: item.fields };
  const paid = keys !== null && item.fields[keys.paid] === true;
  const closed = item.status.category === "done" || item.status.category === "canceled";
  if (!keys || (closed && !paid)) return { ...base, state: "none", days: item.overdue ? Math.max(0, daysLate(day, today)) : 0, plan: 0, paid: 0, rest: 0, debt: null };
  const owed = item.overdue && !paid ? (item.debt ?? null) : null;
  // A late item's balance is the current month's (ADR-0159): an earlier
  // month has its own rest.
  const a = amounts(item.fields, keys, planned ? num(item.fields[keys.plan]) ?? 0 : owed?.months.find((m) => m.day === day)?.amount);
  const late = !paid && day < today;
  const state: PayState = paid ? "paid" : a.paid > 0 ? "partly" : late ? "late" : "expected";
  return { ...base, ...a, state, days: late ? daysLate(day, today) : 0, debt: owed && owed.total > a.rest ? owed : null };
}

type Days = Pick<CycleInput, "due_day_field" | "due_start_field"> & { ended?: readonly EndedItem[] };

/** A closed month's customers by payment day; `debts`: what each owes today. */
export function closedEntries(rows: readonly SnapshotRow[], month: Month, project: string, cycle: Days, keys: PayKeys, debts?: ReadonlyMap<number, Debt>): Map<string, WeekEntry[]> {
  const out = new Map<string, WeekEntry[]>();
  for (const r of rows) {
    const day = payDayIn(r, { due_day_field: cycle.due_day_field, due_start_field: cycle.due_start_field ?? null })?.(month);
    if (!day) continue;
    // Nothing falls due in or before the start month (what was paid all the
    // same is shown), or after the lease closed.
    const start = cycle.due_start_field ? r.fields[cycle.due_start_field] : undefined;
    if (r.fields[keys.paid] !== true && typeof start === "string" && start !== "" && monthOf(start) >= month) continue;
    const ended = cycle.ended?.find((e) => e.number === r.number)?.on;
    if (ended && day > ended) continue;
    const a = amounts(r.fields, keys);
    const owed = r.fields[keys.paid] === true ? undefined : debts?.get(r.number);
    const entry: WeekEntry = {
      number: r.number, key: `${project}-${String(r.number)}`, title: r.title, status: r.status_name, days: 0, debt: owed && owed.total > a.rest ? owed : null, fields: r.fields, ...a,
      state: r.fields[keys.paid] === true ? "paid" : a.paid > 0 ? "partly" : "unpaid",
    };
    const list = out.get(day);
    if (list) list.push(entry);
    else out.set(day, [entry]);
  }
  return out;
}

const ORDER: Record<PayState, number> = { late: 0, unpaid: 1, partly: 2, expected: 3, none: 4, paid: 5 };

/** Who still owes first. */
export const sortEntries = (list: readonly WeekEntry[]): WeekEntry[] =>
  [...list].sort((a, b) => ORDER[a.state] - ORDER[b.state] || a.number - b.number);

/**
 * The entries of each day. Days of a closed month come from its snapshot
 * only: an unpaid item still on such a day is in the snapshot too.
 */
export function weekEntries(days: readonly string[], src: {
  dated: ReadonlyMap<string, Item[]>; next: ReadonlyMap<string, NextDue[]>; closed: ReadonlyMap<Month, ReadonlyMap<string, WeekEntry[]>>; keys: PayKeys | null; today: string;
}): Map<string, WeekEntry[]> {
  return new Map(days.map((d) => {
    const old = src.closed.get(monthOf(d));
    const list = old ? [...(old.get(d) ?? [])] : [
      ...(src.dated.get(d) ?? []).map((it) => liveEntry(it, d, src.keys, src.today)),
      ...(src.next.get(d) ?? []).map((n) => liveEntry(n.item, d, src.keys, src.today, n.planned)),
    ];
    return [d, sortEntries(list)];
  }));
}

export const sumEntries = (list: readonly WeekEntry[]) =>
  list.reduce((s, e) => ({ plan: s.plan + e.plan, paid: s.paid + e.paid, rest: s.rest + e.rest }), { plan: 0, paid: 0, rest: 0 });
