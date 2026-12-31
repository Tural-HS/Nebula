// Turkish strings for a late customer's debt (ADR-0157).
import type { Messages } from "../../i18n/locale";

export const tdb: Messages["debt"] = {
  title: (n) => `${String(n)} ay ödenmedi`,
  partly: "kısmen ödendi",
  total: "Toplam borç",
  months: (n) => `${String(n)} ay`,
};
