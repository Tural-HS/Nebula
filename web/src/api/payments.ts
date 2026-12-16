// Undoing a "paid" tick (ADR-0135): the toast undoes the payment the edit
// just recorded; an admin reverts the item's last payment from its card.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, ApiError, path } from "./client";
import type { Item } from "./types";

export interface PaymentRevertSkip {
  key: string;
  reason: string;
  by?: string;
}

export interface PaymentRevert {
  payment_event_id: number;
  already_reverted: boolean;
  item: Item;
  restored: string[];
  cancelled_documents: string[];
  skipped: PaymentRevertSkip[];
}

export interface LastPayment {
  event_id: number;
  due_date: string | null;
  paid_on: string;
  actor_id: string | null;
  created_at: string;
  revertible: boolean;
}

/** Undoes the payment the person just recorded (the toast's "Geri al"). */
export const undoPayment = (ws: string, project: string, n: number, eventId: number) =>
  api<PaymentRevert>("POST", path`/workspaces/${ws}/projects/${project}/items/${n}/payments/${String(eventId)}/undo`);

/** The item's last payment that is not reverted (admins); null when there is none. */
export const useLastPayment = (ws: string, project: string, n: number, enabled: boolean) =>
  useQuery({
    enabled,
    queryKey: ["last-payment", ws, project, n],
    queryFn: async () => {
      try {
        return await api<LastPayment>("GET", path`/workspaces/${ws}/projects/${project}/items/${n}/payments/last`);
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return null;
        throw err;
      }
    },
    retry: false,
  });

/** A revert touches other projects too (the risk entry, the documents): every list is refreshed. */
export function useRevertLastPayment(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (n: number) => api<PaymentRevert>("POST", path`/workspaces/${ws}/projects/${project}/items/${n}/payments/last/revert`),
    onSettled: () => { void qc.invalidateQueries(); },
  });
}
