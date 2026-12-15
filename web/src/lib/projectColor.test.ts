import { describe, expect, it } from "vitest";

import { PROJECT_COLORS, projectColor } from "./projectColor";

describe("projectColor", () => {
  it("is stable for a key", () => {
    expect(projectColor("REY")).toBe(projectColor("REY"));
  });

  it("spreads the usual project keys over different colours", () => {
    const keys = ["REY", "MAH", "RSK", "ETB", "RST"];
    const used = new Set(
      keys.map((k) => PROJECT_COLORS.indexOf(projectColor(k))),
    );
    expect(used.size).toBeGreaterThanOrEqual(4);
    expect([...used].every((i) => i >= 0)).toBe(true);
  });
});
