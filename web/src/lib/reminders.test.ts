import { describe, expect, it } from "vitest";

import { DUE_DATE, reminderOut } from "./reminders";

describe("reminderOut (ADR-0069, ADR-0124)", () => {
  it("drops incomplete rules", () => {
    expect(reminderOut({ field: "", days: 2 })).toBeNull();
    expect(reminderOut({ field: DUE_DATE, days: 0 })).toBeNull();
  });
  it("keeps calendar-day rules as before (no workdays key)", () => {
    expect(JSON.stringify(reminderOut({ field: "kasko_end", days: 7 }))).toBe('{"field":"kasko_end","days":7}');
    expect(reminderOut({ field: "kasko_end", days: 7, workdays: false })).toEqual({ field: "kasko_end", days: 7 });
  });
  it("sends working days in the server's key order", () => {
    expect(JSON.stringify(reminderOut({ field: DUE_DATE, days: 2, workdays: true }))).toBe('{"field":"due_date","days":2,"workdays":true}');
  });
  it("never sends a status field with a due date rule", () => {
    expect(reminderOut({ field: DUE_DATE, days: 2, workdays: true, status_field: "st", pending: "a", done: "b" }))
      .toEqual({ field: DUE_DATE, days: 2, workdays: true });
  });
  it("keeps a complete status field and renewal on a date field", () => {
    expect(reminderOut({ field: "end", days: 7, workdays: true, status_field: "st", pending: "a", done: "b", renew_from: "start" }))
      .toEqual({ field: "end", days: 7, workdays: true, status_field: "st", pending: "a", done: "b", renew_from: "start", renew_clear: [] });
    expect(reminderOut({ field: "end", days: 7, status_field: "st", pending: "a", done: "a" })).toEqual({ field: "end", days: 7 });
  });
});
