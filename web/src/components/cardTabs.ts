import { useDocumentInfo } from "../api/documents";
import { useComments } from "../api/hooks";

/** The tabs of the item panel on a phone (ADR-0155). */
export const CARD_TABS = ["info", "docs", "comments", "activity"] as const;
export type CardTab = (typeof CARD_TABS)[number];

/** How many documents and comments the tabs hold; undefined while unknown. */
export function useTabCounts(ws: string, project: string, n: number, files: number): Partial<Record<CardTab, string>> {
  const own = useDocumentInfo(ws, project, n).data;
  // A monthly report shows its lease's documents (ADR-0109).
  const sources = own?.sources ?? [];
  const src = sources.length === 1 ? sources[0] : undefined;
  const lease = useDocumentInfo(ws, src?.project ?? project, src?.number ?? n).data;
  const comments = useComments(ws, project, n).data?.pages[0];
  const docs = own && sources.length <= 1 && (!src || lease) ? own.issued.length + (src ? (lease?.issued.length ?? 0) : 0) + files : 0;
  const said = comments?.comments.length ?? 0;
  return {
    ...(docs > 0 && { docs: String(docs) }),
    ...(said > 0 && { comments: String(said) + (comments?.next_cursor ? "+" : "") }),
  };
}
