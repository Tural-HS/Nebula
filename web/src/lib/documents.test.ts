import { describe, expect, it } from "vitest";

import { itemKeyHref, splitKey } from "../api/documents";
import { addMonths, missingText, nextDay, paperDate } from "./documents";

describe("documents helpers", () => {
  it("formats dates as on paper", () => {
    expect(paperDate("2026-12-08")).toBe("08.12.2026");
    expect(paperDate(null)).toBe("");
    expect(paperDate("soon")).toBe("");
  });
  it("names missing values by their field names", () => {
    const names = new Map([["dl_number", "Sürücülük vəsiqəsi №"]]);
    expect(missingText({ code: "missing_values", message: "x", missing: ["field.dl_number", "title"] }, names)).toContain("Sürücülük vəsiqəsi №, title");
    expect(missingText({ code: "quota_exceeded", message: "full" }, names)).toBe("full");
  });
  it("splits item keys and builds hrefs", () => {
    expect(splitKey("ETB-12")).toEqual({ project: "ETB", number: 12 });
    expect(splitKey("etb-12")).toBeNull();
    expect(itemKeyHref("fin tez", "ETB-3")).toBe("/w/fin%20tez/p/ETB?item=3");
  });
  it("adds months like the server, clamping to the month's end (ADR-0134)", () => {
    expect(addMonths("2026-12-05", 1)).toBe("2027-01-05");
    expect(addMonths("2026-12-05", 3)).toBe("2027-03-05");
    expect(addMonths("2027-01-31", 1)).toBe("2027-02-28");
    expect(addMonths("2028-01-31", 1)).toBe("2028-02-29");
    expect(addMonths("2026-12-05", 12)).toBe("2027-12-05");
    expect(nextDay("2026-12-31")).toBe("2027-01-01");
  });
});
