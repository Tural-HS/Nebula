// Azerbaijani strings for undoing a payment (ADR-0135).
export const tpm = {
  recorded: (key: string) => `${key}: ödəniş qeydə alındı`,
  undo: "Geri al",
  undone: (key: string) => `${key}: ödəniş geri alındı`,
  undoneDetails: (restored: string[], documents: string[]) =>
    [restored.length > 0 ? `bərpa edildi: ${restored.join(", ")}` : "", documents.length > 0 ? `ləğv edildi: ${documents.join(", ")}` : ""].filter(Boolean).join("; "),
  skipped: (keys: string[]) => `toxunulmadı: ${keys.join(", ")}`,
  failed: "Ödənişi geri almaq olmadı",
  revertLast: "Son ödənişi geri al",
  revertTitle: (key: string) => `${key}: son ödənişi geri al`,
  revertBody: (due: string | null, paidOn: string) =>
    `${due ? `${due} ödənişi` : "Ödəniş"} (${paidOn} tarixində qeyd edilib) və onun etdikləri geri qaytarılacaq: “Ödədi”, status, Qalıq, gecikmə qeydi, növbəti aya keçid, risk siyahısından silinmə və verilmiş etibarnamələr (nömrələri boşalır). Yalnız ödəniş günü mümkündür.`,
  confirm: "Geri al",
  act: {
    reverted: "ödənişi geri aldı",
    corrected: "gecikmə tarixçəsini düzəltdi",
  },
};
