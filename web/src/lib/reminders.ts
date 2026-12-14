import type { ReminderRule } from "../api/hooks";

/** The reminder target for the item's own due date (ADR-0124). */
export const DUE_DATE = "due_date";

/** The rule as the server stores it (key order included, so the form can
 * compare it with the saved rules), or null when it is incomplete. A status
 * field without both choices is left out (the server would reject it); a
 * due date rule never has one. */
export function reminderOut(r: ReminderRule): ReminderRule | null {
  if (!r.field || !(r.days >= 1)) return null;
  const base: ReminderRule = { field: r.field, days: r.days, ...(r.workdays ? { workdays: true } : {}) };
  if (r.field === DUE_DATE || !r.status_field || !r.pending || !r.done || r.pending === r.done) return base;
  return {
    ...base, status_field: r.status_field, pending: r.pending, done: r.done,
    ...(r.renew_from && r.renew_from !== r.field ? { renew_from: r.renew_from, renew_clear: r.renew_clear ?? [] } : {}),
  };
}
