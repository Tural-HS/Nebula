// Removing items in a strict project (ADR-0110, ADR-0116, ADR-0123): the
// item moves to its type's hidden cancelled status ("Silindi"), only on the
// day it was created (workspace time zone). The server enforces every rule
// (409 cancel_window, cancel_final, cancel_document_first); the page only
// offers what it can, so a refused item says why instead of failing quietly.
import type { Item, ItemType, Status } from "../api/types";
import { retryRateLimited } from "../api/client";
import { todayIn } from "./calendar";

/** The cancelled status an item would move to, or undefined when the page does not offer removing it. */
export function removeTarget(it: Item, types: readonly ItemType[] | undefined, timezone: string | undefined, today: string): Status | undefined {
  if (it.status.category === "canceled") return undefined;
  if (todayIn(timezone, new Date(it.created_at)) !== today) return undefined;
  return types?.find((ty) => ty.id === it.type.id)?.statuses.find((st) => st.category === "canceled");
}

export interface RemoveFailure { item: Item; error: unknown }
export interface RemoveResult { removed: Item[]; failed: RemoveFailure[] }

/**
 * Removes each item with its own request (its own version check, status
 * change and audit event), one after another so a large selection stays
 * inside the per-user rate limit (ADR-0004): a short 429 waits and retries.
 * One refused item does not stop the rest; the result lists both sides.
 */
export async function removeEach(
  items: readonly Item[],
  target: (it: Item) => Status | undefined,
  patch: (it: Item, statusId: string) => Promise<unknown>,
  onProgress?: (done: number) => void,
): Promise<RemoveResult> {
  const result: RemoveResult = { removed: [], failed: [] };
  let done = 0;
  // Numbered documents go from the last one (ADR-0146): 108, 107, 106.
  const docNo = (it: Item) => {
    const n = Number((it.doc_number ?? "").replace(/\D/g, ""));
    return Number.isFinite(n) && n > 0 ? n : -1;
  };
  const ordered = [...items].sort((a, b) => docNo(b) - docNo(a));
  for (const it of ordered) {
    const to = target(it);
    if (to) {
      try {
        await retryRateLimited(() => patch(it, to.id));
        result.removed.push(it);
      } catch (error) {
        result.failed.push({ item: it, error });
      }
    }
    done++;
    onProgress?.(done);
  }
  return result;
}
