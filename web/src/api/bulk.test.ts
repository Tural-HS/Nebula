import { afterEach, describe, expect, it, vi } from "vitest";

import { terr } from "../i18n-errors";
import { BulkFailedError, bulkErrors, bulkItemText, postBulk } from "./bulk";

afterEach(() => { vi.unstubAllGlobals(); });

describe("bulk client", () => {
  it("shows a failed item in the person's language, not the server's English", () => {
    const pending = bulkItemText({ number: 7, code: "approval_pending", message: "this item is waiting for approval; cancel the request before deleting it" });
    expect(pending).toBe(terr.codes.approval_pending);
    expect(pending).not.toContain("cancel the request before deleting");
    expect(bulkItemText({ number: 2, code: "version_conflict", message: "stale" })).toBe(terr.codes.version_conflict);
    // A validation error keeps the server's detail: only it knows the value it refused.
    expect(bulkItemText({ number: 3, code: "validation_failed", message: "due_date: must be a date", field: "due_date" })).toContain("due_date: must be a date");
  });

  it("reads per-item errors defensively", () => {
    expect(bulkErrors({ error: { items: [{ number: 3, code: "version_conflict", message: "stale" }, { number: "x" }, null] } })).toEqual([
      { number: 3, code: "version_conflict", message: "stale" },
    ]);
    expect(bulkErrors(null)).toEqual([]);
    expect(bulkErrors({ error: { items: "nope" } })).toEqual([]);
  });

  it("sends number and version only, and surfaces a rolled-back change", async () => {
    const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(() =>
      Promise.resolve(
        new Response(JSON.stringify({ error: { code: "bulk_failed", message: "bulk change failed", items: [{ number: 2, code: "version_conflict", message: "stale" }] } }), {
          status: 409,
          headers: { "Content-Type": "application/json" },
        }),
      ),
    );
    vi.stubGlobal("fetch", fetchMock);
    const err = await postBulk("acme", "QA", [{ number: 2, version: 4 }], { status_id: "s1" }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(BulkFailedError);
    expect((err as BulkFailedError).isConflict).toBe(true);
    expect((err as BulkFailedError).items).toEqual([{ number: 2, code: "version_conflict", message: "stale" }]);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/workspaces/acme/projects/QA/items/bulk");
    expect(JSON.parse(init?.body as string)).toEqual({ items: [{ number: 2, version: 4 }], status_id: "s1" });
  });
});

describe("refreshAfterRules (ADR-0147)", () => {
  it("reads the lists and the item again after the rules have had time to run", async () => {
    const { QueryClient } = await import("@tanstack/react-query");
    const { RULE_REFRESH_MS, keys: k, refreshAfterRules: refresh } = await import("./hooks");
    vi.useFakeTimers();
    try {
      const qc = new QueryClient();
      const spy = vi.spyOn(qc, "invalidateQueries").mockResolvedValue();
      refresh(qc, "fintez", "MAH", 1);
      expect(spy).not.toHaveBeenCalled();
      vi.advanceTimersByTime(RULE_REFRESH_MS.at(-1) ?? 0);
      expect(spy).toHaveBeenCalledTimes(RULE_REFRESH_MS.length * 2);
      expect(spy).toHaveBeenCalledWith({ queryKey: k.items("fintez", "MAH") });
      expect(spy).toHaveBeenCalledWith({ queryKey: k.item("fintez", "MAH", 1) });
    } finally {
      vi.useRealTimers();
    }
  });
});
