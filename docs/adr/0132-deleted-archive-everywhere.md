# ADR-0132: Hər layihədə "Silinənlər arxivi" və bərpa

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Əsas: [ADR-0021](0021-subtasks.md), [ADR-0028](0028-item-links-and-watchers.md), [ADR-0110](0110-strict-cancel.md), [ADR-0121](0121-removed-archive-and-deleted-numbers.md), ADR-0131

## Kontekst

1. "Silinənlər arxivi" düyməsi (ADR-0121) yalnız ciddi layihələrdə (məs. etibarnamə, reyestr) var idi. Orada "Sil"
   qeydi "Silindi" (ləğv) statusuna keçirir və arxiv həmin statusdakı qeydlərin siyahısıdır.
2. Qalan layihələrdə "Sil" qeydi yumşaq silir (`items.deleted_at`). Belə qeydi interfeysdə heç kim görmürdü, səhvən
   silinəni qaytarmaq olmurdu.
3. İstifadəçi (2026-12-15): "Silinənlər arxivi düyməsi hər cədvəldə olsun".

## Qərarlar

| Qərar | Səbəb |
|---|---|
| Düymə hər layihənin başlığında, eyni yerdədir, yalnız adminə görünür | İstifadəçi istəyi; silinənlər əvvəldən də yalnız adminlərin işidir (ADR-0121) |
| Ciddi layihədə düymə əvvəlki kimi ləğv edilənlərin siyahısını açır (`category=canceled`) | Orada yumşaq silmə yoxdur (ADR-0110), davranış dəyişmir |
| Qalan layihələrdə arxiv ayrıca, yalnız oxunan siyahıdır (`?deleted=1`): qeyd, növ, status, kim sildi, nə vaxt. Ən son silinən birinci, 200-lük səhifələr | Qeyd kartı silinmiş qeydi açmır (404), ona görə arxiv öz cədvəlidir |
| "Bərpa et" yalnız admin üçündür, təsdiq dialoqu ilə; hər bərpa `item.restored` hadisəsidir (`deleted_at` ilə) | Audit; silmə kimi geri qaytarma da izlənir |
| API: `GET …/items/deleted?after=&limit=`, `POST …/items/{number}/restore` (admin) | Mövcud bərpa yolu yox idi; layihə bərpası (ADR-0039) kimi ayrıca endpoint |
| Qeyd öz nömrəsi ilə qayıdır | Nömrə `(project_id, number)` üzrə unikaldır və silinəndə boşalmır |
| Silmənin etdikləri geri qayıtmır: əlaqələr (ADR-0028, `link.removed`), alt tapşırıqların ayrılması (ADR-0021) və buraxılmış sənəd nömrəsi (ADR-0121) | Bunlar ayrıca, audit olunmuş dəyişikliklərdir; nömrə artıq başqa sənədə verilmiş ola bilər |
| Növün iş axını silinmədən sonra dəyişibsə, status iş axınının ilk statusuna qayıdır və hadisədə yazılır | Silinmiş qeydlər iş axınının dəyişməsinə mane olmur (`itemtypes.go`) |
| Ciddi layihədə bərpa 409 `strict_cancel_no_restore` | Ciddi rejim yandırılmazdan əvvəl silinmiş qeydlər sayğaclara qarışmasın |
| Passiv vəziyyət (ADR-0131) bərpada dəyişmir | Üç ayrı şey: aktiv, passiv arxiv (filtr), silinənlər arxivi (düymə) |

## Nəticələr

- Silinmiş qeydlər əvvəlki kimi bütün siyahılardan, sayğaclardan və avtomatikadan kənardadır. Bərpa edilən qeyd
  formula valideynini yenidən hesablayır (ADR-0118) və axtarışa qayıdır (miqrasiya `00018`).
- Bərpa avtomatika qaydası işə salmır: `item.restored` qaydaların trigger siyahısında yoxdur. Chat bildirişi gedir.
- Miqrasiya yoxdur.
