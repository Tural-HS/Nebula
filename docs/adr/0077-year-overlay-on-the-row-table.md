# ADR-0077: İllər cədvəlin quruluşunu dəyişmir (sütun xəritəsi)

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0075](0075-year-tabs-above-the-table.md), [ADR-0076](0076-edit-periods-from-the-year-tab.md)

## Kontekst

ADR-0075-in il sekmələri ayrıca, qruplu cədvəl açırdı. FinTez istədi ki, "Lizinq Reyestri" cədvəli **eyni
qalsın**: "1-ci il" indiki cədvəldir, "2-ci il"-də eyni sütunlar, eyni düzülüş, yalnız sığorta sütunlarının içi
növbəti ilin məlumatı ilə dəyişir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `periods.map`: hər giriş sətrin öz sütununu (məs. `kasko_end`), qrupu (KASKO/İcbari) və dövr qeydinin sahəsini (`policy_end`) bağlayır | Cədvəlin sütunları, sırası, görünüşü toxunulmaz qalır | Ayrıca qruplu cədvəl (ADR-0075): istənmədi |
| Xəritə varsa: "Əsas cədvəl" sekməsi yoxdur, susmaya görə "1-ci il"; hər ildə xəritədəki xanalar həmin ilin dövr qeydindən göstərilir və ora yazılır (ADR-0076), qalan xanalar sətrin özünündür | Tək mənbə: sığorta məlumatı yalnız SIG-dədir | 1-ci ildə REY-in öz sahələrini göstərmək: REY və SIG ayrışardı |
| Dövr yoxdursa "—"; dövr cədvəli yüklənənə qədər "…" | 2-ci ildə bir anlıq 1-ci ilin dəyəri görünməsin | — |
| Xəritəsiz konfiqurasiya əvvəlki kimi işləyir | Geriyə uyğunluq | — |

## Nəticələr

- Bazada dəyişiklik yoxdur (`periods` jsonb-dir).
- Məhdudiyyət: xəritədəki sütunlarda sıralama və filtr hələ sətrin öz (REY) dəyərinə görə işləyir, il dəyərinə
  görə yox.
- FinTez REY: 13 sütun xəritələnir (şirkət, dəyər, məbləğ, müddət, franşiza, KASKO №/başlanğıc/bitmə/status, MD;
  İcbari şirkət/bitmə/status).
