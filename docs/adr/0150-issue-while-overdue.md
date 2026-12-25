# ADR-0150: Gecikməsi olan müştəriyə də etibarnamə əl ilə verilir

- Status: qəbul edilib
- Tarix: 2026-12-25
- Əvəz edir: [ADR-0136](0136-document-payment-first-and-period-lock.md)-nın "əvvəlcə ödəniş" hissəsi

## Kontekst

ADR-0136 gecikmiş, ödənilməmiş ödənişi olan müştəriyə etibarnaməni əl ilə verməyi bağlamışdı (409 `document_unpaid`). Praktikada
belə müştəriyə də etibarnamə lazım olur və işçi onu heç cür verə bilmirdi: qalan yol "Ödədi"ni saxta işarələmək idi, bu isə gecikmə
və risk hesabını pozur.

## Qərar

- Gecikmə əl ilə verməyi, sürücüyə verməyi və "Yenilə"ni bağlamır. Hər üzv verə bilər.
- Kartda düymənin altında xəbərdarlıq qalır: hansı ödəniş, hansı tarixdən ödənilməyib (`templates[].unpaid`).
- Tarixlər əvvəlki kimidir: sənəd ödəniş qrafikinin bu günü əhatə edən dövrünə verilir (ADR-0106).
- Avtomatik qayda dəyişmir: etibarnamə ödəniş "Tamamlandı" olanda yaranır. Əl ilə verilən sənəd ödənilən dövrü əhatə edirsə, ikincisi
  yaranmır (ADR-0134).
- ADR-0136-nın tarix kilidi (yalnız admin, yalnız verildiyi gün) və bağlanmış lizinqə qadağa (ADR-0144) qalır.

## Nəticələr

- Ödəməyən müştəri də qüvvədə olan etibarnamə ala bilər. Bunu kartdakı xəbərdarlıq, "Əl ilə" qeydi (ADR-0147) və risk layihəsinin
  bildirişi (ADR-0134) göstərir.
- `document_unpaid` xətası silindi.
