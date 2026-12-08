# ADR-0094: Xəta mesajları: hər kod üçün aydın mətn

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Əsas: [ADR-0002](0002-auth-and-api-conventions.md), [ADR-0025](0025-i18n.md), [ADR-0026](0026-four-eyes-approvals.md)

## Kontekst

Server hər xətanı `{"error": {"code", "message", "field"}}` formasında qaytarır. `message` ingiliscədir və
tərtibatçı üçün yazılıb. UI-də cəmi üç kodun tərcüməsi var idi, qalanlarında istifadəçi ingiliscə texniki
mətn görürdü. Bəzi ekranlar isə xətaya baxmadan "Əməliyyat alınmadı" və ya hər 409-a "başqası dəyişdi" yazırdı.
Məsələn, təsdiq gözləyən tapşırığı dəyişəndə istifadəçi "başqası dəyişdi" mesajını görürdü, halbuki səbəb
təsdiq kilidi idi. Şəbəkə kəsiləndə isə brauzerin `Failed to fetch` mətni çıxırdı.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Serverin bütün xəta kodları üçün `locales/<dil>/errors.ts`-də mətn. Hər mətn iki hissədən ibarətdir: nə baş verdi və nə etmək lazımdır | İstifadəçi növbəti addımı bilir; dörd dilin açarları tsc ilə yoxlanır | Serverdə tərcümə: server istifadəçinin dilini bilmir, API müştəriləri üçün sabit ingiliscə mətn lazımdır |
| Mətn mərkəzdə, `api/client.ts`-də (`describeError`) seçilir və `ApiError.message`-ə yazılır; serverin öz mətni `ApiError.detail`-də qalır | `err.message` göstərən bütün ekranlar avtomatik düzəlir | Hər ekranda ayrıca xəritə: unudulan yerlər qalır (problemin özü budur) |
| Tanınmayan kod: HTTP statusa görə mətn. 400/422-də serverin detalı mötərizədə əlavə olunur, 5xx-də heç vaxt | Giriş xətasında hansı dəyərin rədd edildiyini yalnız server bilir; 5xx mətni daxili məlumat aça bilər | Həmişə detal: SQL və ya daxili mətn istifadəçiyə çıxa bilər |
| `close_lock`, `complete_requires`: serverin mesajındakı sahə siyahısı mətnə əlavə olunur | İstifadəçi hansı sahəni dəyişəcəyini görür | Nümunəli ümumi mətn (əvvəlki): hansı sahə olduğunu demirdi |
| Şəbəkə xətası (`fetch` rədd edildi) `ApiError(0, "network")` olur; 429/503-də `Retry-After` saniyəsi mətnə əlavə olunur | "Failed to fetch" əvəzinə bağlantını yoxlamağı deyir | — |
| Ekranlarda xətaya baxmayan mesajlar `lib/errors.ts`-dəki `errorText(err)` ilə əvəz olundu; formada sahənin altında serverin konkret səbəbi (`detail`) göstərilir | Eyni xəta hər yerdə eyni mətnlə görünür | — |

## Nəticələr

- Yeni server xəta kodu əlavə olunanda `locales/*/errors.ts`-ə də mətn yazılmalıdır, yoxsa statusa görə ümumi mətn çıxır.
- Giriş xətalarının (`validation_failed`) detalı hələ ingiliscədir. Növbəti addım: server bu xətalarda parametrləri
  (`min`, `max`, `field`) ayrıca qaytarsın, UI mətni özü qursun.
- Geri qaytarmaq: yalnız web dəyişikliyidir, miqrasiya yoxdur.
