import { describe, expect, it } from "vitest";

import { formatWorkMinutes, formatZoned, fromZonedInput, toZonedInput } from "./zonedTime";

describe("zoned time", () => {
  it("shows an instant as Baku wall time", () => {
    expect(toZonedInput("2026-12-16T06:00:00Z", "Asia/Baku")).toBe("2026-12-16T10:00");
    expect(formatZoned("2026-12-16T06:00:00Z", "Asia/Baku", "az")).toBe("16 dek 2026, 10:00");
    expect(formatZoned("2026-12-16T06:00:00Z", "Asia/Baku", "en")).toContain("10:00");
  });

  it("reads Baku wall time back as the same instant", () => {
    expect(fromZonedInput("2026-12-16T10:00", "Asia/Baku")).toBe("2026-12-16T06:00:00.000Z");
    expect(fromZonedInput(toZonedInput("2027-03-01T13:37:00Z", "Asia/Baku"), "Asia/Baku")).toBe("2027-03-01T13:37:00.000Z");
  });

  it("handles a zone with daylight saving time", () => {
    // Berlin is UTC+2 in summer, UTC+1 in winter.
    expect(fromZonedInput("2026-07-01T12:00", "Europe/Berlin")).toBe("2026-07-01T10:00:00.000Z");
    expect(fromZonedInput("2026-12-01T12:00", "Europe/Berlin")).toBe("2026-12-01T11:00:00.000Z");
  });

  it("falls back to UTC and rejects junk", () => {
    expect(toZonedInput("2026-12-16T06:00:00Z", "Not/AZone")).toBe("2026-12-16T06:00");
    expect(fromZonedInput("16.12.2026 10:00", "Asia/Baku")).toBeNull();
    expect(toZonedInput("nope", "Asia/Baku")).toBe("");
  });

  it("formats working minutes as h:mm", () => {
    expect(formatWorkMinutes(0)).toBe("0:00");
    expect(formatWorkMinutes(125)).toBe("2:05");
    expect(formatWorkMinutes(600)).toBe("10:00");
  });
});
