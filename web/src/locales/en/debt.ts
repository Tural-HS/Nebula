// English strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => n === 1 ? "1 month unpaid" : `${String(n)} months unpaid`,
  partly: "partly paid",
  total: "Total debt",
  months: (n) => `${String(n)} mo.`,
};
