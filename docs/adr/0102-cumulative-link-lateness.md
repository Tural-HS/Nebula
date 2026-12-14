# ADR-0102: Kumulyativ risk — ödəniş gecikmə tarixçəsini silmir

- Status: Qəbul edilib (2026-12-14: güzəşt və "Ödədi" ilə dövrün bitməsi [ADR-0120](0120-late-grace-and-risk-project.md) ilə əlavə olunub)
- Tarix: 2026-12-10
- Əsas: [ADR-0089](0089-linked-overdue-risk.md) (bağlı layihənin gecikməsi, risk sütunu), [ADR-0030](0030-formula-fields.md) (düstur sahələri), [ADR-0055](0055-cycle-due-dates.md) (aylıq bağlanış və son tarixlər)

## Kontekst

ADR-0089-dakı risk (`@link_overdue`) yalnız **indi açıq olan** MAH kartının gecikməsini göstərir. Müştəri ödəyən
kimi kart "Tamamlandı" olur və risk 0-a düşür. FinTez istəyir ki, risk müştərinin bütün müqavilə tarixçəsini əks
etdirsin: ödəniş riski sıfırlamasın, hər yeni gecikmə əvvəlkilərin üstünə gəlsin.

MAH-da hər müştəri üçün **bir kart** var. Aylıq bağlanış (ADR-0055) həmin kartın statusunu və son tarixini hər ay
yeniləyir, ona görə köhnə ayın gecikməsi kartın özündə qalmır. Kartın nə vaxt ödənildiyi də ayrıca saxlanmırdı.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Yeni daxili dəyər `@link_late_total`: bağlı layihədə eyni dəyərli canlı kartların **bütün dövrləri üzrə gecikmə günlərinin cəmi**. `@link_overdue` dəyişmir | Köhnə məna ("indi nə qədər gecikir") başqa yerlərdə də lazımdır; ikisi bir düsturda da işlədilə bilər (`@link_late_total - @link_overdue`) | `@link_overdue`-nin mənasını dəyişmək: mövcud düsturlar xəbərsiz başqa rəqəm göstərərdi |
| Dövr = kart + son tarix. Yeni cədvəl `item_late_periods (item_id, due_date, days_late)` | Kart aylıq bağlanışla təkrar istifadə olunur; son tarix dövrü ayırır (`item_overdue_marks` ilə eyni açar) | Kart başına bir rəqəm: aylıq bağlanışdan sonra itərdi |
| Dövr gecikmiş bitəndə gün sayı **dondurulur**: açıq (todo / in_progress) kart son tarixi workspace-in bu günündən əvvəl ikən (a) "done" statusuna keçir (ödənildi) və ya (b) açıq qalıb **aylıq dövrdən** (ADR-0055: bağlanış və ya daşınmış kartın ödənişdən sonrakı "roll"-u) növbəti son tarixi alır. Dövr kodu öz yazmalarını `nebula.cycle_write` ilə işarələyir | Ödəniş riski azaltmır; ödənilib, amma portal qeydi gözləyən kart növbəti aya keçəndə də gecikmə itmir | Yalnız ödənişdə yazmaq: "roll" ilə keçən gecikmə itərdi |
| Son tarixin **əl ilə** dəyişməsi heç nə dondurmur: bu, eyni dövrün düzəlişi və ya təxiridir, gecikmə yeni tarixə görə sayılır | Prod yoxlaması (2026-12-10): idxaldan sonrakı əl ilə düzəlişlər iki müştəriyə 17 və 25 yalançı gün yazardı | Hər son tarix dəyişikliyini saymaq: məlumat düzəlişi riski süni artırardı; təxir gecikməni gizlədə bilər, amma bu, açıq qərardır və auditdə görünür |
| "Ləğv edildi" statusuna keçid heç nə yazmır | Ləğv olunmuş ödəniş müştərinin gecikməsi deyil | Ləğvi də saymaq: səhv yaradılmış kart riski artırardı |
| Eyni dövr ikinci dəfə gecikmiş bitəndə (yenidən açılıb bağlanıb) **böyük** rəqəm qalır, toplanmır | Eyni ay iki dəfə sayılmamalıdır | — |
| Cari dövr: açıqdırsa indiki gecikmə günü, artıq yazılıbsa ikisindən böyüyü | Ödənilib, amma hələ növbəti son tarixi almayan kart öz gecikməsini saxlayır | — |
| Yazan yer **DB trigger-idir** (`items_late_period`, miqrasiya 00070), yalnız status və ya son tarix dəyişəndə işləyir | Kart çox yolla dəyişir (redaktə, toplu redaktə, idxal, aylıq bağlanış, qaydalar); ADR-0089-dakı kimi hamısını tutan tək yer | Hər yazma yolunda Go kodu: bir yol unudular |
| Keçmiş: miqrasiya eyni qaydanı `item.updated` audit hadisələrinin üzərində təkrar oynadır (`changes.status_id`, `changes.due_date` və `snapshot`) | Tarixçə audit jurnalında var; test trigger-in yazdığı ilə doldurmanın eyni olduğunu yoxlayır | Keçmişi boş başlatmaq: indiki gecikmələr itərdi |
| Hesablama mövcud bağlı sorğunun yerinə bir sorğudur: həm `@link_overdue`, həm `@link_late_total` (indeks: `items_fields_idx`, cədvəlin əsas açarı) | Əlavə sorğu yoxdur, keçid daxilində yadda saxlanılır | — |
| Boş qaydası `@link_overdue` ilə eynidir: kart yoxdursa və ya uyğunlaşdırma dəyəri boşdursa boş, gecikmə yoxdursa 0 | ADR-0089 | — |
| Rəng pillələri sahəyə aiddir və dəyişmir: FinTez üçün `[3, 15]` qalır | İstifadəçinin qərarı (2026-12-10) | Cəmə görə yüksək hədlər: sonra Ayarlarda dəyişmək olar, kod lazım deyil |

### Nümunə

Kart 10 gün gecikib ödənilir → risk 10 (əvvəl 0 olurdu). Növbəti ay 4 gün gecikir → 14. Ödəyəndə yenə 14 qalır.

### Bilinən məhdudiyyətlər

- Tarixçə yalnız audit hadisələrində olanı bilir: FinTez üçün 2026-11-25 (idxal) və sonrası. Artıq "Tamamlandı"
  statusunda idxal olunmuş kartların əvvəlki gecikməsi məlum deyil və 0 sayılır.
- Gecikmə status "done" olanda bitir, yəni FinTez-də ödəniş **və** portal qeydi bitəndə. Yalnız "ödənildi" işarəsi
  qoyulub status açıq qalırsa, gecikmə günləri hələ artır (ADR-0089 ilə eyni qayda).
- Silinmiş kartın tarixçəsi sayılmır (kart sayılmadığı kimi).
- Cəm zamanla böyüyür: `[3, 15]` hədləri ilə hər ay 2 gün gecikən müştəri 8 aya "Yüksək" olur. Bu, istənilən
  davranışdır; hədlər Ayarlar → Sahələr-dən dəyişdirilir.

## Nəticələr

- Miqrasiya 00070: yeni cədvəl, trigger və keçmişin doldurulması. Geri qayıdanda cədvəl silinir; köhnə kod
  `@link_late_total`-ı tanımır və belə düsturun dəyərlərini olduğu kimi saxlayır.
- API: dəyişiklik yoxdur, yalnız düsturda yeni daxili dəyər. Bağlı layihənin trigger-i (00061) status və son tarix
  dəyişikliyində yenidən hesablamanı artıq başladır.
- UI: düstur redaktorundakı ipucu 4 dildə `@link_late_total`-ı izah edir.
- FinTez: deploydan sonra REY-in `risk` düsturu audit olunan API ilə `@link_overdue` → `@link_late_total` dəyişdirilir
  (link və pillələr eyni qalır).
