// Active / passive items (ADR-0131): make items passive or active again,
// with the linked items of other projects the person confirmed.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, ApiError, path } from "./client";
import { BulkFailedError, bulkErrors } from "./bulk";
import type { Item, Status } from "./types";

/** A linked item a state change offers to change too. */
export interface PassiveCandidate {
  key: string;
  number: number;
  project_key: string;
  project_name: string;
  title: string;
  status: Status;
  passive: boolean;
  version: number;
}

export interface PassiveResult {
  bulk_id: string;
  items: Item[];
  linked: Item[];
  changed: number;
  unchanged: number;
}

/** The linked items that making `numbers` passive (or active) would offer. */
export const usePassiveLinked = (ws: string, project: string, numbers: readonly number[], passive: boolean, enabled: boolean) =>
  useQuery({
    enabled: enabled && numbers.length > 0,
    queryKey: ["passive-linked", ws, project, passive, [...numbers].sort((a, b) => a - b)],
    queryFn: async () =>
      (await api<{ items: PassiveCandidate[] }>("POST", path`/workspaces/${ws}/projects/${project}/items/passive/linked`, { items: numbers, passive })).items,
    staleTime: 0,
    gcTime: 0,
  });

export async function postPassive(ws: string, project: string, targets: readonly Pick<Item, "number" | "version">[], passive: boolean,
  linked: readonly Pick<PassiveCandidate, "key" | "version">[]): Promise<PassiveResult> {
  // Keep the per-item list of a bulk_failed body, as postBulk does.
  let errorBody: unknown = null;
  const capture: typeof fetch = async (input, init) => {
    const res = await fetch(input, init);
    if (!res.ok) errorBody = await res.clone().json().catch(() => null);
    return res;
  };
  const body = {
    passive,
    items: targets.map((t) => ({ number: t.number, version: t.version })),
    ...(linked.length > 0 ? { linked: linked.map((l) => ({ key: l.key, version: l.version })) } : {}),
  };
  try {
    return await api<PassiveResult>("POST", path`/workspaces/${ws}/projects/${project}/items/passive`, body, capture);
  } catch (err) {
    if (err instanceof ApiError && err.code === "bulk_failed") throw new BulkFailedError(err, bulkErrors(errorBody));
    throw err;
  }
}

/** One state change. Every project's lists and items are refreshed: linked items live in other projects. */
export function useSetPassive(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ targets, passive, linked }: { targets: readonly Item[]; passive: boolean; linked: readonly PassiveCandidate[] }) =>
      postPassive(ws, project, targets, passive, linked),
    onSettled: () => { void qc.invalidateQueries({ queryKey: ["ws", ws, "p"] }); },
  });
}
