import { describe, expect, it } from "vitest";

import type { RequestStatsRow } from "../api/requestStats";
import { formatPct, periodRange, sortRows } from "./requestStats";

const row = (name: string, patch: Partial<RequestStatsRow> = {}): RequestStatsRow => ({
  user_id: name, display_name: name, received: 0, resolved: 0, open: 0, overdue_now: 0, on_time: 0, late: 0, excused: 0,
  reopened: 0, on_time_pct: null, response_median: null, response_avg: null, resolution_median: null, resolution_avg: null,
  paused_minutes: 0, pauses: 0, response_in_norm: 0, response_measured: 0, response_pct: null, quality_pct: null, score: null, ...patch,
});

describe("request stats helpers", () => {
  it("finds the week (Monday first) and the month of a day", () => {
    expect(periodRange("week", "2026-12-15")).toEqual({ from: "2026-12-14", to: "2026-12-20" }); // Tuesday
    expect(periodRange("week", "2026-12-20")).toEqual({ from: "2026-12-14", to: "2026-12-20" }); // Sunday
    expect(periodRange("week", "2027-01-01")).toEqual({ from: "2026-12-28", to: "2027-01-03" });
    expect(periodRange("month", "2026-02-10")).toEqual({ from: "2026-02-01", to: "2026-02-28" });
    expect(periodRange("month", "2026-12-15")).toEqual({ from: "2026-12-01", to: "2026-12-31" });
  });

  it("sorts with empty values last in both directions", () => {
    const rows = [row("Bəxtiyar", { on_time_pct: 50 }), row("Aygün"), row("Cavid", { on_time_pct: 90 })];
    expect(sortRows(rows, "on_time_pct", "desc").map((r) => r.display_name)).toEqual(["Cavid", "Bəxtiyar", "Aygün"]);
    expect(sortRows(rows, "on_time_pct", "asc").map((r) => r.display_name)).toEqual(["Bəxtiyar", "Cavid", "Aygün"]);
    expect(sortRows(rows, "display_name", "asc").map((r) => r.display_name)).toEqual(["Aygün", "Bəxtiyar", "Cavid"]);
  });

  it("formats a percentage", () => {
    expect(formatPct(null, "az")).toBe("—");
    expect(formatPct(66.666, "en")).toBe("66.7 %");
    expect(formatPct(100, "az")).toBe("100 %");
  });
});
