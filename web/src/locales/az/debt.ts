// Azerbaijani strings for a late customer's debt (ADR-0157).
export const tdb = {
  title: (n: number) => `${String(n)} ay ödənilməyib`,
  partly: "qismən ödənilib",
  total: "Cəmi borc",
  months: (n: number) => `${String(n)} ay`,
  late: "Gecikən",
  closedTitle: "Köhnə ayların qalığı",
  closedHint: "Hər ayın qalığı ayrıca saxlanılır. Ay tam ödənilibsə, “Ödədi” işarəsini qoyun: ən köhnə ay bağlanır.",
  saved: "Qalıq düzəldildi",
  saveFailed: "Qalıq düzəldilmədi",
  monthOf: (day: string) => `Qalıq, ${day}`,
};
