/** Late grace of a project (ADR-0120): days after the due date that do not
 * count as late for risk and the "grace ends" rule trigger. */
export const DEFAULT_GRACE_DAYS = 3;
export const MAX_GRACE_DAYS = 60;

/** The value to save for the grace input: null (empty: the default) or a
 * whole number of days 0..MAX_GRACE_DAYS; undefined when the text is invalid. */
export function graceOut(text: string): number | null | undefined {
  const s = text.trim();
  if (s === "") return null;
  if (!/^\d{1,2}$/.test(s)) return undefined;
  const n = Number(s);
  return n <= MAX_GRACE_DAYS ? n : undefined;
}
