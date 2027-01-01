// Russian strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => `Не оплачено месяцев: ${String(n)}`,
  partly: "оплачено частично",
  total: "Общий долг",
  months: (n) => `${String(n)} мес.`,
  late: "Просрочено",
  closedTitle: "Остаток за прошлые месяцы",
  closedHint: "Остаток каждого месяца хранится отдельно. Если месяц оплачен полностью, отметьте оплату: закроется самый старый месяц.",
  saved: "Остаток исправлен",
  saveFailed: "Остаток не исправлен",
  monthOf: (day) => `Остаток, ${day}`,
};
