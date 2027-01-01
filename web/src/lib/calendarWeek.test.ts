import { describe, expect, it } from "vitest";

import type { SnapshotRow } from "../api/cycle";
import type { Item } from "../api/types";
import { parseDay, weekTitle } from "./calendar";
import { closedEntries, liveEntry, sumEntries, weekEntries, weekOf } from "./calendarWeek";

// Synthetic data only.
const keys = { plan: "monthly", remaining: "balance", paid: "paid" };
const item = (fields: Item["fields"], extra: Partial<Item> = {}) => ({
  id: "i1", key: "PAY-1", number: 1, title: "Ada Synthetic", due_date: "2031-12-24", overdue: false, status: { id: "s", name: "Open", category: "todo" }, fields, ...extra,
}) as unknown as Item;
const row = (number: number, fields: SnapshotRow["fields"]): SnapshotRow => ({ number, title: `C${String(number)}`, status_id: "s", status_name: "Open", assignee_id: null, fields });

describe("the calendar's week (ADR-0161)", () => {
  it("is Monday to Sunday, also over a year's end", () => {
    expect(weekOf("2027-01-01")).toEqual(["2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02", "2027-01-03"]);
    expect(weekTitle("2026-12-28", "2027-01-03")).toMatch(/^28 .* 2026 – 3 .* 2027$/);
    expect(weekTitle("2026-12-21", "2026-12-27")).toMatch(/^21–27 .* 2026$/);
  });
  it("takes only real days from the URL", () => {
    expect(parseDay("2026-12-24")).toBe("2026-12-24");
    for (const bad of [null, "", "2026-02-30", "2026-13-01", "24.12.2026"]) expect(parseDay(bad)).toBeNull();
  });

  it("tells paid, partly paid, late and expected payments apart", () => {
    const at = (f: Item["fields"], today: string) => liveEntry(item(f), "2031-12-24", keys, today);
    expect(at({ monthly: 1100, balance: 1100, paid: true }, "2031-12-27")).toMatchObject({ state: "paid", paid: 1100, rest: 0, days: 0 });
    expect(at({ monthly: 1100, balance: 450 }, "2031-12-27")).toMatchObject({ state: "partly", paid: 650, rest: 450, days: 3 });
    expect(at({ monthly: 1100, balance: 1100 }, "2031-12-27")).toMatchObject({ state: "late", paid: 0, days: 3 });
    expect(at({ monthly: 1100, balance: 1100 }, "2031-12-24")).toMatchObject({ state: "expected", days: 0 });
    expect(at({ monthly: 1100 }, "2031-12-20")).toMatchObject({ rest: 1100 }); // no balance yet: nothing is paid
  });
  it("shows each month's own rest and the whole debt of a late item", () => {
    const debt = { total: 1980, months: [{ day: "2031-11-25", amount: 665, partly: true, closed: true }, { day: "2031-12-25", amount: 1315, partly: false, closed: false }] };
    const it1 = item({ monthly: 1315, balance: 1315 }, { overdue: true, debt });
    expect(liveEntry(it1, "2031-11-25", keys, "2031-12-27")).toMatchObject({ state: "partly", rest: 665, debt });
    expect(liveEntry(it1, "2031-12-25", keys, "2031-12-27")).toMatchObject({ state: "late", rest: 1315, debt });
    expect(liveEntry(it1, "2032-01-25", keys, "2031-12-27", true)).toMatchObject({ state: "expected", rest: 1315 });
  });
  it("is a plain entry without payments", () => {
    expect(liveEntry(item({}), "2031-12-24", null, "2031-12-27")).toMatchObject({ state: "none", status: "Open" });
  });

  it("reads a closed month from its snapshot, and only from it", () => {
    const cycle = { due_day_field: "pay_day", due_start_field: "loan", ended: [{ number: 4, on: "2031-11-10" }] };
    const rows = [
      row(1, { pay_day: "2031-01-24", monthly: 900, balance: 0, paid: true }),
      row(2, { loan: "2031-05-24", monthly: 700, balance: 700 }),
      row(3, { loan: "2031-11-24", monthly: 500, balance: 500 }), // starts this month: nothing due yet
      row(4, { pay_day: "2031-01-24", monthly: 500, balance: 500 }), // the lease closed before
      row(5, { monthly: 500 }), // no day
      row(6, { loan: "2031-11-24", monthly: 300, balance: 0, paid: true }), // starts this month, but has paid
    ];
    const nov = closedEntries(rows, "2031-11", "PAY", cycle, keys);
    expect([...nov.keys()]).toEqual(["2031-11-24"]);
    const dated = new Map([["2031-11-24", [item({ monthly: 700, balance: 700 }, { number: 2, overdue: true })]]]);
    const list = weekEntries(weekOf("2031-11-24"), { dated, next: new Map(), closed: new Map([["2031-11", nov]]), keys, today: "2031-12-27" }).get("2031-11-24") ?? [];
    expect(list.map((e) => [e.key, e.state])).toEqual([["PAY-2", "unpaid"], ["PAY-1", "paid"], ["PAY-6", "paid"]]);
    expect(sumEntries(list)).toEqual({ plan: 1900, paid: 1200, rest: 700 });
  });
});
