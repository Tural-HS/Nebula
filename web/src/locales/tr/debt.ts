// Turkish strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => `${String(n)} ay ödenmedi`,
  partly: "kısmen ödendi",
  total: "Toplam borç",
  months: (n) => `${String(n)} ay`,
  late: "Geciken",
  closedTitle: "Eski ayların kalanı",
  closedHint: "Her ayın kalanı ayrı tutulur. Ay tamamen ödendiyse ödendi işaretini koyun: en eski ay kapanır.",
  saved: "Kalan düzeltildi",
  saveFailed: "Kalan düzeltilmedi",
  monthOf: (day) => `Kalan, ${day}`,
};
