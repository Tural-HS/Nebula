import { describe, expect, it } from "vitest";

import { DEFAULT_GRACE_DAYS, MAX_GRACE_DAYS, graceOut } from "./grace";

describe("graceOut (ADR-0120)", () => {
  it("saves an empty input as the default (null)", () => {
    expect(graceOut("")).toBeNull();
    expect(graceOut("  ")).toBeNull();
    expect(DEFAULT_GRACE_DAYS).toBe(3);
  });
  it("accepts whole days 0..max, including 0 (no grace)", () => {
    expect(graceOut("0")).toBe(0);
    expect(graceOut(" 3 ")).toBe(3);
    expect(graceOut(String(MAX_GRACE_DAYS))).toBe(MAX_GRACE_DAYS);
  });
  it("rejects what the server would reject", () => {
    expect(graceOut("61")).toBeUndefined();
    expect(graceOut("-1")).toBeUndefined();
    expect(graceOut("2.5")).toBeUndefined();
    expect(graceOut("abc")).toBeUndefined();
    expect(graceOut("100")).toBeUndefined();
  });
});
