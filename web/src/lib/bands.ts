// Colour bands of a number formula (ADR-0089): green up to the first limit,
// yellow up to the second, red above it. Used for a risk column such as
// "days the linked payment is late". The colour never carries the meaning
// alone: the chip also shows the band's name and the number.

import type { FieldDefinition, FieldValue } from "../api/types";

export type Band = "ok" | "warn" | "risk";

/** The band of a value, or null when the field has no bands or the value is not a number. */
export function bandOf(def: FieldDefinition | undefined, raw: FieldValue | undefined): Band | null {
  const b = def?.type === "formula" ? def.options.formula?.bands : undefined;
  if (!b || typeof raw !== "number") return null;
  if (raw <= b[0]) return "ok";
  if (raw <= b[1]) return "warn";
  return "risk";
}

/** Chip colours per band (text, background, ring), light and dark; AA contrast like LATE_CHIP. */
export const BAND_CHIP: Record<Band, string> = {
  ok: "bg-emerald-100 font-medium text-emerald-900 ring-1 ring-emerald-400 dark:bg-emerald-500/25 dark:text-emerald-50 dark:ring-emerald-500/70",
  warn: "bg-yellow-100 font-medium text-yellow-900 ring-1 ring-yellow-400 dark:bg-yellow-400/25 dark:text-yellow-100 dark:ring-yellow-500/70",
  risk: "bg-red-100 font-medium text-red-800 ring-1 ring-red-400 dark:bg-red-600/35 dark:text-red-100 dark:ring-red-500/80",
};
