import { describe, expect, it } from "vitest";
import { periodLabel, yearOf } from "./periods";

describe("periodLabel", () => {
  it("shows the years of the period", () => {
    expect(periodLabel({ start: "2025-12-04", end: "2026-12-04" })).toBe("2025–2026");
    expect(periodLabel({ start: "2026-01-31", end: "2026-07-31" })).toBe("2026");
    expect(periodLabel({ start: null, end: "2027-05-12" })).toBe("2027");
    expect(periodLabel({ start: null, end: null })).toBe("—");
  });
});

describe("yearOf (ADR-0077)", () => {
  it("defaults to the main table, or to year 1 with a column map", () => {
    expect(yearOf(null, false)).toBe(0);
    expect(yearOf(null, true)).toBe(1);
    expect(yearOf("2", true)).toBe(2);
    expect(yearOf("x", true)).toBe(1);
    expect(yearOf("-1", false)).toBe(0);
  });
});
