# ADR-0142: Ödəniş günü etibarnaməni yalnız qayda yeniləyir, digər günlər əl ilə olar

- Status: Qəbul edilib
- Tarix: 2026-12-18
- Miqrasiya: yoxdur
- Əvəz edir: [ADR-0141](0141-poa-only-on-completed-payment.md)-in "müştəriyə əl ilə etibarnamə yoxdur" hissəsi

## Kontekst

İstifadəçi (2026-12-18): müştərinin adı "Kimin adına" siyahısına qayıtsın. Yalnız ödəniş günü, şərtlər ödənildikdə
("Tamamlandı"), müştərinin və sürücülərin etibarnaməsi avtomatik yenilənsin və bu bildiriş kimi göstərilsin. Ödəniş
günü əl ilə yaratmaq olmaz, ödəniş günü olmayan digər günlərdə əl ilə olar.

ADR-0141 müştəriyə əl ilə etibarnaməni tam bağlamışdı. Bu, səhv silinən etibarnamələri bərpa etməyi çətinləşdirdi
(MAH-56 Qüdrət, ETB-59).

## Qərar

| Qərar | Səbəb |
|---|---|
| `exclusive` seçimi indi belə oxunur: qaydanın ödəniş layihəsində (qaydanın "project is" şərti) mənbə ilə eyni `match` dəyəri olan və **son tarixi bu gün** olan qeyd varsa, bu gün heç kim (admin də) müştəriyə və sürücülərə etibarnaməni əl ilə vermir və yeniləmir (409 `document_payment_day`) | Ödəniş günü yenilənməni qayda edir, iki sənəd yaranmır |
| Digər günlərdə düymə həm müştəri, həm sürücü üçün işləyir (ADR-0136 ödəniş yoxlaması qalır: gecikmiş, ödənilməmiş ödəniş varsa yenə bağlıdır) | İstifadəçi istəyi; səhv silinəni yenidən vermək olur |
| Panel `templates[].payment_day` (bu günkü ödənişin açarı, məs. "MAH-56") qaytarır; kartda sarı bildiriş: "Bu gün ödəniş günüdür … avtomatik yenilənir", düymə bağlıdır | İşçi nə üçün bağlı olduğunu görür |
| `match` və layihə şərti olmayan `exclusive` qayda (REY "yeni müqavilə") heç nəyi bağlamır | Onun ödəniş günü yoxdur |

## Nəticələr

- "Kimin adına" siyahısında müştəri yenidən var.
- MAH qaydası (`holders: all`) ödəniş "Tamamlandı" olanda müştərini və bütün sürücüləri yeniləyir.

## Əlavə (2026-12-20)

Ödəniş günü əl ilə vermə qadağası [ADR-0147](0147-paid-untick-issuer-and-changes.md) ilə götürüldü: ödəniş günü də
əl ilə vermək olur, qayda isə həmin gün əl ilə verilmiş canlı etibarnamə varsa ikincisini vermir.
