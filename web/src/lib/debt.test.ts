import { describe, expect, it } from "vitest";

import type { Item } from "../api/types";
import { nextDues } from "./calendar";
import { beyondBalance, debtOf, type Debt, type DebtFields } from "./debt";

// Synthetic data only.
const cycle = { enabled: true, due_day_field: "pay_day", due_start_field: null, paid_field: "paid", include_closed: true };
const rule: DebtFields = { remaining: "balance", paid: "paid" };
const item = (due: string, fields: Item["fields"], over: object = {}) => ({
  id: "i1", key: "PAY-1", number: 1, title: "Ada Synthetic", due_date: due, overdue: true, passive: false,
  status: { id: "s", name: "Late", category: "in_progress" }, fields: { pay_day: "2031-01-05", monthly: 600, ...fields }, ...over,
}) as unknown as Item;

describe("debtOf (ADR-0159)", () => {
  const debt: Debt = { total: 1265, months: [
    { day: "2031-10-05", amount: 65, partly: true, closed: true }, { day: "2031-11-05", amount: 600, partly: false, closed: true },
    { day: "2031-12-05", amount: 600, partly: false, closed: false },
  ] };
  const late = (fields: Item["fields"] = {}, over: object = {}) => item("2031-10-05", { balance: 600, ...fields }, { debt, ...over });
  it("is the server's sum, and nothing once paid or no longer late", () => {
    expect(debtOf(late(), rule)).toEqual(debt);
    expect(debtOf(late({ paid: true }), rule)).toBeNull();
    expect(debtOf(late({}, { overdue: false }), rule)).toBeNull();
    expect(debtOf(late({}, { debt: undefined }), rule)).toBeNull();
    expect(debtOf(late(), null)).toBeNull();
  });
  it("stands beside the balance only when other months are owed", () => {
    expect(beyondBalance(debt)).toBe(true);
    expect(beyondBalance({ total: 65, months: debt.months.slice(0, 1) })).toBe(true);
    expect(beyondBalance({ total: 600, months: debt.months.slice(2) })).toBe(false);
  });
});

describe("nextDues of a closed lease (ADR-0157)", () => {
  const days = (it: Item, on?: string) => [...nextDues([it], { ...cycle, ...(on ? { ended: [{ number: 1, on }] } : {}) }, "2031-12-01", "2032-03-31", "2031-12-22").keys()];
  it("expects nothing after the day it closed", () => {
    const paid = item("2031-12-05", { paid: true }, { overdue: false, status: { id: "d", name: "Done", category: "done" } });
    expect(days(paid)).toEqual(["2032-01-05", "2032-02-05", "2032-03-05"]);
    expect(days(paid, "2031-12-16")).toEqual([]);
    // A lease with notice: still paid until the day it closes.
    expect(days(paid, "2032-02-05")).toEqual(["2032-01-05", "2032-02-05"]);
  });
});
