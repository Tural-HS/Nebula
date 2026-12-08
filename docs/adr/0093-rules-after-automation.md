# ADR-0093: Başqa qaydaların dəyişikliklərində işləyən qaydalar (bir səviyyə)

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Əsas: [ADR-0005](0005-automation-webhooks-email.md), [ADR-0056](0056-copy-fields-action.md), [ADR-0092](0092-document-templates.md)

## Kontekst

İndiyə qədər avtomatikanın yazdığı hadisələr heç bir qaydanı işə salmırdı: bu, dövrələrin (A → B → A) qarşısını alırdı.
Etibarnamə axını (ADR-0092) bunu pozdu: imzalı PDF yüklənəndə ETB qaydası MAH-da `poa`-nı işarələyir, amma MAH-ın
"üçü işarəli olanda Tamamlandı" qaydası bu dəyişikliyi görmür. `paid` və `portal` əvvəlcədən işarəli idisə, MAH qeydi
açıq qalır. FinTez üçün bu qayda əsasdır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Qaydada `after_automation` bayrağı (default `false`); UI: "Başqa qaydaların dəyişikliklərində də işlə" | Mövcud qaydaların davranışı dəyişmir; admin hansı qaydanın zəncirə qoşulduğunu açıq seçir | Hamısı üçün avtomatik: REY → MAH köçürmələri birdən bütün MAH qaydalarını işə salardı, gözlənilməz nəticələr |
| Dərinlik avtomatik hadisənin payload-ında (`automation_depth`): insan/sistem = 0 (açar yoxdur), onların hadisəsində işləyən qayda = 1, 1-də işləyən qayda = 2 | Zəncirin uzunluğu hadisənin özündə saxlanır, növbədən keçəndə itmir; `events` cədvəli dəyişmir, köhnə kod geri qaytarılanda da hadisə yaza bilir | `events`-də ayrıca sütun: miqrasiyanı geri qaytaranda cari kodun hadisə yazması pozulur; kontekstdə saxlamaq: hadisə işə (job) çevrilir, kontekst itir |
| Yalnız dərinliyi 1 olan avtomatik hadisələr bayraqlı qaydalara çatır; 2 heç bir qaydanı işə salmır | Dövrə mümkün deyil: ən çox iki qayda ardıcıl işləyir | Daha dərin zəncir (məs. 3): ehtiyac yoxdur, səhv qurulmuş qaydalarda zərər artır |
| Hadisəni yazan qayda öz hadisəsində işə düşmür | Bayraqlı qayda insan dəyişikliyində işləyib öz yazısında ikinci dəfə işləməsin | — |
| Webhook-lar və bildirişlər dəyişmir | Onlar əvvəldən avtomatik hadisələri də alırdı | — |

## Nəticələr

- Miqrasiya 00064: `automation_rules.after_automation` (sabit default ilə, yalnız metadata).
- Webhook-lara və chat-a gedən məlumatda `automation_depth` yoxdur (oxunanda silinir); aktivlik lentində və audit ixracında
  avtomatik hadisənin payload-ında görünür.
- API: qaydada `after_automation` (POST/PATCH/GET); `null` qəbul edilmir. Audit `automation_rule.updated` bayrağı da yazır.
- FinTez prod: "MAH: üçü işarəli olanda Tamamlandı" qaydasında bayraq açılır. Bu qayda `changed` şərti işlətmir, ona
  görə köçürülən `poa` ilə də, insanın dəyişikliyi ilə də eyni işləyir.
- Köhnə avtomatik hadisələrdə açar yoxdur (dərinlik 0) və əvvəlki kimi heç bir qaydanı işə salmır.
