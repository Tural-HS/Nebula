# ADR-0116: Ciddi layihədə "Sil" cədvəlin sətrində

- Status: Qəbul edilib
- Tarix: 2026-12-13
- Əsas: [ADR-0110](0110-strict-cancel.md), [ADR-0114](0114-strict-delete-and-type-buttons.md)

## Kontekst

ADR-0114-də qırmızı "Sil" qeydin kartında (yan panel) idi. İstifadəçi (2026-12-13): "Sil" kartın içində olmasın,
cədvəlin sətrindən etmək olsun.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| "Sil" cədvəlin sətrində, başlıq xanasının sonunda; kartda yoxdur | İstifadəçi istəyi: sənədi açmadan silmək | Hər iki yerdə: iki yol, eyni əməl |
| Düymə yalnız bu gün (iş sahəsinin saat qurşağı ilə) yaradılmış, silinməmiş qeydlərdə görünür; təsdiq pəncərəsi var | Sətir üçün ayrıca `/transitions` sorğusu göndərilmir; qaydanı server yoxlayır (`409 cancel_window`) | Hər sətir üçün sorğu: siyahı yavaşlayar |
| Əməl dəyişmir: qeyd gizli `canceled` statusuna ("Silindi") keçir (ADR-0110) | Nömrə, reyestr qeydi və audit eyni qalır | — |

## Nəticələr

- Server dəyişmir, miqrasiya yoxdur.
- Toplu silmə əvvəlki kimi yoxdur.
