# ADR-0074: Yenilənmiş dövr arxivə düşür; qeydin yuxarısında illər

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0073](0073-renewal-on-done.md)

## Kontekst

ADR-0073-də "Görüldü" seçiləndə növbəti dövrün qeydi yaranırdı, amma köhnə qeyd də açıq qalırdı: SIG cədvəlində
eyni polisin iki sətri görünürdü. FinTez istədi ki, cədvəldə hər polis **tək sətir** olsun, keçən illər isə eyni
qeydin içindən, **yuxarıdan** açılsın.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Yeniləmədən sonra köhnə qeyd iş axınının ilk "done" statusuna keçir (SIG-də "Bitib"); keçə bilmirsə (təsdiq gözləyir, tamamlanma qaydası) açıq qalır | Açıq siyahıda yalnız cari dövr | Eyni qeydi sıfırlamaq: köhnə illər yalnız tarixçədə mətn qalır, filtr və hesabat olmur |
| `GET …/items/{n}/periods`: yeniləmə zənciri (`date_renewals`), köhnədən yeniyə, qaydanın başlanğıc/bitmə tarixləri ilə; zəncir yoxdursa boş | Qeyd harada açılsa, bütün illəri görür | Keçidlərdən (links) çıxarmaq: əl ilə qoyulan keçidlərlə qarışır |
| Qeydin başlığının altında illər: "2025–2026", "2026–2027"; cari qeyd seçilmiş görünür, basanda həmin il eyni pəncərədə açılır | Excel-dəki "1-ci il / 2-ci il" kimi, amma tarixlə dəqiq | "1-ci il" yazmaq: ilk dövr köçürmədən əvvəlki illəri bilmir |

## Nəticələr

- Bazada dəyişiklik yoxdur (ADR-0073-ün cədvəli kifayətdir).
- SIG-in əsas görünüşü yalnız açıq qeydləri göstərir; arxiv illər qeydin içindən və ya "Hamısı" görünüşündən açılır.
