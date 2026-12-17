// The deleted archive of a project (ADR-0132): admins list soft-deleted
// items and restore them one by one.
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";

import { api, path } from "./client";
import type { Item, Status } from "./types";

export interface DeletedItem {
  number: number;
  key: string;
  title: string;
  type: { id: string; key: string; name: string };
  status: Status;
  deleted_at: string;
  deleted_by_id: string | null;
  deleted_by: string | null;
}

interface DeletedPage {
  items: DeletedItem[];
  next: string;
}

export const deletedKey = (ws: string, project: string) => ["ws", ws, "p", project, "deleted"] as const;

export const useDeletedItems = (ws: string, project: string, enabled: boolean) =>
  useInfiniteQuery({
    queryKey: deletedKey(ws, project),
    queryFn: ({ pageParam }) =>
      api<DeletedPage>("GET", path`/workspaces/${ws}/projects/${project}/items/deleted` + (pageParam ? `?after=${encodeURIComponent(pageParam)}` : "")),
    initialPageParam: "",
    getNextPageParam: (last) => last.next || undefined,
    enabled,
  });

/**
 * An admin brings a cancelled item of a strict project back (ADR-0140): its
 * register entries and numbers too, so every project's lists refresh.
 */
export function useRestoreCancelled(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (n: number) => api<Item>("POST", path`/workspaces/${ws}/projects/${project}/items/${n}/restore-cancelled`),
    onSettled: () => qc.invalidateQueries({ queryKey: ["ws", ws] }),
  });
}

export function useRestoreItem(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (n: number) => api<Item>("POST", path`/workspaces/${ws}/projects/${project}/items/${n}/restore`),
    // The item is back in every list, count and total of the project.
    onSettled: () => qc.invalidateQueries({ queryKey: ["ws", ws, "p", project] }),
  });
}
