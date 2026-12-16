// Texts for a payment revert (ADR-0135), kept pure for tests.
import type { PaymentRevert } from "../api/payments";
import { tpm } from "../i18n-payments";

/** One line saying what the revert did: the item, what came back, what was cancelled and what was left. */
export function revertSummary(itemKey: string, r: Pick<PaymentRevert, "restored" | "cancelled_documents" | "skipped">): string {
  const parts = [tpm.undone(itemKey)];
  const details = tpm.undoneDetails(r.restored, r.cancelled_documents);
  if (details) parts.push(details);
  // A risk entry replaced by a newer one, or a document removed by hand, is not a failure: say which.
  const left = r.skipped.map((s) => s.key).filter(Boolean);
  if (left.length > 0) parts.push(tpm.skipped(left));
  return parts.join(" · ");
}
