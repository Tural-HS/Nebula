# ADR-0106: Etibarnamə ödəniş qrafikinə bağlıdır

- Status: Qəbul edilib
- Tarix: 2026-12-11
- Miqrasiya: yoxdur
- Əsas: [ADR-0097](0097-auto-issue-documents.md) (qayda ilə sənəd); [ADR-0098](0098-document-output-name-issued.md) və
  [ADR-0104](0104-manual-issue-payment-day.md) ("ödəniş günü + 1 ay", ödəniş qrafikinə bağlanan qaydalar üçün bunu əvəz edir)

## Kontekst

İstifadəçi qərarı (2026-12-11): etibarnamənin qüvvədə olma tarixi **ödəniş gününə yox, kreditin ödəniş qrafikinə**
bağlıdır. Kredit ayın 5-də verilibsə, etibarnamə hər ay 5-dən 5-ə qədərdir. Müştəri tez və ya gec ödəsə də, tarix
dəyişmir:

| Hal | Ödəniş vaxtı | Ödəyib | Etibarnamə |
|---|---|---|---|
| Yeni müqavilə, kredit 05.12 | — | — | 05.12 – 05.01 |
| Tez | 05.01 | 01.01 | 05.01 – 05.02 |
| Gec | 05.01 | 10.01 | 05.01 – 05.02 |

ADR-0098/0104-ün "ödəniş günü + 1 ay" qaydası tarixi ödəniş gününə görə sürüşdürürdü: gec ödəyən müştərinin
etibarnaməsi gec bitirdi, tez ödəyəninki tez. Bu qayda səhv idi.

Prod datası buna uyğundur: MAH-da 69 sətirdən 67-də son tarix kreditin verilmə günü ilə eyni gündədir. Gecikən sətir
ödənənə qədər köhnə son tarixində qalır.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `issue_document`-də yeni `start_from`: `due_date` (tetikləyici qeydin son tarixi, MAH-da ödəniş vaxtı) və ya tarix sahəsi (REY-də `loan_date`). Sənəd həmin gündən başlayır və `valid_months` qədər davam edir. `start_on`-dan üstündür | Qrafik artıq son tarixdədir. Ödəniş günü yalnız "ödənib" siqnalıdır, tarix deyil | Kreditin verilmə günündən hər dəfə hesablamaq: ayın 31-i, qrafikin dəyişməsi kimi hallarda son tarixlə ziddiyyət yarana bilər |
| Həmin dövr bu gündən əvvəl bitibsə (məs. iki ay gec ödəniş, köhnə müqavilə), başlanğıc tam aylarla irəli çəkilir: bu günü əhatə edən dövrə. Aylar həmişə ilkin tarixdən sayılır | Artıq bitmiş sənəd verilmir. Ayın 31-i ay sonuna sabitlənir, sürüşmür | Bitmiş sənəd vermək: heç kimə lazım deyil |
| Erkən ödənişdə başlanğıc gələcəkdə ola bilər (son tarix 14.12, ödəniş 07.12 → 14.12 – 14.01) | 07–14.12 arasını əvvəlki etibarnamə əhatə edir | — |
| Əl ilə vermə (ADR-0104) eyni qaydaya tabedir. `match` ilə qayda: eyni `match` dəyərli qeydlərdən `start_on` sahəsi (məs. "Ödədi") işarəli olanların ən son son tarixi. `match`-siz qayda: mənbənin öz tarix sahəsi (məs. `loan_date`). Ən son nəticə götürülür, heç biri yoxdursa bu gün | Əl ilə və avtomatik verilən sənəd eyni tarixi alır | — |
| Avtomatlaşdırma ekranında "Ödəniş qrafiki" seçimi | Qaydanı ekrandan saxlayanda ayar itməsin | — |

Prod konfiqurasiyası (deploy-dan sonra, audit olunan store ilə):

- "MAH: Ödədi işarələnəndə etibarnamə": `start_from: due_date`, `start_on: paid` (əl ilə vermədə yalnız ödənmiş ay sayılır).
- "REY: yeni müqavilə → etibarnamə": `start_from: loan_date`.

## Nəticələr

- `start_from`-suz qaydalar dəyişmir: `start_on` (ödəniş günü) və seriyanın davamı əvvəlki kimidir.
- Sürücü qaydası (`holders: trigger`) əvvəlki kimi müştərinin cari dövrünü götürür. O dövr artıq qrafikə uyğundur.
- Köhnə, səhv tarixli sənədlər öz-özünə dəyişmir: onları ləğv edib yenidən vermək lazımdır.

## Əlavə (2026-12-23): ödəniş günü əl ilə verilən sənəd

Ödəniş günü əl ilə vermə açılandan sonra (ADR-0147) həmin gün verilən sənəd ödənilmiş son ayın dövrünü götürürdü. O dövr elə bu gün
bitdiyi üçün etibarnamə yaranan gün qüvvədən düşürdü.

- Götürülən dövr bu gün bitirsə, əl ilə verilən sənəd bu gündən başlayır və növbəti ödəniş gününədək (`valid_months` ay) davam edir.
- Ödəniş hələ işarələnməsə də belədir (istifadəçi qərarı). Müştəri sonra ödəməsə də, sənəd dövrün sonunadək qüvvədə qalır.
- Avtomatik qaydaların tarixi dəyişmir. Gecikmiş ödəniş varsa, əl ilə vermə yenə bağlıdır (ADR-0136).
