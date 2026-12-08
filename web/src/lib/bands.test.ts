import { describe, expect, it } from "vitest";

import type { FieldDefinition } from "../api/types";
import { bandOf } from "./bands";

const risk = (bands?: [number, number]): FieldDefinition => ({
  id: "f", key: "risk", name: "Risk", type: "formula", archived: false,
  options: { formula: { expression: "@link_overdue", result_type: "number", refs: ["@link_overdue"], ...(bands ? { bands } : {}) } },
});

describe("bandOf", () => {
  it("grades days late: green up to 3, yellow up to 15, red above", () => {
    const def = risk([3, 15]);
    expect([0, 3, 4, 15, 16, 400].map((d) => bandOf(def, d))).toEqual(["ok", "ok", "warn", "warn", "risk", "risk"]);
  });

  it("is null without bands, for an empty value, an error or another field type", () => {
    expect(bandOf(risk(), 20)).toBeNull();
    expect(bandOf(risk([3, 15]), null)).toBeNull();
    expect(bandOf(risk([3, 15]), undefined)).toBeNull();
    expect(bandOf(risk([3, 15]), { error: "overflow" })).toBeNull();
    expect(bandOf({ id: "n", key: "n", name: "N", type: "number", archived: false, options: {} }, 20)).toBeNull();
  });
});
