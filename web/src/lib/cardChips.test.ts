import { describe, expect, it } from "vitest";

import type { FieldDefinition, Item } from "../api/types";
import { cardChips, cardFields } from "./cardChips";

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
