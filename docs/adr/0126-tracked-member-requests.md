# ADR-0126: İzlənən tələblər — son tarix, iş vaxtı, mərhələlər dəqiqəsinə qədər

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00081
- Əsas: [ADR-0119](0119-member-requests.md) (üzvlər arası tələb), [ADR-0027](0027-working-day-calendar.md) (iş təqvimi),
  [ADR-0068](0068-digest-days-off-and-ahead.md) (istirahət günləri; FinTez-də yalnız bazar), [ADR-0045](0045-sla-targets.md) (SLA "riskdə"/"pozulub")

## Kontekst

FinTez "Tələblərim"-dəki tələbləri (ADR-0119) tapşırıq kimi istifadə edir. Rəhbərlik hər tələbin nəticəsini,
həll müddətini **dəqiqəsinə qədər** və əməkdaşların faiz göstəricisini görmək istəyir. Bunun üçün əvvəlcə məlumat
lazımdır: tələbin son tarixi, kim nə vaxt açdı, qəbul etdi, gözlədi, həll etdi; gecikmə səbəbi.

Sayla qiymətləndirmə (nə qədər çox tələb, o qədər yaxşı) **seçilmədi**: tapşırığı bölməyi mükafatlandırır, yük isə
əməkdaşlar arasında bərabər deyil. Əsas ölçü — **son tarixə əməl** (istifadəçi 2026-12-15 tövsiyəni təsdiqlədi:
"tövsiyənlə edək hər şeyi, sonra lazım olsa düzəlişləri edərik"). Bu ADR məlumat qatıdır; admin paneli ADR-0127,
bal hesabı ADR-0128-dir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Tələbin **növü**: "Təcili" (`urgent`) və ya "Adi" (`normal`, standart). Son tarix (`due_at`, saatı ilə) növə görə **təklif olunur**: təcili — 4 iş saatı, adi — 2 iş günü (= 2 × iş günü uzunluğu, 09:00–18:00-da 18 iş saatı). Göndərən dəyişə bilər | Hər tələbin aydın, ədalətli son tarixi olur; rəhbər istəsə daha tez/gec qoyur | Son tarixsiz: "vaxtında" ölçülə bilməz. Sabit son tarix: təcili və adi iş eyni sayılar |
| **İş vaxtı** — iş yerinin ayarı (`work_start_min`, `work_end_min`, standart 09:00–18:00, ən azı 1 saat). Saatlar iş yerinin saat qurşağında (FinTez: Asia/Baku), günlər iş təqvimindən: bazar və bayramlar sayılmır (ADR-0068). Ayar "İş təqvimi" səhifəsindədir, yalnız admin dəyişir, audit olunur | Axşam 17:00-da göndərilən "4 saatlıq" tələb gecə yarısı gecikmiş sayılmamalıdır | Təqvim saatı (24/7): gecə və bazar günü əməkdaşın əleyhinə işləyərdi |
| İş vaxtı hesabı ayrıca paketdə (`internal/worktime`): `Between(a, b)` və `Add(t, d)`, gün-gün, ən çox 10 il | Sadə, test olunan; təqvim qaydaları (`recur.Calendar`) olduğu kimi istifadə olunur | SQL-də hesab: bayram/köçürmə qaydaları təkrar yazılardı |
| Mərhələlər **hadisə kimi** saxlanılır (`member_request_events`, `timestamptz`, saniyə dəqiqliyi): göndərildi, açıldı (alanın **ilk** açması), qəbul etdi, başqa son tarix təklif etdi, təklif qəbul/rədd, son tarix dəyişdi, gözləyir, davam etdi, cavab yazdı, həll etdi, təsdiqlədi, yenidən açdı, üzrlü sayıldı (və geri), son tarix yaxınlaşır, son tarix keçdi. Ekranda dəqiqəsinə qədər iş yerinin saat qurşağında göstərilir | Tam tarixçə: admin "nə vaxt nə oldu"nu görür, ADR-0127 panelinin mənbəyidir | Yalnız son vəziyyət sütunları: təkrar addımlar (yenidən açma, bir neçə gözləmə) itərdi |
| Statuslar: `open` (göndərilib) → `accepted` → `waiting` ⇄ `accepted` → `done` (həll olunub) → `confirmed` və ya yenidən `accepted` (yenidən açıldı, `reopen_count` artır) | "Açıldı" status deyil, vaxtdır; "gözləyir" saatın dayandığı yeganə hal | Ayrıca "seen" statusu: açmaq heç nəyi dəyişməməlidir |
| **Qəbul** zamanı alan başqa son tarix **təklif edə** bilər (`proposed_due_at`); son tarix dəyişmir — göndərən qəbul edir (yeni son tarix) və ya rədd edir. Göndərən son tarixi açıq tələbdə istənilən vaxt dəyişə bilər; gözləyən təklif düşür | Alan öz son tarixini təkbaşına uzada bilsə, "vaxtında %" mənasız olar | Təklif avtomatik qüvvəyə minsin: oyun açığı |
| **Gözləmə**: alan göndərəndən məlumat gözləyəndə "Məlumat gözləyirəm" — saat dayanır, hər fasilə başlanğıcı və sonu ilə saxlanılır (`member_request_pauses`). Fasiləni alan ("Davam et") və ya göndərən ("Məlumatı verdim") bitirir; həll də bitirir. Fasilənin iş vaxtı qədər **effektiv son tarix** (`effective_due_at`) irəli çəkilir | Gözləmə müddəti alanın əleyhinə sayılmır; hər fasilənin müddəti adminə görünür (sui-istifadəni görmək üçün, ADR-0128) | Fasiləsiz: alan göndərəni gözləyərkən gecikmiş sayılardı |
| **Gecikmiş həll** üçün alan qısa **səbəb** yazmalıdır (1–1000 simvol; yoxdursa 422 `late_reason`). Gecikmə iş dəqiqələri ilə saxlanılır (`late_minutes`, effektiv son tarixdən həllə qədər). Səbəbi hər iki tərəf və admin görür; ekranda "admin görəcək" yazılıb | Rəhbər səbəbi bilməlidir; dəqiqə ilə — "1 dəqiqə" ilə "2 gün" fərqlənir | Səbəbsiz gecikmə: kontekst itir |
| Admin gecikmiş həlli **üzrlü** sayır (və geri alır): `POST /workspaces/{ws}/member-requests/{id}/excuse` (admin+). Üzrlü gecikmə vaxtında sayılır (ADR-0128). Admin tələbin **mətnini görmür** (ADR-0119 qalır): yalnız vaxtlar, tərəflər, gecikmə və səbəb | Obyektiv səbəb (bank, dövlət orqanı) əməkdaşın əleyhinə yazılmamalıdır | Üzrsüz: əməkdaşa ədalətsiz; mətni adminə açmaq: ADR-0119-un məxfiliyi pozular |
| Yenidən açma gecikmə qeydini və üzrü sıfırlayır; növbəti həll yenidən hesablanır. Təsdiqlənmiş tələb yenidən açılmır | Yenidən açılan iş əslində həll olunmamışdı; keyfiyyət göstəricisi (ADR-0128) `reopen_count`-dan gəlir | Köhnə qeydi saxlamaq: ikinci gecikmə görünməzdi |
| İzlənən tələbi göndərən yalnız alan **qəbul etməzdən əvvəl** geri götürə bilər (sonra 409) | Qəbul edilmiş/həll olunmuş tələb əməkdaşın qeydidir; silinsə statistika itər | ADR-0119-dakı kimi hər zaman: vaxtında həll edilmiş işi silmək mümkün olardı |
| Alana bildirişlər: yeni tələb (əvvəlki kimi fərqli səs + dərhal mail), **son tarix yaxınlaşır** (son tarixə qədərki iş vaxtının ¾-ü keçəndə), **son tarix keçdi**; hər biri effektiv son tarix üçün bir dəfə (son tarix dəyişsə yenidən). Gözləyən tələbə xəbərdarlıq getmir. Yoxlama dəqiqəlik tick-dədir (SLA kimi). Göndərənə: qəbul etdi, son tarix təklif etdi, məlumat gözləyir, cavab, həll; alana: təklifə cavab, son tarix dəyişdi, yenidən açıldı, təsdiqləndi, davam (kim bitirmədisə ona) | Hər tərəf öz növbəsini bilir | Hər addıma mail: səs-küy; yeni bildirişlər yalnız tətbiqdaxilidir |
| **Köhnə tələblər** (bu versiyadan əvvəl): `tracked = false`, növü "Adi", son tarixi yoxdur. Bilinən vaxtlar hadisəyə çevrilir (göndərildi, cavab, həll); açıldı/qəbul vaxtları bilinmir və **boş qalır**. Heç vaxt qiymətləndirilmir | Uydurma vaxt yazmamaq; köhnə işi yeni qaydaya görə gecikmiş saymamaq | Köhnələrə son tarix uydurmaq: ədalətsiz |

## Nəticələr

- Miqrasiya 00081: `workspaces` və `member_requests`-ə sütunlar (sabit standartla — yalnız metadata), status
  CHECK-i dəyişir (`member_requests` bir dəfə yoxlanır, yüzlərlə sətir), iki yeni cədvəl, köhnə tələblərin
  tarixçəsi doldurulur, bildiriş növləri CHECK-i genişlənir. Geri qaytarmada `accepted`/`waiting` → `open`,
  `confirmed` → `done`, yeni bildirişlər silinir.
- API (hamısı tələbin tərəflərinə, server kimin nə edə biləcəyini yoxlayır):
  `POST /me/member-requests/{id}/accept|wait|resume|confirm|reopen|proposal`, `PUT /me/member-requests/{id}/due`,
  cavabda `late_reason`; yaradanda `kind`, `due_at`; `GET /workspaces/{ws}/member-requests/due-suggestions`;
  `GET|PUT /workspaces/{ws}/calendar/work-hours` (PUT admin+).
- Hadisə payload-larında yenə mətn yoxdur; webhook və avtomatlaşdırma tələb hadisələrini eşitmir (ADR-0119).
- Mövcud iş təqvimi (2027 bayramları) yüklənməyibsə, bayram iş günü sayılır — təqvimi doldurmaq adminin işidir.
- İş saatı dəyişəndə artıq qoyulmuş son tarixlər dəyişmir; yalnız yeni tələblərə və növbəti hesablamalara təsir edir.
- Fasilə zamanı son tarix keçmiş olsa belə, həll zamanı effektiv son tarix fasilənin iş vaxtı qədər irəli çəkilir.
