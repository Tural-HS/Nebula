# ADR-0145: Etibarnamənin başlanğıc tarixi = verildiyi gün

- Status: Qəbul edilib
- Tarix: 2026-12-19
- Miqrasiya: yoxdur
- Dəyişir: [ADR-0106](0106-document-payment-schedule.md) (yalnız başlanğıc sahəsi)

## Kontekst

Sənəddə tarix `{{issued}}`, yəni sənədin verildiyi gündür. Cədvəldə isə başlanğıc sahəsi (`poa_issue_date`) ödəniş
qrafikinə görə hesablanırdı (məs. 18.12-də verilən sənəd üçün 20.11). İstifadəçi: "cədvəl sənədə uyğunlaşsın,
köhnələri də düzəlt". Sənədi geriyə tarixləmək hüquqi baxımdan risklidir, ona görə tərsi seçilmədi.

## Qərar

| Qərar | Səbəb |
|---|---|
| Şablonun başlanğıc sahəsinə sənədin verildiyi gün (iş sahəsinin saat qurşağı ilə) yazılır | Sənəddəki tarixlə eynidir |
| Bitmə tarixi əvvəlki kimi qrafikə görədir (ADR-0106, ADR-0134) | Müddət ödəniş qrafikinə bağlı qalır |
| Köhnə canlı sənədlər `AlignDocumentStarts` ilə bir dəfə düzəldilir (sistem dəyişikliyi, `item.updated` jurnalda) | İstifadəçi istəyi |

## Nəticələr

- Gecikmiş ödənişdə müddət qısa görünə bilər (məs. 18.12 – 18.01 əvəzinə 19.12 – 18.01); bu, qrafikin özüdür.
