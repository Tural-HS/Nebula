# ADR-0088: Cədvəldə "Diqqət" sütunu yoxdur

- Status: Qəbul edilib
- Tarix: 2026-12-08
- Əvəz edir: [ADR-0035](0035-design-and-theme.md)-in "Siqnal" sütunu qərarını

## Kontekst

ADR-0035 cədvəldə başlıqdan sonra avtomatik "Siqnal" (v0.4.40-da "Diqqət") sütunu əlavə etmişdi: təsdiq,
bloklanma, alt tapşırıqlar, SLA və — görünüşdə son tarix sütunu yoxdursa — son tarix. FinTez sütunu
anlamadı və orada son tarixə də ehtiyac olmadığını dedi: "diqqət hissəsini anlamır, sil onu"; "orada son
tarixə ehtiyac yoxdur".

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Cədvəl yalnız görünüşdə seçilmiş sütunları göstərir; avtomatik sütun yoxdur | İstifadəçi nə seçibsə, onu görür | Avtomatik "Son tarix" sütunu: istifadəçiyə lazım deyil; lazım olanda "Sütunlar"-dan əlavə olunur |
| Təsdiq, bloklanma, alt tapşırıqlar və SLA nişanları başlığın yanında, yalnız olanda görünür | Nadirdir, başlıqla birlikdə oxunur; telefonda olduğu kimi | Ayrı sütun: çox vaxt boş qalır, adı anlaşılmır |

## Nəticələr

- `lib/signals.ts` silindi; `SignalCell` başlıq xanasında `inline` rejimdə, son tarixsiz işləyir.
- Lokallardan `signals`/`signalsHint` açarları silindi.
- Miqrasiya yoxdur.
