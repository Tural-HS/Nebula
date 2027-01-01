import type { ChangeField } from "../api/admin";
import type { FieldDefinition } from "../api/types";
import { ta } from "../i18n-admin";
import { tdb } from "../i18n-debt";
import { formatDate } from "./format";

const isoDay = /^\d{4}-\d{2}-\d{2}$/;

/** A stored value as people read it: yes/no, a choice's label, a date. */
export function show(ch: ChangeField, side: "from" | "to", byKey: Map<string, FieldDefinition>): string {
  const v = ch[side];
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "boolean") return v ? ta.changes.yes : ta.changes.no;
  const def = ch.key.startsWith("fields.") ? byKey.get(ch.key.slice(7)) : undefined;
  const label = (id: unknown) => def?.options.choices?.find((x) => x.id === id)?.label ?? String(id);
  if (Array.isArray(v)) return v.map(label).join(", ");
  if (typeof v === "string") {
    if (def && (def.type === "select" || def.type === "multi_select")) return label(v);
    if (isoDay.test(v)) return formatDate(v);
    return v.length > 120 ? v.slice(0, 120) + "…" : v;
  }
  if (typeof v === "number") return String(v);
  return JSON.stringify(v);
}

/** A changed key as people read it: the field's name, or the base column's. */
export function fieldName(key: string, byKey: Map<string, FieldDefinition>): string {
  if (key.startsWith("fields.")) return byKey.get(key.slice(7))?.name ?? key.slice(7);
  if (key.startsWith("arrears.")) return tdb.monthOf(formatDate(key.slice(8)));
  return (ta.changes.base as Record<string, string>)[key] ?? key;
}
