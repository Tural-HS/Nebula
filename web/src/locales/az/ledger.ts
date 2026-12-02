// Azerbaijani strings for the item list and panel layout (ADR-0035).
export const tlg = {
  queues: "Tez filtrlər",
  queue: { todo: "Görüləcək", done: "Tamamlanmış", month: "Bu ay bitir", all: "Hamısı", mine: "Mənə təyin", overdue: "Gecikən", approval: "Təsdiq gözləyir", blocked: "Bloklanmış", week: "Bu həftə bitir", sla_breached: "SLA pozulub", sla_at_risk: "SLA riski" },
  queueCount: (label: string, n: number) => `${label}: ${String(n)}`,
  signals: "Siqnal",
  signalsHint: "Təsdiq, bloklanma, alt tapşırıqlar və gecikmiş son tarix",
  resizeColumn: (name: string) => `${name}: sütun eni (← →, Home — standart)`,
  activeFilters: "Aktiv filtrlər",
  removeFilter: (label: string) => `Filtri götür: ${label}`,
  clearFilters: "Hamısını təmizlə",
  statuses: (names: string) => `Status: ${names}`,
  blockedChip: "Bloklanmış",
  workflow: "İş axını",
  awaitingApproval: (done: number, min: number, to: string) => `Təsdiq ${String(done)}/${String(min)}, sonra: ${to}`,
  details: "Xüsusiyyətlər",
  callOutcome: "Zəng nəticəsi",
  outcome: { answered: "Cavab verdi", no_answer: "Cavab vermədi", promised: "Ödəməyə söz verdi", wrong_number: "Yanlış nömrə" },
  outcomeIcon: { answered: "✅", no_answer: "📵", promised: "🤝", wrong_number: "⚠️" },
  outcomeSaved: (what: string) => `Qeyd edildi: ${what}`,
  outcomeFailed: "Zəng nəticəsi saxlanılmadı. Yenidən cəhd edin.",
  promisedOn: "Hansı tarixə",
  savePromise: "Saxla (son tarix də dəyişir)",
  listNav: "Siyahıda keçid",
  yearTabs: "İllər",
  yearFilter: "İl",
  mainTable: "Əsas cədvəl",
  yearTab: (n: number) => {
    const last = n % 10;
    const tens = Math.floor(n / 10) % 10;
    const byDigit = ["", "ci", "ci", "cü", "cü", "ci", "cı", "ci", "ci", "cu"];
    const byTens = ["", "cu", "ci", "cu", "cı", "ci", "cı", "ci", "ci", "cı"];
    const suffix = last !== 0 ? byDigit[last] : n % 100 === 0 ? "cü" : byTens[tens];
    return `${String(n)}-${suffix ?? "ci"} il`;
  },
  keyColumn: "Açar",
  titleColumn: "Ad",
  loadMore: "Daha çox",
  openPeriod: "Qeydi aç",
  periods: "Dövrlər",
  periodOpen: "Cari dövr",
  periodClosed: "Arxiv",
  prevItem: "Əvvəlki tapşırıq",
  nextItem: "Növbəti tapşırıq",
  keyFacts: "Əsas məlumat",
  addMore: "Əlavə et:",
  addDescription: "Təsvir",
  addSubtask: "Alt tapşırıq",
  addLink: "Əlaqə",
  addFile: "Fayl",
  collab: "Şərhlər və tarixçə",
  approvedBy: "təsdiqlədi",
  waitingFor: "gözlənilir",
} as const;
