// Labels for the periods of a renewal chain (ADR-0074).

/** "2025–2026" from the period's dates; the end year alone without a start. */
export function periodLabel(p: { start: string | null; end: string | null }): string {
  const y = (d: string | null) => (d && /^\d{4}-/.test(d) ? d.slice(0, 4) : "");
  const from = y(p.start);
  const to = y(p.end);
  if (from && to && from !== to) return `${from}–${to}`;
  return to || from || "—";
}
