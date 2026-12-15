// Turkish strings for active / passive items (ADR-0131).
import type { Messages } from "../../i18n/locale";

export const tps: Messages["passive"] = {
  filter: "Durum",
  active: "Aktif",
  archive: "Arşiv (pasif)",
  all: "Tümü",
  chip: (label) => `Durum: ${label}`,
  badge: "Pasif",
  badgeTitle: "Pasif: ana tabloda yalnızca “Arşiv (pasif)” filtresiyle görünür, otomasyona katılmaz",
  since: (date) => `${date} tarihinden beri pasif`,
  makePassive: "Pasif yap",
  makeActive: "Aktif yap",
  titlePassive: (n) => (n === 1 ? "Pasif yap" : `${String(n)} kaydı pasif yap`),
  titleActive: (n) => (n === 1 ? "Aktif yap" : `${String(n)} kaydı aktif yap`),
  explainPassive:
    "Pasif kayıt ana tablodan çıkar ve “Arşiv (pasif)” filtresiyle görünür. Aylık döneme, hatırlatmalara, gecikme ve risk kurallarına, otomatik vekaletnameye katılmaz. Silinmez: istediğiniz zaman yeniden aktif yapabilirsiniz.",
  explainActive:
    "Kayıt ana tabloya ve otomasyona geri döner. Ödeme tarihi geçmişse gecikme ve risk kuralları yeniden çalışır.",
  linked: "Diğer projelerdeki bağlı kayıtlar",
  linkedHint: "İşaretlenenler de aynı anda değişir.",
  linkedNone: "Diğer projelerde bağlı kayıt bulunamadı.",
  linkedLoading: "Bağlı kayıtlar aranıyor…",
  linkedFailed: "Bağlı kayıtlar yüklenemedi",
  passiveTag: "pasif",
  donePassive: (n) => `${String(n)} kayıt pasif yapıldı`,
  doneActive: (n) => `${String(n)} kayıt aktif yapıldı`,
  failed: "Değiştirilemedi",
  act: {
    deactivated: "pasif yaptı",
    reactivated: "yeniden aktif yaptı",
    linkedFrom: (keys) => `${keys} ile birlikte`,
  },
};
