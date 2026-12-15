// Azerbaijani strings for active / passive items (ADR-0131).
export const tps = {
  filter: "Vəziyyət",
  active: "Aktiv",
  archive: "Arxiv (passiv)",
  all: "Hamısı",
  chip: (label: string) => `Vəziyyət: ${label}`,
  badge: "Passiv",
  badgeTitle: "Passivdir: əsas cədvəldə yalnız “Arxiv (passiv)” filtri ilə görünür, avtomatikada iştirak etmir",
  since: (date: string) => `${date} tarixindən passivdir`,
  makePassive: "Passiv et",
  makeActive: "Aktiv et",
  titlePassive: (n: number) => (n === 1 ? "Passiv et" : `${String(n)} qeydi passiv et`),
  titleActive: (n: number) => (n === 1 ? "Aktiv et" : `${String(n)} qeydi aktiv et`),
  explainPassive:
    "Passiv qeyd əsas cədvəldən çıxır və “Arxiv (passiv)” filtri ilə görünür. Aylıq dövrdə, xatırlatmalarda, gecikmə və risk qaydalarında, avtomatik etibarnamədə iştirak etmir. Silinmir: istənilən vaxt yenidən aktiv etmək olar.",
  explainActive:
    "Qeyd əsas cədvələ və avtomatikaya qayıdır. Ödəniş tarixi keçibsə, gecikmə və risk qaydaları yenidən işləyəcək.",
  linked: "Digər layihələrdəki əlaqəli qeydlər",
  linkedHint: "İşarələnənlər də eyni vaxtda dəyişəcək.",
  linkedNone: "Digər layihələrdə əlaqəli qeyd tapılmadı.",
  linkedLoading: "Əlaqəli qeydlər axtarılır…",
  linkedFailed: "Əlaqəli qeydləri yükləmək olmadı",
  passiveTag: "passiv",
  donePassive: (n: number) => `${String(n)} qeyd passiv edildi`,
  doneActive: (n: number) => `${String(n)} qeyd aktiv edildi`,
  failed: "Dəyişmək olmadı",
  act: {
    deactivated: "passiv etdi",
    reactivated: "yenidən aktiv etdi",
    linkedFrom: (keys: string) => `${keys} ilə birlikdə`,
  },
};
