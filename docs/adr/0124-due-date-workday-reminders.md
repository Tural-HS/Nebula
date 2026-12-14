# ADR-0124: Son tarixdən iş günü ilə xatırlatma

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Miqrasiya: yoxdur
- Əsas: [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) (tarix xatırlatmaları),
  [ADR-0070](0070-reminder-mail-to-one-address.md) (xatırlatma maili), [ADR-0071](0071-date-reminder-renewal-status.md) (status sahəsi),
  [ADR-0055](0055-cycle-due-dates.md) (dövrün son tarixi və "ödənib" sahəsi), [ADR-0027](0027-working-day-calendar.md) (iş təqvimi)

## Kontekst

MD ödəniş reyestridir: 10 aylıq ödəniş (təsisçi kreditləri, təchizatçı qaimələri, bank kreditləri, server hesabı).
Aylıq dövr hər kartın **son tarixini** (`due_date`) `payment_day` sahəsinin günündən hər ay yeni aya keçirir
(ADR-0055), "Ödədi" (`paid`) hər ay təmizlənir.

İstifadəçi qaydası (2026-12-14): "qaimə açmaq — 2 gün qabaq, bazar günlərini nəzərə almaq". Yəni son tarixdən
**2 iş günü** əvvəl xatırlatma gəlsin; bazar iş günü deyil.

Mövcud xatırlatmalar (ADR-0069) bunu ifadə edə bilmirdi:

1. Yalnız **tarix sahəsinə** baxırdı, kartın öz son tarixinə yox (MD-də aylıq tarix məhz son tarixdir).
2. Yalnız **təqvim günü** sayırdı: "2 gün əvvəl" bazar ertəsi ödəniş üçün şənbə, çərşənbə axşamı ödəniş üçün
   bazar günü (heç kim işləmir) olardı.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Xatırlatma qaydasına yeni hədəf: `field: "due_date"` — kartın **öz son tarixi**. Layihədə ən çox bir dəfə | Dövr son tarixi hər ay keçirir; ayrı sahəyə köçürmək lazım deyil. `"due_date"` dəyəri artıq `issue_document`-in `start_from`-unda eyni mənadadır (ADR-0106) | Son tarixi tarix sahəsinə kopyalayan qayda: iki mənbə, sinxron pozula bilər |
| Yeni seçim: `workdays: true` — `days` **workspace-in iş təqvimi** ilə sayılır (həftəsonu günləri, bayramlar sayılmır, köçürülmüş iş günü sayılır). Bütün xatırlatmalarda işləyir (tarix sahələrində də); yoxdursa əvvəlki kimi təqvim günü | Təqvim artıq var və Ayarlar → Təqvim-də idarə olunur (ADR-0027). FinTez-də həftəsonu yalnız bazardır və bayramlar yüklənib (ADR-0068): "bazar nəzərə alınsın" + bayramlar da avtomatik | `workspaces.overdue_digest_days_off`-u istifadə etmək: o "istirahət günü də xülasə göndər" ayarıdır, hansı günün istirahət olduğunu demir. Ayrıca "yalnız bazar" ayarı: təqvimlə ziddiyyət, ikinci mənbə |
| Xatırlatma günü = son tarixdən əvvəlki **N-ci iş günü**. Hesab: bu gün üçün "üfüq" = bu gündən sonrakı N-ci iş günü; son tarixi bu gündən üfüqə qədər olan kartlar xatırladılır | Xatırlatma günü ≤ bu gün ⇔ son tarix ≤ üfüq (test bütün günlər üçün yoxlayır). Bir dəfə hesablanır, SQL dəyişməz qalır | Hər kart üçün geri sayma: SQL-də bayramlarla mümkün deyil, Go-da hər kartı oxumaq lazım olardı |
| Nümunə (2 iş günü, yalnız bazar istirahət): son tarix **bazar ertəsi → cümə**, **çərşənbə axşamı → şənbə** (2 gün əvvəl bazar düşür, bir gün əvvələ keçir), çərşənbə → bazar ertəsi; 31.12 və 01.01 bayramdırsa 04.01 (bazar ertəsi) ödənişi 30.12-də | İstifadəçinin "bazar düşərsə bir gün əvvəl" qaydası iş günü saymasının nəticəsidir | Təqvim günü + bazar düşərsə bir gün əvvəl: bazar ertəsi ödəniş şənbə (1 iş günü əvvəl) olardı; "2 iş günü" deyil |
| **Gecikmiş xatırlatma da gəlir:** qayda saxlananda (və ya planlayıcı dayanıbsa) xatırlatma günü keçib, son tarix hələ gəlməyibsə, növbəti işləmədə gəlir; son tarixin özü (0 gün) də daxildir. Keçmiş son tarix xatırladılmır | Qaydanı bu gün yandırmaq sabah ödənişi itirməməlidir. Gecikmiş kartlar üçün artıq "Gecikir" bildirişi və xülasə var | Yalnız dəqiq gündə: yandırılan gün ilk xatırlatmalar itərdi |
| Son tarix xatırlatması **bağlı** (done/canceled) və **ödənmiş** kartlara getmir: ödənib sahəsi layihənin aylıq dövrünün `paid_field`-idir (MD-də `paid`) | Vaxtından əvvəl ödənmiş qaimə üçün xatırlatma səs-küydür. Sahə artıq dövrdədir, ikinci ayar lazım deyil (ADR-0120 ilə eyni) | Yeni "ödənib" ayarı: eyni məna iki yerdə |
| Son tarix xatırlatmasında **status sahəsi və yeniləmə yoxdur** (server 422 qaytarır, UI göstərmir) | Tarixi dövr özü keçirir; ADR-0071/0073 yeniləməsi tarix sahələri üçündür | — |
| **Hər son tarix üçün bir dəfə**: mövcud `date_reminder_runs` (`item_id, field_key = 'due_date', due`) cədvəli, `ON CONFLICT DO NOTHING` — bir neçə replika eyni anda işləsə də bir dəfə. Dövr tarixi növbəti aya keçirəndə yeni tarix = yeni xatırlatma | Mövcud işarə mexanizmi, yeni miqrasiya lazım deyil | Yeni cədvəl: eyni iş |
| Kanallar dəyişmir: layihənin (və ya `remind_project`-in) görə bilən üzvlərinə tətbiqdə bildiriş, `remind_email` varsa bir mail, `item.date_reminder` webhook-ları. Mail və chat-da sahə adı **"Son tarix"** | ADR-0069/0070 ilə eyni | — |
| UI: Ayarlar → Layihə → Qaydalar → Tarix xatırlatmaları: sahə siyahısında "Son tarix (ödəniş günü)", günün yanında "gün əvvəl / iş günü əvvəl" seçimi | Mövcud ekran; az/en/ru/tr | — |

## Nəticələr

- Köhnə qaydalar dəyişmir: `workdays` yoxdursa, təqvim günü; JSON-da yalnız `true` olanda yazılır.
- Təqvimdə bayram əlavə edilsə/silinsə, növbəti işləmə yeni təqvimlə hesablayır. Artıq göndərilmiş xatırlatma
  geri alınmır.
- Bazar günü də planlayıcı işləyir: şənbə göndərilənlər təkrar getmir, yeni heç nə əlavə olunmur (üfüq dəyişmir).
- MD-də yandırma: yerləşdirmədən sonra bir dəfəlik alət (əvvəl dry-run) MD qaydalarına
  `{"field": "due_date", "days": 2, "workdays": true}` əlavə edir, audit olunan `SaveProjectRules` ilə.
