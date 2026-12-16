// The "Geri al" toast after a "paid" tick (ADR-0135).
import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { ApiError } from "../api/client";
import { undoPayment } from "../api/payments";
import type { Item } from "../api/types";
import { tpm } from "../i18n-payments";
import { revertSummary } from "../lib/payments";
import { useToast } from "./toast-context";

/** How long the undo stays offered: one minute (the server adds a few seconds of grace). */
export const PAYMENT_UNDO_MS = 60_000;

/**
 * Returns a function that, given the saved item, offers to undo the payment
 * the edit recorded and reports whether it did (false: no payment, the
 * caller shows its own toast). Undo reverts the whole payment on the server
 * (rules, monthly roll, risk entry, documents), so every list is refreshed.
 */
export function usePaymentUndo(ws: string, project: string) {
  const toast = useToast();
  const qc = useQueryClient();
  return useCallback((saved: Item): boolean => {
    const payment = saved.payment;
    if (!payment) return false;
    toast("success", tpm.recorded(saved.key), {
      label: tpm.undo,
      ttlMs: PAYMENT_UNDO_MS,
      run: () => {
        undoPayment(ws, project, saved.number, payment.event_id)
          .then((r) => { toast("success", revertSummary(saved.key, r)); })
          .catch((err: unknown) => { toast("error", err instanceof ApiError && err.message ? err.message : tpm.failed); })
          .finally(() => { void qc.invalidateQueries(); });
      },
    });
    return true;
  }, [toast, qc, ws, project]);
}
