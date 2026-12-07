// Calendar cards show the view's select fields as chips (ADR-0087): the
// choices in their own colour, so a month reads at a glance (format,
// platform). Only select and multi-select fields qualify.

import type { FieldDefinition, Item } from "../api/types";

export interface CardChip {
  key: string;
  label: string;
  color: string | null;
}

/** The select fields among the view's columns ("field.<key>"), in column order. */
export function cardFields(columns: readonly string[], fields: ReadonlyMap<string, FieldDefinition>): FieldDefinition[] {
  const out: FieldDefinition[] = [];
  for (const c of columns) {
    if (!c.startsWith("field.")) continue;
    const f = fields.get(c.slice("field.".length));
    if (f && !f.archived && (f.type === "select" || f.type === "multi_select")) out.push(f);
  }
  return out;
}

/** An item's chips for these fields: one per chosen choice, unknown ids skipped. */
export function cardChips(item: Item, defs: readonly FieldDefinition[]): CardChip[] {
  const out: CardChip[] = [];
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
