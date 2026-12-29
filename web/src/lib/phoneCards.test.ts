import { describe, expect, it } from "vitest";

import type { FieldDefinition, FieldValue, Item, StatusCategory } from "../api/types";
import { callHref, cardColumns, payGroups, paymentOf, payTotals, type PayFields } from "./phoneCards";

const TODAY = "2026-12-29";
const F: PayFields = { plan: "monthly", remaining: "balance", paid: "paid" };

const item = (n: number, due: string | null, fields: Record<string, FieldValue>, category: StatusCategory = "todo"): Item => ({
  id: String(n), key: `QA-${String(n)}`, number: n, project_id: "p", type: { id: "t", key: "task", name: "Task" },
  status: { id: "s", name: "Görüləcək", category }, title: `Müştəri ${String(n)}`, description: null,
  assignee_id: null, reporter_id: null, fields, due_date: due, overdue: due !== null && due < TODAY && category === "todo",
  version: 1, created_at: "", updated_at: "",
});

const def = (key: string, name: string, type: FieldDefinition["type"]): FieldDefinition => ({ id: key, key, name, type, archived: false, options: {} });

describe("payment percent (ADR-0153)", () => {
  it("is the share of the month that is in", () => {
    expect(paymentOf(item(1, TODAY, { monthly: 530, balance: 265 }), F)).toMatchObject({ percent: 50, remaining: 265, paid: false });
    expect(paymentOf(item(1, TODAY, { monthly: 530, balance: 530 }), F).percent).toBe(0);
  });
  it("is 100 only when nothing is owed", () => {
    expect(paymentOf(item(1, TODAY, { monthly: 1000, balance: 1 }), F).percent).toBe(99);
    expect(paymentOf(item(1, TODAY, { monthly: 530, balance: 0 }), F).percent).toBe(100);
    // A tick clears the balance a moment later: the card does not wait for it.
    expect(paymentOf(item(1, TODAY, { monthly: 530, balance: 530, paid: true }), F)).toMatchObject({ percent: 100, remaining: 0 });
  });
  it("treats an empty balance of an unpaid item as all due", () => {
    expect(paymentOf(item(1, TODAY, { monthly: 530 }), F)).toMatchObject({ percent: 0, remaining: 530 });
  });
  it("stays within 0-100 with odd amounts", () => {
    expect(paymentOf(item(1, TODAY, { monthly: 100, balance: 250 }), F).percent).toBe(0);
    expect(paymentOf(item(1, TODAY, { balance: 250 }), F).percent).toBe(0);
  });
  it("without a paid checkbox a done item is paid", () => {
    expect(paymentOf(item(1, TODAY, { monthly: 5, balance: 5 }, "done"), { ...F, paid: null }).paid).toBe(true);
  });
});

describe("urgency groups", () => {
  const list = [
    item(1, "2026-12-27", { monthly: 100, balance: 100 }), // 2 days late
    item(2, "2026-10-09", { monthly: 100, balance: 50 }), // 81 days late
    item(3, TODAY, { monthly: 100, balance: 100 }),
    item(4, "2027-01-04", { monthly: 100, balance: 100 }), // the 7th day
    item(5, "2027-01-05", { monthly: 100, balance: 100 }),
    item(6, null, { monthly: 100, balance: 100 }),
    item(7, "2026-12-10", { monthly: 100, balance: null, paid: true }),
    item(8, "2026-12-10", { monthly: 100, balance: 100 }, "canceled"),
  ];
  const groups = payGroups(list, F, TODAY);

  it("puts the longest late first and drops empty groups", () => {
    expect(groups.map((g) => [g.group, g.cards.map((c) => c.item.number)])).toEqual([
      ["late", [2, 1]], ["week", [3, 4]], ["later", [5, 6]], ["paid", [7]], ["closed", [8]],
    ]);
    expect(payGroups([], F, TODAY)).toEqual([]);
    expect(groups[0]?.cards.map((c) => c.level)).toEqual([3, 1]);
  });
  it("a paid card is never late, even with a past date", () => {
    expect(groups.find((g) => g.group === "paid")?.cards[0]?.level).toBe(0);
  });
  it("the groups add up to the total, closed ones aside", () => {
    const sum = payTotals(groups);
    expect(sum).toMatchObject({ plan: 700, remaining: 550, collected: 150, count: 7, percent: 21 });
    expect(groups.filter((g) => g.group !== "closed").reduce((n, g) => n + g.remaining, 0)).toBe(sum.remaining);
  });
});

describe("plain cards", () => {
  const fields = new Map([
    def("phone", "Telefon", "text"), def("car", "Marka", "text"), def("ok", "Portal", "boolean"), def("nv", "NV", "text"),
    def("a", "A", "number"), def("b", "B", "number"), def("c", "C", "number"),
  ].map((f) => [f.key, f]));
  const it1 = item(1, "2027-01-05", { phone: "0515614145", car: "Kia", ok: true, nv: "", a: 0, b: 2, c: 3 });
  const cols = ["key", "title", "field.phone", "field.car", "field.ok", "field.nv", "due_date", "field.a", "field.b", "field.c"];

  it("takes the view's first filled one-line columns", () => {
    expect(cardColumns(it1, [], cols, fields)).toEqual(["field.car", "due_date", "field.a", "field.b"]);
  });
  it("prefers the project's chosen fields, in their order", () => {
    expect(cardColumns(it1, ["c", "car", "nv", "gone"], cols, fields)).toEqual(["field.c", "field.car"]);
  });
  it("finds a number to call", () => {
    expect(callHref(it1, fields)).toBe("tel:+994515614145");
    expect(callHref(item(2, null, { phone: "yoxdur" }), fields)).toBeNull();
  });
});
