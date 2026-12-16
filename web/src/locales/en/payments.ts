// English strings for undoing a payment (ADR-0135).
import type { Messages } from "../../i18n/locale";

export const tpm: Messages["payments"] = {
  recorded: (key: string) => `${key}: payment recorded`,
  undo: "Undo",
  undone: (key: string) => `${key}: payment undone`,
  undoneDetails: (restored: string[], documents: string[]) =>
    [restored.length > 0 ? `restored: ${restored.join(", ")}` : "", documents.length > 0 ? `cancelled: ${documents.join(", ")}` : ""].filter(Boolean).join("; "),
  skipped: (keys: string[]) => `left as they are: ${keys.join(", ")}`,
  failed: "Could not undo the payment",
  revertLast: "Undo last payment",
  revertTitle: (key: string) => `${key}: undo the last payment`,
  revertBody: (due: string | null, paidOn: string) =>
    `${due ? `The payment for ${due}` : "The payment"} (recorded on ${paidOn}) and what it did will be undone: “Paid”, status, balance, the late record, the move to next month, the removal from the risk list and the powers of attorney issued (their numbers are freed). Only possible on the day of the payment.`,
  confirm: "Undo",
  act: {
    reverted: "undid the payment",
    corrected: "corrected the late history",
  },
};
