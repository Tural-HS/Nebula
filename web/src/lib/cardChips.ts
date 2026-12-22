// Calendar cards show the view's select fields as chips (ADR-0087): the
// choices in their own colour, so a month reads at a glance (format,
// platform). Yes/no fields marked as card badges (options.card_badge,
// ADR-0105) show as a green badge while ticked, with the day they were
// ticked (from the audit log) and how that compares with the due date.

import type { FieldDefinition, Item } from "../api/types";
import { tc } from "../i18n-calendar";
import { formatDate } from "./format";
import { daysLate } from "./overdue";

export interface CardChip {
  key: string;
  label: string;
  color: string | null;
  /** A ticked yes/no badge (ADR-0105); never the card's accent colour. */
  badge?: true;
  /** Hover text: when the badge was ticked. */
  title?: string;
}

/** Emerald 500: the badges' green, like the table's ✓. */
export const BADGE_COLOR = "#10b981";

const isBadge = (f: FieldDefinition) => f.type === "boolean" && f.options.card_badge === true;

/**
 * Fields a calendar card can show: select fields and yes/no card badges. A
 * select with a single choice (one branch) would put the same word on every
 * card, so it is left out until it has a second one.
 */
export const canShowOnCard = (f: FieldDefinition) =>
  !f.archived && (((f.type === "select" || f.type === "multi_select") && (f.options.choices?.length ?? 0) > 1) || isBadge(f));

/**
 * The card fields among the view's columns ("field.<key>"), in column order:
 * select fields and yes/no fields marked as card badges.
 */
export function cardFields(columns: readonly string[], fields: ReadonlyMap<string, FieldDefinition>): FieldDefinition[] {
  const out: FieldDefinition[] = [];
  for (const c of columns) {
    if (!c.startsWith("field.")) continue;
    const f = fields.get(c.slice("field.".length));
    if (f && canShowOnCard(f)) out.push(f);
  }
  return out;
}

/**
 * "Ödədi: 7 dek 2026 · 7 gün tez": when a ticked yes/no field was last
 * switched on and how that compares with the item's due date. undefined
 * when the day is unknown (not loaded by a list, or no audit event).
 */
export function tickedTitle(item: Item, key: string, name: string): string | undefined {
  const day = item.ticked_on?.[key];
  if (!day) return undefined;
  const date = formatDate(day);
  if (!item.due_date) return tc.tickedOn(name, date);
  const late = daysLate(item.due_date, day);
  const rel = late < 0 ? tc.tickedEarly(-late) : late > 0 ? tc.tickedLate(late) : tc.tickedOnTime;
  return tc.tickedOnRel(name, date, rel);
}

/**
 * An item's chips for these fields: first a badge for each ticked badge
 * field (so compact month cells keep them), then one per chosen choice,
 * unknown ids skipped.
 */
export function cardChips(item: Item, defs: readonly FieldDefinition[]): CardChip[] {
  const out: CardChip[] = [];
  for (const def of defs) {
    if (!isBadge(def) || item.fields[def.key] !== true) continue;
    const title = tickedTitle(item, def.key, def.name);
    out.push({ key: def.key, label: def.name, color: BADGE_COLOR, badge: true, ...(title ? { title } : {}) });
  }
  for (const def of defs) {
    const raw = item.fields[def.key];
    const ids = Array.isArray(raw) ? raw.filter((x): x is string => typeof x === "string") : typeof raw === "string" ? [raw] : [];
    for (const id of ids) {
      const ch = def.options.choices?.find((c) => c.id === id);
      if (ch) out.push({ key: def.key + ":" + id, label: ch.label, color: ch.color ?? null });
    }
  }
  return out;
}
