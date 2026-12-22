import { describe, expect, it } from "vitest";

import type { FieldDefinition, Item } from "../api/types";
import { BADGE_COLOR, cardChips, cardFields } from "./cardChips";

const def = (key: string, type: FieldDefinition["type"], archived = false): FieldDefinition => ({
  id: key, key, name: key, type, archived,
  options: { choices: [{ id: "a", label: "Reels", color: "#e11d48" }, { id: "b", label: "Story", color: null }] },
});

describe("cardFields", () => {
  it("keeps live select fields among the columns, in order", () => {
    const fields = new Map([
      ["format", def("format", "select")],
      ["platforms", def("platforms", "multi_select")],
      ["note", def("note", "text")],
      ["old", def("old", "select", true)],
    ]);
    const got = cardFields(["title", "field.platforms", "field.note", "field.old", "field.format", "field.gone"], fields);
    expect(got.map((f) => f.key)).toEqual(["platforms", "format"]);
  });
});

describe("canShowOnCard", () => {
  it("leaves out a select with a single choice", () => {
    const branch: FieldDefinition = { ...def("branch", "select"), options: { choices: [{ id: "a", label: "Main", color: null }] } };
    expect(cardFields(["field.branch", "field.format"], new Map([["branch", branch], ["format", def("format", "select")]])).map((f) => f.key)).toEqual(["format"]);
  });
});

describe("cardChips", () => {
  it("turns select and multi-select values into chips, skipping unknown ids", () => {
    const item = { fields: { format: "a", platforms: ["b", "zzz", "a"], empty: null } } as unknown as Item;
    const chips = cardChips(item, [def("format", "select"), def("platforms", "multi_select"), def("empty", "select")]);
    expect(chips).toEqual([
      { key: "format:a", label: "Reels", color: "#e11d48" },
      { key: "platforms:b", label: "Story", color: null },
      { key: "platforms:a", label: "Reels", color: "#e11d48" },
    ]);
  });
});

describe("card badges (ADR-0105)", () => {
  const paid: FieldDefinition = { id: "paid", key: "paid", name: "Ödədi", type: "boolean", archived: false, options: { card_badge: true } };
  const portal: FieldDefinition = { id: "portal", key: "portal", name: "Portal", type: "boolean", archived: false, options: {} };
  const item = (fields: Record<string, unknown>, due: string | null, ticked?: Record<string, string>) =>
    ({ fields, due_date: due, ...(ticked ? { ticked_on: ticked } : {}) }) as unknown as Item;

  it("lists badge booleans among the card fields, not other booleans", () => {
    const fields = new Map([["paid", paid], ["portal", portal], ["format", def("format", "select")]]);
    expect(cardFields(["field.portal", "field.format", "field.paid"], fields).map((f) => f.key)).toEqual(["format", "paid"]);
  });

  it("puts a ticked badge first, before the select chips", () => {
    const chips = cardChips(item({ format: "a", paid: true }, "2026-12-14", { paid: "2026-12-07" }), [def("format", "select"), paid]);
    expect(chips.map((c) => c.key)).toEqual(["paid", "format:a"]);
    expect(chips[0]).toMatchObject({ label: "Ödədi", badge: true, color: BADGE_COLOR });
  });

  it("dates the badge against the due date", () => {
    const title = (due: string | null, on: string) => cardChips(item({ paid: true }, due, { paid: on }), [paid])[0]?.title;
    expect(title("2026-12-14", "2026-12-07")).toBe("Ödədi: 7 dek 2026 · 7 gün tez");
    expect(title("2026-12-07", "2026-12-07")).toBe("Ödədi: 7 dek 2026 · vaxtında");
    expect(title("2026-12-05", "2026-12-07")).toBe("Ödədi: 7 dek 2026 · 2 gün gec");
    expect(title(null, "2026-12-07")).toBe("Ödədi: 7 dek 2026");
  });

  it("has no hover text when the day is unknown", () => {
    const [chip] = cardChips(item({ paid: true }, "2026-12-14"), [paid]);
    expect(chip?.title).toBeUndefined();
  });

  it("shows nothing for an unticked badge or a boolean that is not a badge", () => {
    expect(cardChips(item({ paid: false }, "2026-12-14", { paid: "2026-12-07" }), [paid])).toEqual([]);
    expect(cardChips(item({ paid: null }, "2026-12-14"), [paid])).toEqual([]);
    expect(cardChips(item({ portal: true }, "2026-12-14", { portal: "2026-12-07" }), [portal])).toEqual([]);
  });
});
