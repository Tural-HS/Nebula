# ADR-0075: Cədvəlin üstündə illər (REY-də sığorta illəri)

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0073](0073-renewal-on-done.md), [ADR-0074](0074-renewal-archive-and-period-tabs.md)

## Kontekst

Sığorta dövrləri SIG layihəsində ayrıca qeydlərdir (ADR-0073). FinTez Excel-dəki kimi işləmək istəyir: REY
reyestrinin üstündə "1-ci il", "2-ci il" sekmələri, hər birində icarələr və həmin ilin sığorta məlumatı; SIG isə
arxada anbar kimi qalır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihə qaydalarında `periods`: dövrlərin layihəsi (SIG), qruplaşdırma üçün seçim sahəsi (Sığorta növü) və hər qrupda göstərilən sütunlar (ən çox 12) | Ümumi: istənilən "sətir + illik qeydlər" cütü | REY-ə illik sahələr: illər artdıqca sahə əlavə etmək lazımdır |
| `GET /projects/{p}/periods`: sətirlərə "əlaqəli" keçidlə bağlı dövr qeydləri, hər biri öz yeniləmə zəncirindəki yeri ilə (il = sələflərin sayı + 1) | İl hər icarə üçün öz zəncirinə görə sayılır, təqvim ilinə görə yox | Təqvim ili: icarələr müxtəlif aylarda başlayır |
| Sekmələr: "Əsas cədvəl", "1-ci il", "2-ci il"… (ən çox olan zəncirə qədər); il sekməsində eyni sətirlər, hər qrup üçün sütun dəstəsi; tarix xanaları ADR-0072 rəngləri ilə | Excel-dəki "1-ci il / 2-ci il" görünüşü | — |
| Bu mərhələdə xanalar yalnız göstərilir; basanda dövrün qeydi (SIG) açılır | Kiçik, təhlükəsiz addım; redaktə növbəti mərhələdir | Birbaşa redaktə: başqa layihənin qeydini cədvəldən yazmaq ayrıca iş tələb edir |
| SIG-i görə bilməyən istifadəçi sekmələri boş görür | Görünürlük qaydaları pozulmur | — |
| SIG arxivlənmir | Arxivlənmiş layihədə xatırlatma və yeniləmə işləmir | — |

## Nəticələr

- Miqrasiya 00054: `project_rules.periods`.
- FinTez REY: `periods = {project: SIG, group_field: policy_kind, columns: şirkət, dəyər, məbləğ, №, başlanğıc, bitmə, status, MD, qalıq}`.
- Növbəti mərhələ: il sekməsindən xanaları birbaşa redaktə etmək.
