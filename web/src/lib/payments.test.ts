import { describe, expect, it } from "vitest";

import { revertSummary } from "./payments";

describe("revertSummary (ADR-0135)", () => {
  it("says what came back, what was cancelled and what was left", () => {
    expect(revertSummary("MAH-7", { restored: ["RSK-2"], cancelled_documents: ["ETB-4", "ETB-5"], skipped: [] }))
      .toBe("MAH-7: ödəniş geri alındı · bərpa edildi: RSK-2; ləğv edildi: ETB-4, ETB-5");
    expect(revertSummary("MAH-7", { restored: [], cancelled_documents: [], skipped: [{ key: "RSK-3", reason: "replaced", by: "RSK-5" }] }))
      .toBe("MAH-7: ödəniş geri alındı · toxunulmadı: RSK-3");
    expect(revertSummary("MAH-7", { restored: [], cancelled_documents: [], skipped: [] })).toBe("MAH-7: ödəniş geri alındı");
  });
});
