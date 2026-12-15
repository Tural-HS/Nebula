# ADR-0127: Tələb göstəriciləri paneli (admin) və "Göstəricilərim"

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: yoxdur
- Əsas: [ADR-0126](0126-tracked-member-requests.md) (izlənən tələblər), [ADR-0119](0119-member-requests.md) (məxfilik: admin mətni görmür)

## Kontekst

ADR-0126 hər tələbin son tarixini, mərhələlərini və gecikməsini dəqiqəsinə qədər saxlayır. Rəhbərlik bu məlumatı
əməkdaş üzrə, seçilmiş dövr üçün görmək, kimin tələblərinə baxmaq və Excel-ə çıxarmaq istəyir. Əməkdaş isə öz
göstəricilərini görməlidir, başqalarınınkını yox (istifadəçi 2026-12-15 tövsiyəni təsdiqlədi). Bal hesabı
(60/20/20) ADR-0128-dədir; bu panel yalnız ölçülən rəqəmləri göstərir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Panel — iş yeri ayarlarında "Tələb göstəriciləri" (`/w/{ws}/settings/request-stats`), **yalnız admin/sahib** (UI və API: `GET /workspaces/{ws}/member-requests/stats`, admin+) | Göstəricilər insan haqqında həssas məlumatdır | Hamıya açıq reytinq: komanda daxilində təzyiq, ADR-0119 məxfiliyinə zidd |
| **Dövr**: bu həftə (bazar ertəsi–bazar), bu ay (standart) və ya seçilmiş aralıq (ən çox 400 gün). Günlər iş yerinin saat qurşağında (FinTez: Asia/Baku) | Həftəlik iclas və aylıq hesabat üçün | Yalnız sabit dövrlər: rüb/xüsusi hesabat mümkün olmazdı |
| Sətir — **tələbi alan** əməkdaş (hər aktiv, qonaq olmayan üzv; sıfırlarla da). Sütunlar: gələn (dövrdə göndərilən), həll edilən (dövrdə həll olunan), açıq və indi gecikən (dövrdən asılı deyil, indiki vəziyyət), **vaxtında həll %**, ilk reaksiya və həll müddəti — **median və orta**, iş saatı ilə (s:dd). Sonda "Cəmi" sətri. Hər başlıq üzrə sıralanır | Gecikmə alanın məsuliyyətidir; median tək uzun tələbin orta göstəricini təhrif etməsinə qarşı | Yalnız orta: bir "unudulmuş" tələb hamısını pozar; göndərən üzrə: göndərmək iş deyil |
| **Vaxtında həll %** = vaxtında (gecikməsiz və ya üzrlü) ÷ həll edilən. Həll edilən yoxdursa "—" | ADR-0126-dakı gecikmə qeydi və adminin üzrü birbaşa istifadə olunur | Açıq tələbləri də bölünənə qatmaq: hələ bitməmiş işi cəzalandırar ("indi gecikən" ayrıca sütundur) |
| **İlk reaksiya** = göndərilmədən qəbula, ilk cavaba və ya həllə (hansı tezdirsə) qədər iş vaxtı. **Həll** = göndərilmədən həllə qədər iş vaxtı **mənfi gözləmə fasilələri** | "Açıldı" reaksiya deyil; gözləmə alanın əleyhinə sayılmır (ADR-0126) | Təqvim saatı: gecə/bazar günü sayılar |
| Yenidən açılıb təkrar həll edilən tələb son həll vaxtı ilə sayılır; yenidən açılma sayı (`reopened`) cavabda var (keyfiyyət, ADR-0128) | Bir tələb bir dəfə sayılır | Hər həlli ayrıca saymaq: yenidən açma "həll edilən"i şişirdər |
| Əməkdaşın adına klik → onun dövrdəki tələbləri (ən çox 1000): növ, tərəflər, status, göndərildi, son tarix, ilk reaksiya, həll, gecikmə və səbəb, fasilələr və **dəqiqəlik tarixçə**. Admin gecikməni burada **üzrlü sayır** və ya geri alır. **Tələbin mətni yoxdur** (API də qaytarmır); "Tələbi aç" linki yalnız adminin özü tərəf olduqda görünür | ADR-0119: admin mətni oxumur, yalnız vaxtları görür | Mətni göstərmək: məxfiliyi pozar |
| **Excel ixracı** (`GET …/stats/export?from&to&lang`, .xlsx): panelin cədvəli UI dilində (az/en/tr/ru), vaxtlar s:dd, "Cəmi" sətri. Hücrələr formula inyeksiyasına qarşı zərərsizləşdirilir (mövcud `tableexport`) | Hesabat üçün | CSV: Azərbaycan hərfləri və rəqəm formatı Excel-də problem yaradır |
| Əməkdaş "Tələblərim → Göstəricilərim"-də **yalnız öz** sətrini görür (`GET …/stats/me`, üzv+; başqasının ID-si qəbul olunmur) | Şəffaflıq: əməkdaş özünü rəhbərin gördüyü kimi görür | Heç göstərməmək: əməkdaş qiymətləndirməni bilməzdi |
| Yalnız izlənən tələblər (ADR-0126) sayılır; köhnə tələblər panelə düşmür | Köhnələrin son tarixi yoxdur | — |

## Nəticələr

- Miqrasiya yoxdur: hamısı ADR-0126 cədvəllərindən hesablanır (`member_requests_ws_created_idx`, `member_requests_due_idx`).
  Bir sorğu dövrə toxunan tələbləri, ikincisi onların fasilələrini oxuyur; yüzlərlə tələb üçün millisaniyələr.
- Admin panelə baxanda audit qeydi yazılmır (oxumadır); üzrlü sayma ADR-0126-dakı kimi audit olunur.
- Rəqəmlər iş yerinin indiki iş saatı və təqvimi ilə hesablanır: iş saatı dəyişsə köhnə dövrün vaxtları da dəyişir
  (gecikmə dəqiqələri isə həll anında yazıldığı kimi qalır).
- Sınaq ayı: ilk ay rəqəmlər yalnız müşahidə üçündür; qaydalar lazım olsa düzəldilir.
