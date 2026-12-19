// Strict "Sil" for several items (ADR-0123): which items are offered, and
// one request per item where a refused one does not stop the rest.
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "../api/client";
import type { Item, ItemType, Status } from "../api/types";
import { removeEach, removeTarget } from "./strictRemove";

const open: Status = { id: "s-open", name: "Hazırlanır", category: "todo" };
const gone: Status = { id: "s-gone", name: "Silindi", category: "canceled" };
const types = [{ id: "t1", key: "doc", name: "Sənəd", icon: null, workflow_id: "w", statuses: [open, gone], fields: [], card_only: false }] as ItemType[];

const item = (n: number, over: Partial<Item> = {}): Item => ({
  id: `i${String(n)}`, key: `ETB-${String(n)}`, number: n, project_id: "p", type: { id: "t1", key: "doc", name: "Sənəd" },
  status: open, title: `Sənəd ${String(n)}`, description: null, assignee_id: null, reporter_id: null, fields: {}, due_date: null,
  overdue: false, version: n, created_at: "2026-12-14T08:00:00Z", updated_at: "2026-12-14T08:00:00Z", ...over,
});

describe("removeTarget", () => {
  it("offers the cancelled status for an item created today in the workspace's time zone", () => {
    expect(removeTarget(item(1), types, "Asia/Baku", "2026-12-14")).toBe(gone);
  });
  it("offers nothing for an older item, a removed one, or a type without a cancelled status", () => {
    expect(removeTarget(item(1, { created_at: "2026-12-13T08:00:00Z" }), types, "Asia/Baku", "2026-12-14")).toBeUndefined();
    expect(removeTarget(item(1, { status: gone }), types, "Asia/Baku", "2026-12-14")).toBeUndefined();
    expect(removeTarget(item(1, { type: { id: "t2", key: "x", name: "X" } }), types, "Asia/Baku", "2026-12-14")).toBeUndefined();
  });
  it("uses the workspace day, not UTC: 22:00 UTC on the 13th is the 14th in Baku", () => {
    expect(removeTarget(item(1, { created_at: "2026-12-13T22:00:00Z" }), types, "Asia/Baku", "2026-12-14")).toBe(gone);
  });
});

describe("removeEach", () => {
  it("sends one request per offered item, in order, and lists what was refused", async () => {
    const items = [item(1), item(2), item(3, { created_at: "2026-12-01T08:00:00Z" }), item(4)];
    const target = (it: Item) => removeTarget(it, types, "Asia/Baku", "2026-12-14");
    const refused = new ApiError(409, "cancel_window", "Qeydi yalnız yaradıldığı gün ləğv etmək olar.");
    const patch = vi.fn((it: Item, statusId: string) => {
      expect(statusId).toBe("s-gone");
      return it.number === 2 ? Promise.reject(refused) : Promise.resolve(it);
    });
    const progress: number[] = [];
    const res = await removeEach(items, target, patch, (n) => { progress.push(n); });
    expect(patch.mock.calls.map(([it]) => it.number)).toEqual([1, 2, 4]); // 3 is not offered
    expect(res.removed.map((it) => it.key)).toEqual(["ETB-1", "ETB-4"]);
    expect(res.failed).toEqual([{ item: items[1], error: refused }]);
    expect(progress).toEqual([1, 2, 3, 4]);
  });

  it("waits out a short 429 and sends the item again", async () => {
    vi.useFakeTimers();
    try {
      let calls = 0;
      const patch = vi.fn(() => (++calls === 1 ? Promise.reject(new ApiError(429, "rate_limited", "", undefined, 1)) : Promise.resolve({})));
      const run = removeEach([item(1)], () => gone, patch);
      await vi.advanceTimersByTimeAsync(1000);
      const res = await run;
      expect(patch).toHaveBeenCalledTimes(2);
      expect(res.removed).toHaveLength(1);
      expect(res.failed).toHaveLength(0);
    } finally {
      vi.useRealTimers();
    }
  });
  it("removes numbered documents from the last one (ADR-0146)", async () => {
    const items = [item(5, { doc_number: "106" }), item(7, { doc_number: "108" }), item(6, { doc_number: "107" })];
    const order: string[] = [];
    const patch = vi.fn((it: Item) => {
      order.push(it.doc_number ?? "");
      return Promise.resolve(it);
    });
    await removeEach(items, () => gone, patch);
    expect(order).toEqual(["108", "107", "106"]);
  });
});
