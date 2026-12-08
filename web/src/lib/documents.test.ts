import { describe, expect, it } from "vitest";

import { itemKeyHref, splitKey } from "../api/documents";
import { missingText, paperDate } from "./documents";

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
});
