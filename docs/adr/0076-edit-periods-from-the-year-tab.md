# ADR-0076: İl sekməsindən birbaşa redaktə

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0075](0075-year-tabs-above-the-table.md)

## Kontekst

ADR-0075-də REY-in il sekmələri SIG polislərini yalnız göstərirdi; dəyişmək üçün SIG qeydini açmaq lazım idi.
FinTez Excel-dəki kimi xanaya yazmaq istəyir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| İl sekməsində xanaya basanda qeydin pəncərəsindəki eyni redaktor (FieldEditor) açılır; dəyər SIG qeydinə adi `PATCH` ilə yazılır | Yeni API yoxdur: icazələr, təsdiq, tarixçə, avtomatlaşdırma eynilə işləyir | Ayrıca "REY-dən yaz" API: hüquq və qaydaları təkrarlamaq lazım olardı |
| Hər xananın versiyası dövr cədvəlinin cavabındadır; başqası dəyişibsə ziddiyyət xəbərdarlığı çıxır və cədvəl yenilənir | Kiminsə dəyişikliyi üstünə yazılmır | — |
| Mətn və rəqəm Enter və ya kənara basanda, seçim seçiləndə yazılır; Esc ləğv edir | Qeydin pəncərəsi ilə eyni davranış | — |
| Düstur və arxiv sahələri redaktə olunmur; qrupun əvvəlindəki ↗ qeydi açır | Tam qeyd lazım olanda | — |
| Olmayan dövrü ("—") buradan yaratmaq yoxdur | Dövrlər yeniləmə ilə yaranır (ADR-0073) | — |

## Nəticələr

- API: dövr xanalarına `version` əlavə olundu. Bazada dəyişiklik yoxdur.
