# ADR-0123: Ciddi layihədə "Sil" cədvəlin üstündə, seçilmiş qeydlər üçün

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md), [ADR-0110](0110-strict-cancel.md), [ADR-0116](0116-strict-delete-in-table.md),
  [ADR-0121](0121-removed-archive-and-deleted-numbers.md), [ADR-0019](0019-mobile-web-ui.md)

## Kontekst

ADR-0116-da qırmızı "Sil" hər sətrin başlıq xanasının sonunda idi. İstifadəçilər səhv yaradılmış test etibarnamələrini
(ETB) və məktub reyestri (RST) qeydlərini tez-tez silir; hər sətir üçün ayrıca düymə və ayrıca təsdiq yorucudur.
İstifadəçi (2026-12-14): "sil düyməsini cədvəlin içinə qoyma, yuxarıda bir yerdə olsun, seçib silmək olsun".

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| "Sil" mövcud toplu əməliyyat zolağında (ADR-0023), cədvəlin üstündə: sətirləri işarələ → "Sil" → təsdiq | Seçim, "Hamısını seç" və zolaq artıq var; yeni UI elementi yoxdur | Hər zaman görünən ayrıca düymə: seçim olmadan mənasızdır |
| Sətirdə "Sil" heç yerdə yoxdur, telefonda və toxunma ekranında da (ADR-0116-nın sətir düyməsi və `ItemTable.rowAction` götürüldü) | İstifadəçi (2026-12-14): "telefonda da sətirdəki Sil-i götür"; silmə bir yerdədir | Telefonda sətir düyməsini saxlamaq: istifadəçi istəmədi |
| Hər qeyd **öz** `PATCH .../items/{n}` sorğusu ilə (versiya + `canceled` status) silinir, ardıcıl | Server qaydaları (`cancel_window`, `cancel_final`, `cancel_document_first`), audit hadisəsi, nömrənin azad edilməsi və reyestr qeydinin ləğvi hər qeyd üçün əvvəlki kimi işləyir; API dəyişmir | Toplu API (`/items/bulk`): "hamısı və ya heç biri"dir; bir səhv qeyd qalanları da saxlayardı, növlərin `canceled` statusları fərqli ola bilər |
| Biri rədd edilsə, qalanları davam edir; sonda "N silindi, M silinmədi" pəncərəsi hər rədd edilmiş qeydi səbəbi ilə göstərir; rədd edilənlər seçili qalır | Silinməli olan test qeydləri bir səhvə görə qalmasın; istifadəçi nəyin niyə qaldığını görsün | Hamısını dayandırmaq: istifadəçi hansının keçdiyini bilməz |
| Təsdiq pəncərəsi yalnız bu gün yaradılmış, silinməmiş qeydləri sayır; qalanları "silinməyəcək" siyahısında adları ilə göstərir | Qaydanı əvvəlcədən görmək; lazımsız 409 sorğuları göndərilmir | Hamısını göndərib serverə buraxmaq: bilinən rədd üçün sorğu |
| Qısa 429 (ADR-0004) gözlənilib təkrarlanır (`retryRateLimited`) | 500-ə qədər seçim per-user limitini keçə bilər; limit işləyiciyə çatmadan rədd edir, yazı iki dəfə tətbiq olunmur | Paralel sorğular: limitə dəyər |
| Hüquqlar dəyişmir: "Sil" yalnız redaktə hüququ olanlara (member+), "Silinənlər arxivi" görünüşündə yoxdur | ADR-0110/0114/0121 ilə eyni | — |

## Nəticələr

- Server dəyişmir, miqrasiya yoxdur.
- Ciddi olmayan layihədə adminin toplu "Sil"i (ADR-0023, həqiqi silmə, "hamısı və ya heç biri") əvvəlki kimidir.
- Telefonda və toxunma ekranında sətir seçimi (ADR-0019) yoxdur, ona görə orada ciddi layihənin qeydini silmək
  mümkün deyil: silmək üçün masaüstü (siçan) lazımdır. Telefonda lazım olsa, ayrıca qərarla seçim əlavə olunmalıdır.
- Çox qeyd seçiləndə silmə bir neçə saniyə çəkə bilər; pəncərədə "Silinir: x / N" göstərilir.
