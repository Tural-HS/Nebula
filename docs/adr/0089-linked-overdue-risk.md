# ADR-0089: Bağlı layihənin gecikməsi və rəng pillələri (risk sütunu)

- Status: Qəbul edilib (2026-12-10: kumulyativ variant [ADR-0102](0102-cumulative-link-lateness.md) ilə əlavə olunub)
- Tarix: 2026-12-08
- Əsas: [ADR-0030](0030-formula-fields.md) (düstur sahələri), [ADR-0056](0056-copy-fields-action.md) (`nv_number` ilə uyğunlaşdırma), [ADR-0057](0057-overdue-bands.md) (gecikmə pillələri)

## Kontekst

FinTez lizinq reyestrində (REY) hər müştəri üçün risk statusu istəyir: müştərinin aylıq ödənişi (MAH layihəsindəki
kartı) **0–3 gün** gecikibsə yaşıl, **4–15 gün** sarı, **16+ gün** qırmızı. Risk avtomatik hesablanmalı və cədvəldə
"Ad" sütunundan dərhal sonra görünməlidir. REY və MAH eyni müştərini `nv_number` mətn sahəsi ilə tanıyır (ADR-0056).

## Qərar

Yeni sahə növü yox, **düstur sahəsinin genişlənməsi**:

```json
{"expression": "@link_overdue", "scale": 0,
 "link": {"project": "MAH", "match": "nv_number"}, "bands": [3, 15]}
```

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Düsturun `link`-i (layihə açarı + uyğunlaşdırma sahəsi) varsa, yeni daxili dəyər `@link_overdue` mövcuddur: bağlı layihədə eyni dəyərə malik canlı kartların **ən çox** neçə gün gecikdiyi | Düstur sahəsinin hər şeyi hazırdır: yalnız oxunan, saxlanılan dəyər, SQL-də sıralama/filtr/cəm, ixrac, gündəlik yenidən hesablama (ADR-0030). `if(@link_overdue > 30, …)` kimi istifadə də mümkündür | Ayrıca sahə növü (`lookup`): import, toplu redaktə, təsdiq, ixrac, filtr kodunda hər yerə yeni hal əlavə etmək lazım olardı |
| "Gecikib" hər yerdəki kimidir: son tarix workspace-in bu günündən əvvəl və status kateqoriyası `todo` və ya `in_progress` | Ana səhifə, filtr, xülasə ilə eyni qayda | — |
| Uyğun kart var, heç biri gecikmir → **0**; uyğun kart yoxdur və ya uyğunlaşdırma dəyəri boşdur → **boş** | "Vaxtında" ilə "məlumat yoxdur" fərqlidir (ADR-0030-un boş qaydası) | Boşu 0 saymaq: kartı olmayan müştəri yaşıl görünərdi |
| Bir neçə uyğun kart varsa, **ən pisi** (ən böyük gün) | Risk ən gecikən ödənişlə ölçülür | Cəm və ya orta: mənası yoxdur |
| Uyğunlaşdırma yalnız **mətn və ya rəqəm** sahəsi ilə, dəqiq bərabərlik (`fields @> {k: v}`, GIN indeksi) | ADR-0056 ilə eyni qayda: identifikatorlar | — |
| `link` olan, amma `@link_overdue` istifadə etməyən düstur rədd edilir (422) | Unudulmuş bağlantı hər yazmada boş yerə sorğu verərdi | — |
| Uyğunlaşdırma sahəsi düstur tərəfindən **istifadədə** sayılır: arxivlənə bilməz (409 `field_in_use`) | Formula heç vaxt yox olmuş sahəyə istinad etmir (ADR-0030) | — |
| Bağlı düstur **volatile**-dir: hər gün workspace-in yerli günü dəyişəndə yenidən hesablanır | Gecikmə günləri tarixlə artır | — |
| Bağlı layihədə kart yaradılanda, silinəndə və ya statusu, son tarixi, sahələri, layihəsi dəyişəndə **DB trigger-i** (`items_formula_link_source`, miqrasiya 00061) workspace-in yenidən hesablama keçidini başladır; worker bir dəqiqə ərzində işləyir | Mənbə kartları çox yolla dəyişir (redaktə, toplu redaktə, idxal, aylıq bağlanış, təkrarlanan tapşırıqlar, qaydalar). Hamısını tutan tək yer trigger-dir | Hər yazma yolunda Go kodu: bir yol unudulsa dəyər köhnə qalardı |
| Keçidin öz yazmaları (`nebula.computed_only`) trigger-i işə salmır | İki layihə bir-birinə bağlansa belə dövrə yoxdur | — |
| Hesablama tapşırıq başına bir indeksli sorğudur, eyni dəyər üçün keçid daxilində yadda saxlanılır | 500-lük partiyada ən çox 500 kiçik sorğu | Bütün mənbə layihəni hər dəfə yükləmək: böyük layihədə baha |
| `bands: [yaşıl ən çox, sarı ən çox]`, yalnız rəqəm nəticəli düsturda; `0 ≤ a < b ≤ 1e6`. Veb dəyəri rəngli nişanla göstərir: "Orta · 7" (2026-12-08 yeniləmə: nişan rəngin adını yox, risk səviyyəsini yazır — Risksiz / Orta / Yüksək) | Rəng tək məna daşımır (ADR-0057): ad və rəqəm də yazılır. Hədlər sahəyə aiddir, başqa layihələr başqa hədlər seçə bilər | Hədləri vebdə sabit yazmaq: ADR-0057 hədləri (1–15/16–30/31+) ilə toqquşardı |

### Görünürlük

Dəyər REY kartının öz sahəsində saxlanılır, ona görə **REY-i görən hər kəs** riski görür, MAH-ı görə bilməsə belə.
Bu, ADR-0056-dakı `copy_fields` ilə eyni modeldir: bağlantını yalnız admin qurur, ötürülən yeganə məlumat gün
sayıdır (məbləğ və ya kartın özü yox). FinTez-də REY və MAH gizli layihələrdir və eyni insanlara açıqdır.

### Bilinən məhdudiyyətlər

- Düstur workspace səviyyəsindədir (ADR-0030): `nv_number`-i olan hər kart (MAH-ın özü də) dəyər alır. Sahə yalnız
  bağlandığı tapşırıq növündə görünür.
- Mənbə layihədə tez-tez dəyişiklik böyük workspace-də keçidi təkrar-təkrar əvvəldən başladır. FinTez ölçüsündə
  (yüzlərlə kart) hiss olunmur; böyük workspace-lər üçün hədəfli yeniləmə sonra əlavə edilə bilər.
- Status kateqoriyasının özünün dəyişməsi (iş axını redaktəsi) keçidi başlatmır; gündəlik keçid düzəldir.

## Nəticələr

- Miqrasiya 00061: yalnız trigger, cədvəl dəyişmir. Geri qayıdanda köhnə kod `link`-li düsturu kompilyasiya etmir
  və onun dəyərlərini olduğu kimi saxlayır.
- API: `options.formula.link` (`project`, `match`; `project_id` törəmədir) və `options.formula.bands`; audit
  hadisəsində də yazılır.
- UI: Ayarlar → Sahələr → düstur redaktorunda "Bağlı layihə", "Uyğunlaşdırma sahəsi" və "Rəng pillələri"; cədvəldə
  və kart panelində rəngli nişan. 4 dil.
- FinTez: REY-in "Lizinq müqaviləsi" növünə `risk` düsturu (`@link_overdue`, MAH, `nv_number`, `[3, 15]`) bağlanır,
  görünüşlərdə "Ad"-dan sonra qoyulur.
