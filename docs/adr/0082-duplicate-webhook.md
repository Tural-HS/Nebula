# ADR-0082: Webhook-u eyni ünvana təkrarlamaq

- Status: Qəbul edilib
- Tarix: 2026-12-02
- Əsas: [ADR-0078](0078-one-notification-address-and-birthdays.md), webhook-ların layihə filtri

## Kontekst

FinTez-də REY, MAH və SIG bir Mattermost webhook-unu paylaşır: xatırlatmalar, ad günləri, status dəyişiklikləri.
İstək: REY-də yeni lizinq və hər dəyişiklik **eyni kanala** gəlsin. Hadisələr webhook üzrədir, layihə üzrə yox —
paylaşılan webhook-a "yaradıldı/dəyişdi" əlavə etmək MAH-ın gündəlik "Ödədi" işarələrini və SIG-in avtomatik
yenilənmələrini də kanala tökərdi. İkinci webhook üçün eyni Mattermost ünvanı lazımdır, amma o şifrələnmiş saxlanılır
(sətrin ID-si ilə bağlı) və heç bir cavabda göstərilmir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `POST /webhooks/{id}/duplicate` (yalnız admin): eyni ünvan və format, öz hadisələri və layihələri; ünvan serverdə açılıb yeni sətir üçün yenidən şifrələnir, cavabda maskalanmış qalır | Ünvan (Mattermost-da etimadnamədir) heç vaxt serverdən çıxmır | Ünvanı istifadəçidən yenidən istəmək: sirr söhbətə/brauzerə düşür; layihə üzrə hadisə xəritəsi: böyük dəyişiklik |
| Yeni webhook öz imza sirrini alır (nebula formatında bir dəfə göstərilir) | Sirrlər paylaşılmır | — |

## Nəticələr

- FinTez: REY üçün ayrı webhook (eyni kanal): `item.created`, `item.updated`, `item.date_reminder`,
  `item.anniversary`; paylaşılan webhook-da MAH və SIG qalır.
- Audit: yeni webhook adi `webhook.created` hadisəsi ilə yazılır.
