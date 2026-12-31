# ADR-0131: Aktiv və passiv qeydlər

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00087
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md) (toplu dəyişiklik), [ADR-0051](0051-monthly-period-close.md) və
  [ADR-0055](0055-cycle-due-dates.md) (aylıq dövr), [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) və
  [ADR-0124](0124-due-date-workday-reminders.md) (xatırlatmalar), [ADR-0089](0089-linked-overdue-risk.md) (əlaqəli
  formula), [ADR-0097](0097-auto-issue-documents.md) (avtomatik sənəd), [ADR-0120](0120-late-grace-and-risk-project.md)
  (gecikmə və risk), [ADR-0121](0121-removed-archive-and-deleted-numbers.md) (silinənlər arxivi)

## Kontekst

Lizinq müştərisi müqaviləni bitirəndə və ya çıxanda onun qeydləri bütün layihələrdə (REY, aylıq ödənişlər, risk,
etibarnamələr) iş cədvəllərində qalırdı və avtomatika onlarla işləməyə davam edirdi: aylıq dövr ödəniş tarixini
yeniləyir, gecikmə qaydası riskə yazır, ödəniş işarələnəndə etibarnamə verilirdi. Silmək çıxış deyil: tarixçə və
sənədlər lazımdır, müştəri axtarışda tapılmalıdır. İstifadəçinin sözü (2026-12-15): hər cədvəldə müştərini aktiv və
passiv etmək olsun; passivlər əsas cədvəldə görünməsin, arxivə keçsin, amma əsas cədvəldə arxivi göstərən filtr olsun.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Hər qeydin **passiv vəziyyəti** var: `items.passive_at` (NULL = aktiv). Workflow statusu və silinmə deyil, bütün növlər üçün işləyir; geri qaytarılır ("Aktiv et") | Bir anlayış bütün layihələrdə eyni işləyir; statuslar layihədən layihəyə fərqlidir | "Passiv" statusu: hər workflow-a əlavə etmək, keçidlər və "bitib" kateqoriyası ilə qarışıqlıq; silinmə: tarixçə və axtarış itir |
| Silinənlər arxivindən (ADR-0121) **ayrıdır**: passiv qeyd silinmiş deyil, hamı onu filtr ilə görür, nömrəsini saxlayır | İkisinin mənası fərqlidir: silinən səhv qeyddir, passiv bitmiş işdir | Bir arxiv: ciddi layihədə silinənlər yalnız adminə görünür, passivlər isə hər üzvə lazımdır |
| Üzv və admin dəyişə bilər (qonaq yox). Hər dəyişiklik `item.deactivated` / `item.reactivated` hadisəsidir, versiyanı artırır | Gündəlik iş üzvlərdədir; audit hər dəyişikliyi kimin, nə vaxt etdiyini saxlayır; versiya köhnə səhifədən yazmanı dayandırır | Yalnız admin: hər bitən müştəri üçün adminə müraciət lazım olardı |
| Siyahı API-si `state=active` (default), `passive` (arxiv) və ya `all` qəbul edir. Sayğaclar, cəmlər, lövhə, təqvim, ixrac eyni filtri izləyir. Alt qeydlərin siyahısı default olaraq hamısını göstərir | Əsas cədvəl iş cədvəlidir; arxiv bir seçimlə açılır; kartdakı alt qeydlər tam qalmalıdır | Arxivi ayrıca səhifə etmək: cədvəlin bütün imkanları (sütunlar, filtrlər, ixrac) təkrar yazılmalı idi |
| Veb: cədvəlin alətlər sətrində "Vəziyyət" seçimi (Aktiv / Arxiv (passiv) / Hamısı), linkdə `?state=`; passiv qeyddə "Passiv" nişanı. Saxlanan görünüşə yazılmır | Filtr həmişə görünür (istək buydu), link paylaşılır | Filtrlər menyusunda gizlətmək: arxivi tapmaq çətin olardı |
| Linklə açılan passiv qeyd açılır, kartda "Passiv" nişanı və "Aktiv et" düyməsi. Qlobal axtarış passivləri də tapır | "Tapıla bilsin" tələbi | — |
| Passiv qeyd planlaşdırılan **bütün addımlardan çıxır**: aylıq dövrün bağlanması və snapshot-u, gündəlik son tarix addımı, tarix xatırlatmaları və illik tarixlər, yeniləmələr (ADR-0073), `item.overdue` və `item.late` (yəni riskə düşmür), gecikmə/son tarix digestləri, SLA xəbərdarlıqları, ana səhifənin "mənim işlərim" siyahısı | "Avtomatikadan çıxsın" tələbi; bitmiş müştəri üçün nə ödəniş tarixi, nə gecikmə, nə xatırlatma lazımdır | Hər qaydaya şərt əlavə etmək: adminin unutması asandır, nəticə qarışıq olur |
| Avtomatik etibarnamə (`issue_document`) passiv tetikləyici (ödəniş) və ya passiv mənbə (lizinq) üçün **heç vaxt** sənəd vermir, dəyişikliyi kim etsə də | Bitmiş müştəriyə səhvən etibarnamə verilməsi ən ciddi riskdir | Yalnız planlaşdırılan hadisələrdə dayandırmaq: əl ilə işarələnən "Ödədi" yenə sənəd verərdi |
| Planlaşdırıcının (`source = system`) hadisələrindəki qaydalar passiv qeyd üçün işləmir, hadisə passiv etmədən əvvəl növbəyə düşsə belə. İnsanın əl ilə etdiyi dəyişiklik (`item.updated`) qaydalarını işlədir (etibarnamədən başqa) | Əl ilə dəyişiklik şüurlu addımdır, onun qaydaları (məs. riskdən silmək) gözlənilir; planlaşdırılan isə passiv üçün mənasızdır | Passiv qeyd üçün heç bir qayda: ödəniş işarələnəndə riskdən silmək kimi təmizləyici qaydalar da dayanardı |
| Formula hesablanması davam edir: REY-in riski passiv ödənişlərin tarixçəsini də oxuyur | Tarixçə həqiqətdir; risk qiyməti silinmir | Passivləri formuladan çıxarmaq: müştərinin keçmiş riski itərdi |
| **Əlaqəli qeydlər**: passiv (və ya aktiv) edəndə digər layihələrdəki əlaqəli qeydlər siyahı ilə təklif olunur (hamısı işarəli), yalnız təsdiqləniləni dəyişir. Əlaqə: qeyd əlaqələri (iki istiqamət), alt qeydlər və quraşdırmanın layihələri bağladığı uyğunluq sahələri (əlaqəli formula, `copy_fields`, `issue_document` — məs. müqavilə nömrəsi), 3 addıma qədər (REY → ödəniş → risk), ən çox 200, yalnız istifadəçinin gördüyü layihələrdə | Müştəri hər layihədə ayrı qeyddir; hamısını əl ilə tapmaq çətindir; səssiz kaskad isə təhlükəlidir | Avtomatik kaskad: başqa layihədə gözlənilməz dəyişiklik; heç bir kaskad: hər layihədə ayrıca axtarış |
| Server təsdiqlənən əlaqəli qeydin həqiqətən seçimlə əlaqəli olduğunu yoxlayır (`not_linked`); bütün dəyişiklik bir tranzaksiyadır, hər qeyd öz versiyası ilə (ADR-0023 kimi: ya hamısı, ya heç biri) | Klient istənilən qeydi "əlaqəli" adı ilə göndərə bilməsin; yarımçıq kaskad qalmasın | — |
| API: `POST …/items/passive/linked` (təklif, yalnız oxuyur; seçim uzun ola bildiyi üçün POST) və `POST …/items/passive` (`{passive, items:[{number,version}], linked:[{key,version}]}`); kart da bir qeydlə eyni endpoint-i işlədir | Toplu dəyişikliklə eyni forma və xəta cavabı (`bulk_failed`, hər qeyd üçün səbəb) | `PATCH` sahəsi: kaskad və başqa layihələrin qeydləri ora sığmır |

## Nəticələr

- Yenidən aktiv edilən qeyd planlaşdırıcıya qayıdır: ödəniş tarixi keçibsə və ödənməyibsə, gecikmə hadisəsi yenidən
  yaranar və risk qaydası yeni qeyd aça bilər. Dialoq bunu deyir.
- İş sahəsi hesabatları (ADR-0041) tarixçəni göstərir və passivləri də sayır; iş siyahıları saymır.
- Avtomatika şərtində "passivdir" sahəsi yoxdur; ehtiyac olsa ayrıca qərar.
- Miqrasiya `00087` yalnız sütun əlavə edir (metadata, millisaniyəlik kilid); indeks yoxdur — layihə üzrə süzgəc min
  sətirlik cədvəldə ucuzdur. Geri qaytarma: `-- +goose Down` sütunu silir (passiv vəziyyətlər itir, audit qalır).

## Əlavə (2026-12-31, ADR-0157)

Aylıq dövrdə müqavilə layihəsi seçilibsə, müqaviləsi bağlanmış müştərinin kartını gündəlik addım özü passiv edir.
