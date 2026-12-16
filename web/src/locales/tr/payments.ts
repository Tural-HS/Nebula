// Turkish strings for undoing a payment (ADR-0135).
import type { Messages } from "../../i18n/locale";

export const tpm: Messages["payments"] = {
  recorded: (key: string) => `${key}: ödeme kaydedildi`,
  undo: "Geri al",
  undone: (key: string) => `${key}: ödeme geri alındı`,
  undoneDetails: (restored: string[], documents: string[]) =>
    [restored.length > 0 ? `geri yüklendi: ${restored.join(", ")}` : "", documents.length > 0 ? `iptal edildi: ${documents.join(", ")}` : ""].filter(Boolean).join("; "),
  skipped: (keys: string[]) => `dokunulmadı: ${keys.join(", ")}`,
  failed: "Ödeme geri alınamadı",
  revertLast: "Son ödemeyi geri al",
  revertTitle: (key: string) => `${key}: son ödemeyi geri al`,
  revertBody: (due: string | null, paidOn: string) =>
    `${due ? `${due} ödemesi` : "Ödeme"} (${paidOn} tarihinde kaydedildi) ve yaptıkları geri alınacak: “Ödendi”, durum, kalan, gecikme kaydı, sonraki aya geçiş, risk listesinden silinme ve verilen vekaletnameler (numaraları boşalır). Yalnızca ödeme günü yapılabilir.`,
  confirm: "Geri al",
  act: {
    reverted: "ödemeyi geri aldı",
    corrected: "gecikme geçmişini düzeltti",
  },
};
