import type { FieldDefinition, FieldValue, Item } from "../api/types";
import { daysLate, lateLevel, type LateLevel } from "./overdue";
import { isPhoneField, telHref } from "./phone";
import { num } from "./report";
import { fieldKey, isFieldColumn } from "./views";

// The phone's card list (ADR-0153), kept pure for tests: how much of this
// month's payment is in, which urgency group a card belongs to, and the few
// fields a card shows.

/** The payment fields of a project: its report panel's (ADR-0066) and its cycle's paid checkbox. */
export interface PayFields {
  plan: string;
  remaining: string;
  /** null: the project has no paid checkbox, a done item is a paid one. */
  paid: string | null;
}

export interface Payment {
  plan: number;
  remaining: number;
  paid: boolean;
  /** Share of this month's payment that is in, 0-100; 100 only when nothing is left. */
  percent: number;
}

export function paymentOf(it: Item, f: PayFields): Payment {
  const plan = num(it.fields[f.plan]);
  const paid = f.paid ? it.fields[f.paid] === true : it.status.category === "done";
  // An empty balance on an unpaid item is a month not opened yet: all of it is due.
  const raw = it.fields[f.remaining];
  const remaining = paid ? 0 : raw === null || raw === undefined ? plan : num(raw);
  if (paid) return { plan, remaining: 0, paid, percent: 100 };
  const share = plan > 0 ? Math.round(((plan - remaining) / plan) * 100) : 0;
  return { plan, remaining, paid, percent: Math.min(remaining > 0 || plan <= 0 ? 99 : 100, Math.max(0, share)) };
}

/** In the order they are shown: the most urgent first. */
export const PAY_GROUPS = ["late", "week", "later", "paid", "closed"] as const;
export type PayGroup = (typeof PAY_GROUPS)[number];

export interface PayCard {
  item: Item;
  pay: Payment;
  /** Days past the due date (negative: days left); null without a due date. */
  days: number | null;
  level: LateLevel;
}

export interface PayGroupRows {
  group: PayGroup;
  cards: PayCard[];
  remaining: number;
}

function groupOf(c: PayCard): PayGroup {
  if (c.item.status.category === "canceled") return "closed";
  if (c.pay.paid) return "paid";
  if (c.level > 0) return "late";
  // The "this week" of the due filter: today and the next six days.
  return c.days !== null && c.days <= 0 && c.days >= -6 ? "week" : "later";
}

const byNumber = (a: PayCard, b: PayCard) => a.item.number - b.item.number;
/** Longest late (or soonest due) first; no date last. */
const byDue = (a: PayCard, b: PayCard) => (b.days ?? -Infinity) - (a.days ?? -Infinity) || byNumber(a, b);

/** The cards by urgency; empty groups are left out. */
export function payGroups(items: readonly Item[], f: PayFields, today: string): PayGroupRows[] {
  const groups = new Map<PayGroup, PayCard[]>();
  for (const item of items) {
    const days = item.due_date ? daysLate(item.due_date, today) : null;
    const pay = paymentOf(item, f);
    const card: PayCard = { item, pay, days, level: item.overdue && !pay.paid && days !== null ? lateLevel(Math.max(1, days)) : 0 };
    const g = groupOf(card);
    const list = groups.get(g);
    if (list) list.push(card);
    else groups.set(g, [card]);
  }
  return PAY_GROUPS.flatMap((group) => {
    const cards = groups.get(group);
    if (!cards) return [];
    return [{ group, cards: cards.sort(byDue), remaining: cards.reduce((n, c) => n + c.pay.remaining, 0) }];
  });
}

/** Planned, collected and still owed over the listed cards; closed ones do not count. */
export function payTotals(groups: readonly PayGroupRows[]) {
  let plan = 0;
  let remaining = 0;
  let count = 0;
  for (const g of groups) {
    if (g.group === "closed") continue;
    for (const c of g.cards) plan += c.pay.plan;
    remaining += g.remaining;
    count += g.cards.length;
  }
  const collected = plan - remaining;
  return { plan, remaining, collected, count, percent: plan > 0 ? Math.max(0, Math.min(remaining > 0 ? 99 : 100, Math.round((collected / plan) * 100))) : 0 };
}

export const MAX_CARD_FIELDS = 4;

const QUIET: ReadonlySet<string> = new Set(["boolean", "long_text", "multi_select"]);
const filled = (v: FieldValue | undefined) => v !== undefined && v !== null && v !== "" && !(Array.isArray(v) && v.length === 0);

/**
 * The columns a plain card shows: the project's chosen card fields, else the
 * first columns of the view that say something in one short line. Empty
 * values are skipped, so a card never has blank rows.
 */
export function cardColumns(it: Item, chosen: readonly string[], columns: readonly string[], fields: ReadonlyMap<string, FieldDefinition>): string[] {
  if (chosen.length > 0) return chosen.filter((k) => fields.has(k) && filled(it.fields[k])).map((k) => "field." + k);
  const out: string[] = [];
  for (const c of columns) {
    if (out.length === MAX_CARD_FIELDS) break;
    if (c === "assignee" ? it.assignee_id !== null : c === "due_date" ? it.due_date !== null : false) out.push(c);
    if (!isFieldColumn(c)) continue;
    const def = fields.get(fieldKey(c));
    if (!def || QUIET.has(def.type) || isPhoneField(def) || !filled(it.fields[def.key])) continue;
    out.push(c);
  }
  return out;
}

/** The item's first callable number, as a tel: link. */
export function callHref(it: Item, fields: ReadonlyMap<string, FieldDefinition>): string | null {
  for (const def of fields.values()) {
    if (def.archived || !isPhoneField(def)) continue;
    const href = telHref(it.fields[def.key]);
    if (href) return href;
  }
  return null;
}
