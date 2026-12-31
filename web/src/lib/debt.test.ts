import { describe, expect, it } from "vitest";

import type { Item } from "../api/types";
import { nextDues } from "./calendar";
import { debtOf, type DebtFields } from "./debt";

// Synthetic data only.
const cycle = { enabled: true, due_day_field: "pay_day", due_start_field: null, paid_field: "paid", include_closed: true };
const rule: DebtFields = { plan: "monthly", remaining: "balance", cycle };
const item = (due: string, fields: Item["fields"], over: object = {}) => ({
  id: "i1", key: "PAY-1", number: 1, title: "Ada Synthetic", due_date: due, overdue: true, passive: false,
  status: { id: "s", name: "Late", category: "in_progress" }, fields: { pay_day: "2031-01-05", monthly: 600, ...fields }, ...over,
}) as unknown as Item;

describe("debtOf (ADR-0157)", () => {
  it("adds a monthly payment for every payment day that passed", () => {
    const late = item("2031-10-05", { balance: 600 });
    expect(debtOf(late, rule, "2031-11-04")).toEqual({ total: 600, months: [{ day: "2031-10-05", amount: 600, partly: false }] });
    expect(debtOf(late, rule, "2031-11-05")?.total).toBe(1200);
    expect(debtOf(late, rule, "2032-01-31")?.months.map((m) => m.day)).toEqual(["2031-10-05", "2031-11-05", "2031-12-05", "2032-01-05"]);
  });
  it("counts only the rest of a partly paid first month, and a whole one when the balance is empty", () => {
    expect(debtOf(item("2031-10-05", { balance: 250 }), rule, "2031-11-10")).toEqual({
      total: 850, months: [{ day: "2031-10-05", amount: 250, partly: true }, { day: "2031-11-05", amount: 600, partly: false }],
    });
    expect(debtOf(item("2031-10-05", {}), rule, "2031-10-10")?.total).toBe(600);
  });
  it("keeps cents exact and clamps the day to the month", () => {
    const d = debtOf(item("2031-01-31", { pay_day: "2031-01-31", monthly: 0.1, balance: 0.2 }), rule, "2031-02-28");
    expect(d).toEqual({ total: 0.3, months: [{ day: "2031-01-31", amount: 0.2, partly: false }, { day: "2031-02-28", amount: 0.1, partly: false }] });
  });
  it("is nothing for a paid or not yet late item, or without the cycle", () => {
    expect(debtOf(item("2031-10-05", { paid: true }), rule, "2031-11-10")).toBeNull();
    expect(debtOf(item("2031-10-05", {}, { overdue: false }), rule, "2031-10-01")).toBeNull();
    expect(debtOf(item("2031-10-05", {}), null, "2031-11-10")).toBeNull();
    expect(debtOf(item("2031-10-05", {}), { ...rule, cycle: { ...cycle, enabled: false } }, "2031-11-10")).toBeNull();
  });
  it("adds no month after the lease closed", () => {
    const ended = { ...rule, cycle: { ...cycle, ended: [{ number: 1, on: "2031-11-20" }] } };
    expect(debtOf(item("2031-10-05", { balance: 600 }), ended, "2032-02-10")?.months.map((m) => m.day)).toEqual(["2031-10-05", "2031-11-05"]);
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
