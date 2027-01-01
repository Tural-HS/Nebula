import type { Item } from "../api/types";
import { tdb } from "../i18n-debt";
import { formatDate } from "./format";

// What a late customer owes, month by month (ADR-0157, ADR-0159). The server
// adds it up: what is left of each closed month is kept apart from the
// item's balance, which is always the current month's.

export interface DebtMonth {
  /** The payment day that passed unpaid. */
  day: string;
  amount: number;
  /** Part of the month is already in. */
  partly: boolean;
  /** A closed month, corrected on its own; false: it is still the item's balance. */
  closed: boolean;
}

export interface Debt {
  total: number;
  months: DebtMonth[];
}

/** The field keys the lists show a debt with. */
export interface DebtFields {
  /** The balance: what is left of the current month. */
  remaining: string;
  /** The yes/no field that settles a month. */
  paid: string;
}

/** The debt of a late item; null when it owes nothing late, or its paid tick is on its way to the server. */
export const debtOf = (item: Item, f: DebtFields | null): Debt | null =>
  f && item.overdue && item.fields[f.paid] !== true ? (item.debt ?? null) : null;

/** The debt is more than the balance beside it: other months are owed too. */
export const beyondBalance = (d: Debt) => d.months.length > 1 || d.months.some((m) => m.closed);

/** The debt in one sentence, for screen readers. */
export const debtText = (d: Debt, money: (n: number) => string) =>
  `${tdb.total}: ${money(d.total)}. ${d.months.map((m) => `${formatDate(m.day)}: ${money(m.amount)}`).join("; ")}`;
