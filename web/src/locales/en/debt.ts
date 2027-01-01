// English strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => n === 1 ? "1 month unpaid" : `${String(n)} months unpaid`,
  partly: "partly paid",
  total: "Total debt",
  months: (n) => `${String(n)} mo.`,
  late: "Overdue",
  closedTitle: "Left from earlier months",
  closedHint: "Each month is kept on its own. When a month is fully paid, tick the paid field: the oldest month is settled.",
  saved: "Balance corrected",
  saveFailed: "The balance was not corrected",
  monthOf: (day) => `Balance, ${day}`,
};
