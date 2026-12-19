# ADR-0146: Nömrəli sənəd yalnız sondan silinir

- Status: Qəbul edilib
- Tarix: 2026-12-19
- Miqrasiya: yoxdur
- Əsas: [ADR-0110](0110-strict-cancel.md), [ADR-0123](0123-strict-bulk-delete.md)

## Kontekst

İstifadəçi (2026-12-19): etibarnamələri silərkən sıra pozulmamalıdır. Məsələn, həmin gün sonuncu 108-dirsə, 106-nı
tək silmək olmaz. Ya 106, 107, 108 birlikdə seçilib silinir, ya da 107, 108. Cəhd edilsə, xəbərdarlıq göstərilir.
108-i tək silmək olar. Silmə əvvəlki kimi yalnız etibarnamənin yarandığı gün mümkündür.

## Qərar

| Qərar | Səbəb |
|---|---|
| Nömrəli sənəd (şablonun `doc_number`-i) eyni şablonun daha böyük nömrəli canlı sənədi varsa silinmir (409 `document_not_last`, admin də). Mesajda əvvəl silinməli olanlar sadalanır | Nömrələr boşluqsuz qalır |
| Cədvəlin toplu "Sil" zolağı seçilənləri nömrəyə görə azalan sıra ilə göndərir (108, 107, 106) | Birlikdə seçmək işləyir |
| Yalnız yarandığı gün silmək qaydası (ADR-0110) dəyişmir | — |
| Eyni yoxlama adi silmədə də var | Sıra heç bir yolla pozulmasın |

## Nəticələr

- Ortadan silmək mümkün olmadığı üçün "ən kiçik boş nömrə" (ADR-0108) yalnız sondan silinmiş nömrələri təkrar verir.
