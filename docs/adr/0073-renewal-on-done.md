# ADR-0073: "Görüldü" seçiləndə növbəti dövrün qeydi (avtomatik yeniləmə)

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0071](0071-date-reminder-renewal-status.md), [ADR-0072](0072-renewal-date-colours-and-choice-chips.md)

## Kontekst

FinTez lizinqdə sığortanı illər üzrə aparır (Excel: "1-ci il", "2-ci il"). REY-də hər icarənin bir dəst KASKO
sahəsi var idi: ikinci il üçün yer yox idi, köhnə ilin məlumatı yeni il yazılanda itirdi. Qərar: hər sığorta
dövrü ayrıca qeyd olur, ayrıca "Sığorta" (SIG) layihəsində, icarəyə keçidlə bağlı. FinTez istədi ki, yeniləyəndə
növbəti ilin qeydi **avtomatik** yaransın.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Statuslu xatırlatma qaydasına `renew_from` (dövrün başlanğıc tarixi) və `renew_clear` (yeni dövrdə boş qalan sahələr) | Ümumi mexanizm: sığorta, texniki baxış, lisenziya | SIG-ə xüsusi kod: yalnız bir hal üçün |
| Status `done` olanda planlayıcı (hər dövrdə, xatırlatmalardan əvvəl) eyni layihədə yeni iş yaradır: başlıq, növ, icraçı və sahələr köçürülür; status sahəsi, `renew_clear` və düstur sahələri köçürülmür | Yenilənmə bir kliklə | Hadisəyə (item.updated) bağlamaq: təkrar cəhd və yarış halları çətin; planlayıcı onsuz da hər dəqiqə işləyir |
| Yeni dövr: başlanğıc = köhnə bitmə; bitmə = köhnə bitmə + dövrün uzunluğu (tam aylardırsa ay ilə, yoxsa gün ilə; başlanğıc yoxdursa 1 il) | 04.12.2025–04.12.2026 → 04.12.2026–04.12.2027; 2 illik və 6 aylıq polislər də düz gedir | Həmişə 1 il: 2 illik polislər səhv olardı |
| Hər iş + tarix sahəsi üçün yalnız bir dəfə (`date_renewals`), status sonra nə olursa olsun | Görüldü → Gözləyir → Görüldü ikinci qeyd yaratmır | — |
| Yeni qeyd köhnəyə və köhnənin başqa layihələrdəki "əlaqəli" keçidlərinə (məs. REY icarəsi) bağlanır | Tarixçə və icarə ilə əlaqə qalır | — |
| Ləğv edilmiş işlər yenilənmir; köçürmə xətası (məs. sahə məcburi oldu) qeydi "yenilənib" sayır, hər dəqiqə təkrar cəhd etmir | Sonsuz xəta dövrü olmur | — |

## Nəticələr

- Miqrasiya 00053: `date_renewals`.
- Ayarlar → layihə qaydaları → Tarix xatırlatmaları: "Yeniləmə" (başlanğıc sahəsi) və "Yeni dövrdə boş qalsın".
- FinTez: SIG layihəsi; REY-dəki KASKO və İcbari məlumatları SIG-ə köçürülür, REY xatırlatmaları SIG-ə keçir.
