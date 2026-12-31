import type { FieldValue, Item } from "../api/types";
import { tdb } from "../i18n-debt";
import { endedOn, monthOf, payDayIn, shiftMonth, type CycleDays } from "./calendar";
import { formatDate } from "./format";
import { num } from "./report";

// What a late customer owes in all (ADR-0157). The monthly cycle leaves an
// unpaid item on its first unpaid month (ADR-0055), so its balance is that
// month's only. Every payment day that has passed since adds another monthly
// payment. Nothing is stored: the sum follows the item and the calendar.

export interface DebtFields {
  /** The monthly payment field. */
  plan: string;
  /** What is left of the item's own (first unpaid) month. */
  remaining: string;
  cycle: CycleDays;
}

export interface DebtMonth {
  /** The payment day that passed unpaid. */
  day: string;
  amount: number;
  /** Part of the month is already in. */
  partly: boolean;
}

export interface Debt {
  total: number;
  months: DebtMonth[];
}

const empty = (v: FieldValue | undefined) => v === null || v === undefined || v === "";

/** The unpaid months of a late item up to and including today; null when it owes nothing late. */
export function debtOf(item: Item, f: DebtFields | null, today: string): Debt | null {
  if (!f?.cycle.enabled || !f.cycle.paid_field || !item.overdue || !item.due_date || item.fields[f.cycle.paid_field] === true) return null;
  const plan = num(item.fields[f.plan]);
  // An empty balance is a month not opened yet: all of it is due.
  const first = empty(item.fields[f.remaining]) ? plan : num(item.fields[f.remaining]);
  const months: DebtMonth[] = [{ day: item.due_date, amount: first, partly: first < plan }];
  const payDay = payDayIn(item, f.cycle);
  const ended = endedOn(item, f.cycle);
  for (let m = shiftMonth(monthOf(item.due_date), 1); payDay && plan > 0 && m <= monthOf(today); m = shiftMonth(m, 1)) {
    const day = payDay(m);
    if (day <= today && (ended === null || day <= ended)) months.push({ day, amount: plan, partly: false });
  }
  // Cents, so that sums of decimals stay exact.
  const total = months.reduce((n, x) => n + Math.round(x.amount * 100), 0) / 100;
  return total > 0 ? { total, months } : null;
}

/** The debt in one sentence, for screen readers. */
export const debtText = (d: Debt, money: (n: number) => string) =>
  `${tdb.total}: ${money(d.total)}. ${d.months.map((m) => `${formatDate(m.day)}: ${money(m.amount)}`).join("; ")}`;
