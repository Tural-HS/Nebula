// Russian strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => `Не оплачено месяцев: ${String(n)}`,
  partly: "оплачено частично",
  total: "Общий долг",
  months: (n) => `${String(n)} мес.`,
};
