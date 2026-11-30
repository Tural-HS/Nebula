# ADR-0072: Yenilənmə tarixlərinin rəngi və seçim rəngləri

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0057](0057-overdue-bands.md), [ADR-0061](0061-project-rules.md), [ADR-0067](0067-due-today-glow.md), [ADR-0071](0071-date-reminder-renewal-status.md)

## Kontekst

REY-də "Sığorta" görünüşü açıldı (KASKO/İcbari bitmə tarixi və statusu), amma cədvəldə heç bir rəng yox idi.
Gecikmə rəngi (ADR-0061) işin **son tarixinə** görə rənglənir; REY işlərinin son tarixi yoxdur, KASKO bitmə isə
ayrıca tarix sahəsidir. Seçim sahələrinin rəngi saxlanılırdı, amma cədvəldə göstərilmirdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Statuslu xatırlatmanın (ADR-0071) tarix sahəsi **öz tarixinə** görə rənglənir: keçibsə aylıq hesabatdakı 3 gecikmə zolağı (1–15 sarı, 16–30 narıncı, 31+ qırmızı), bu gündürsə yaşıl parıltı (ADR-0067) | Aylıq hesabatla eyni dil | Gecikən sahələr siyahısı: işin son tarixinə bağlıdır, burada yanlışdır |
| Status `done` olanda və ya iş bağlananda (done/canceled) rəng yoxdur | Görülmüş iş diqqət çəkməməlidir | — |
| Ayrıca qayda ayarı yoxdur: xatırlatmada status sahəsi seçilibsə rənglənir | Bir ayar az | Ayrıca "rənglə" işarəsi: lazımsız |
| Rəngi olan seçim dəyəri cədvəldə rəngli nişan kimi görünür: rəngin 18%-i fon, rəngin tünd (qaranlıq rejimdə açıq) çaları mətn (`color-mix`) | İstənilən hex hər iki rejimdə oxunur | Rəngin özü mətn: açıq rənglərdə oxunmur |

## Nəticələr

- Yalnız veb dəyişir; API və baza dəyişmir.
- FinTez REY: KASKO bitmə və İcbari bitmə xanaları gecikəndə rənglənir; statuslar narıncı (Gözləyir) və yaşıl
  (Görüldü) nişan kimi görünür.
