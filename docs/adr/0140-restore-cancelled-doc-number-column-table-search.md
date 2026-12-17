# ADR-0140: Silinmiş sənədin bərpası, "Sənəd №" sütunu, cədvəldə hissə ilə axtarış

- Status: Qəbul edilib
- Tarix: 2026-12-17
- Miqrasiya: yoxdur
- Əsas: [ADR-0110](0110-strict-cancel.md) (ciddi ləğv), [ADR-0114](0114-strict-delete-and-type-buttons.md) ("Sil" = Silindi),
  [ADR-0132](0132-deleted-archive-everywhere.md) (Silinənlər arxivi)

## Kontekst

İstifadəçi (2026-12-17):

1. Məktubların reyestrində Muradın 106 nömrəli qeydini siliblər, onu qaytarmaq lazımdır. Belə hallar üçün adminin
   geri qaytarma hüququ olmalıdır.
2. Etibarnamələr layihəsində "#" sütununun yanında etibarnamə nömrəsinin sütunu olsun.
3. Bütün layihələrdə axtarış zəifdir: hərfləri yazdıqca uyğun gələn hər şey çıxmalıdır. "an" yazanda Anar Əliyev,
   "eli" yazanda Əliyev tapılmalıdır.

Səbəblər:

- Ciddi layihədə (ETB, RST) "Sil" qeydi "Silindi" statusuna keçirir, sənədin nömrəsini və reyestr qeydini buraxır.
  "Silinmiş qeyd geri açılmır" qaydası (ADR-0110) admin üçün də keçərli idi. Silinənlər arxivi (ADR-0132) yalnız
  ciddi olmayan layihədə silinən qeydləri qaytarırdı.
- Sənədin nömrəsi `document_issues.doc_number`-dadır, sahə deyil, ona görə cədvəldə sütun kimi seçilə bilmirdi.
- Cədvəl axtarışı köhnə `items.search` sütununda `websearch_to_tsquery('simple')` ilə işləyirdi: yalnız **tam söz**,
  hərflər qatlanmırdı (ə≠e, ı≠i). "an" heç nə tapmırdı, "eli" "Əliyev"i tapmırdı. Sahə dəyərləri (FİN, nömrə nişanı və
  s.) axtarılmırdı.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Admin ciddi layihədə "Silindi" qeydini kartdakı **"Bərpa et"** düyməsi ilə qaytarır (`POST …/items/{n}/restore-cancelled`, yalnız admin) | Səhv silinən sənəd yenidən yaradılmadan, öz nömrəsi ilə qayıdır | Bazada əl ilə düzəliş: audit izi yoxdur, hər dəfə mənə lazım olur |
| Qeyd silinməzdən əvvəlki statusuna qayıdır (audit jurnalındakı son "→ Silindi" keçidinin `from`-u) | "Təsdiqləndi" idisə, yenə "Təsdiqləndi" olur | İlkin statusa qaytarmaq: sənəd yenidən təsdiq gözləyərdi |
| Sənəd öz nömrəsini (`document.number_released` hadisəsi) və avtomatik nömrələrini (hovuzdan) geri alır. Onunla birlikdə silinən reyestr qeydləri də qayıdır | Reyestr və sənəd həmişə birlikdə olmalıdır (ADR-0110) | Yalnız sənədi qaytarmaq: reyestrdə boşluq qalardı |
| Nömrə o vaxtdan başqa qeydə verilibsə, bərpa **rədd edilir** (409 `restore_number_taken`), heç nə dəyişmir | Eyni nömrə iki sənəddə ola bilməz | Yeni nömrə vermək: sənədin çap olunmuş nömrəsi ilə uyğun gəlməzdi |
| Sənədə aid reyestr qeydi ayrıca bərpa olunmur (409 `restore_document_first`) | Sənədsiz canlı reyestr qeydi olmamalıdır | — |
| Hər bərpa `item.restored` hadisəsi, nömrə `document.number_restored` hadisəsi ilə audit jurnalına yazılır | Kim, nə vaxt qaytardı görünür | — |
| Cədvəldə yeni daxili sütun **"Sənəd №"** (`doc_number`): verilmiş sənədin nömrəsi. Sütun seçimində hər layihədə var, Excel ixracında da | ETB-də etibarnamə nömrəsi "#"-ın yanında görünür | ETB-də ayrıca sahə: nömrə iki yerdə saxlanardı |
| Cədvəl axtarışı: hər söz qeydin mətnində (başlıq, təsvir, nömrə, mətn/rəqəm sahələrinin dəyərləri) **istənilən yerdə** axtarılır, `search_fold` ilə qatlanır (ə→e, ı/İ→i, ö, ü, ğ, ş, ç). Bir neçə söz: hamısı olmalıdır, böyük hərflə `OR` isə ya biri, ya digəri (cəmi 8 sözə qədər) | "an"→Anar, "eli"→Əliyev, "baki"→Bakı | Söz başlanğıcı (prefiks) tsquery: "iyev" kimi ortadan hissəni tapmırdı; trigram indeksi: indiki həcmdə (minlərlə qeyd) lazım deyil |

## Nəticələr

- Murad 106 (ETB-94 + RST-191) admin tərəfindən kartdan "Bərpa et" ilə qaytarıla bilər (106 hələ boşdur).
- "Silindi" ciddi layihədə **üzv** üçün hələ də son vəziyyətdir. Yalnız admin bərpa edir.
- Axtarış hər sorğuda sətirləri skan edir. İndiki həcmdə (ən böyük layihə ~1 000 qeyd) bu millisaniyələrdir. Qeydlər
  on minlərlə olarsa, qatlanmış mətn üçün trigram indeksi (generated sütun + `gin_trgm_ops`) əlavə olunmalıdır.
- Böyük hərflə `OR` əvvəlki kimi işləyir ("login OR payroll"). `websearch_to_tsquery`-nin qalan sintaksisi
  ("dırnaq içində ifadə", `-söz`) cədvəl axtarışında artıq işləmir. Qlobal axtarış
  (Ctrl+K) dəyişmir: o artıq qatlanmış prefiks axtarışıdır.
