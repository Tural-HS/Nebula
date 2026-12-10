# ADR-0099: Sürücü əlavə olunanda etibarnamə

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Miqrasiya: 67 (`item_types.card_only`, əlavə 2026-12-10)
- Əsas: [ADR-0097](0097-auto-issue-documents.md) (avtomatik sənəd), [ADR-0098](0098-document-output-name-issued.md)
  (ödəniş günündən başlama)

## Kontekst

İstifadəçinin qərarları (2026-12-09):

- Əlavə sürücülər REY-də idarə olunsun. Avtomobilin kartında **"+ Sürücü əlavə et"** düyməsi olsun, sürücünün
  məlumatları bir dəfə formada doldurulsun.
- Sürücü əlavə olunan kimi etibarnamə yalnız **o sürücü üçün** buraxılsın və avtomatik təsdiqlənsin. Növbəti
  ödənişi gözləmək lazım olmasın.
- Sürücünün etibarnaməsi **müştərininki ilə eyni tarixdə** bitsin.
- Hər ay "Ödədi" → Tamamlandı olanda müştəri və bütün aktiv sürücülər üçün yenilənsin. Bu, artıq var:
  `holders: "all"`.
- Silinmiş və ya deaktiv edilmiş sürücü yenilənməsin.

## Qərar

1. **`issue_document` əməliyyatında `holders: "trigger"`.** Tetikləyici qeyd şablonun şəxs tipində
   (`holder_type_key`, məs. "Sürücü") olan alt qeyddir. Sənəd yalnız onun üçün buraxılır, mənbə qeyd isə onun
   valididir (REY qeydi).
   - Valid şablonun mənbə layihəsində olmalı və üst səviyyəli qeyd olmalıdır.
   - Sürücü ləğv statusunda olmamalıdır.
   - Şərtlər ödənmirsə, heç nə buraxılmır.
   - `match` boş qalmalıdır: mənbə valid qeyddən götürülür.
   - Təsdiq, `approved_by` və təkrarı önləmə (dedupe) `all`-da olduğu kimi işləyir.
2. **Müştəri ilə eyni müddət.** Yeni sürücünün sənədinin başlanğıcı müştərinin hazırkı (bu gün qüvvədə olan)
   sənədinin başlanğıcı olur, ona görə hər iki sənəd eyni gündə bitir. Müştərinin qüvvədə olan sənədi yoxdursa,
   sənəd bu gündən başlayır (+ `valid_months`). `start_on` verilibsə, ondan istifadə olunur.
3. **Ləğv edilmiş sürücü yenilənmir.** `holders: "all"` ləğv kateqoriyalı statusda olan şəxsləri buraxır.
   Silinmiş şəxslər onsuz da buraxılırdı.
4. **"Sürücülər" bloku** (əlavə, 2026-12-10). İstifadəçi əvvəlki axını qarışıq sayıb. İstəyi: sürücülər sürətli
   əlavə olunsun və yalnız müştərinin kartında görünsün. REY kartının "Sənədlər" bölməsində ayrıca "Sürücülər"
   bloku var:
   - Bir sətir müştərinin, hər sürücü üçün də bir sətir. Hər sətirdə ad, son etibarnamənin nömrəsi, statusu,
     "… tarixinədək" və imzalı DOCX/PDF düymələri (sənəd təsdiqlənibsə) göstərilir.
   - Başlıqdakı **"+ Sürücü əlavə et"** kiçik dialoq açır. Dialoqda yalnız ad, soyad, ata adı və sürücü tipinin
     sahələri var (telefon, vəsiqə №, verən orqan, son tarix). Tip, status, icraçı və son tarix soruşulmur, tip
     sabitdir.
   - Yadda saxlayanda `holders: "trigger"` qaydası etibarnaməni buraxır. Blok sənəd görünənə qədər hər 2 saniyədən
     bir yenilənir, ən çoxu 30 saniyə.
   - Sürücü sətrindəki **"Çıxar"** təsdiq soruşur, sonra sürücünü tipin ləğv statusuna keçirir. Sürücü silinmir:
     tarixçəsi və köhnə etibarnamələri qalır. Aylıq yeniləmədə buraxılır (3-cü bənd). Ləğv olunmuş sürücü blokda
     solğun görünür.
   - API: `GET …/documents` cavabında `holders[]` indi `status` və `version` daşıyır. `issued[]`-də isə `holder`
     sahəsi var: sürücünün nömrəsi, müştərinin özü üçün `null`.
5. **Sürücülər siyahılarda görünmür: tipdə "Yalnız valideyn kartında" bayrağı** (`item_types.card_only`, əlavə
   2026-12-10). Belə tipin **alt qeydləri** heç bir siyahıda görünmür:
   - layihənin cədvəli, lövhəsi, təqvimi, axtarış filtri və ixracı (`itemFilter` hamısında ortaqdır);
   - "Cəmi N" və növbə sayğacları;
   - qeydin alt tapşırıqlar siyahısı və cədvəldəki alt tapşırıq sayı;
   - ana səhifədəki "mənə təyin olunanlar";
   - hesabatlar.

   Görünən yerləri: valideyn kartındakı "Sürücülər" bloku və sürücünün öz səhifəsi (birbaşa keçidlə). Bayraq
   Ayarlar → Tiplər-də bir qutu ilə qoyulur və `item_type.updated` hadisəsi kimi audit olunur.

   **Niyə bayraq, "surucu" açarı yox.** Açarı koda yazmaq yalnız bu iş sahəsinə uyğun olardı və tipin adı ya açarı
   dəyişəndə sakitcə pozulardı. Şablonun `holder_type_key`-i ilə avtomatik gizlətmək də olardı. Amma onda başqa
   məqsədlə istifadə olunan bir tip, şablon ona bağlanan kimi gözlənilmədən siyahılardan itərdi. Açıq bayraq görünür,
   audit olunur və geri qaytarıla bilir. Yalnız **alt** qeydlər gizlənir: bu tipdə üst səviyyəli qeyd olsa, o yenə
   siyahılarda görünür.

   **Bilərəkdən gizlədilməyənlər.** Qlobal axtarışda sürücü adı ilə tapılır, nəticə sürücünün səhifəsini açır.
   Bu, müştərini sürücünün adı ilə tapmağa kömək edir. Gecikmə bildirişləri də dəyişməyib, çünki sürücünün son
   tarixi yoxdur.

6. **Yeni qeyd yaradılanda sürücü sualı** (əlavə, 2026-12-10). İstifadəçi istəyir ki, REY-də yeni qeyd yaradılanda
   sistem soruşsun: "Əlavə sürücü olacaq?".
   - Layihədən buraxılan aktiv şablonun şəxs tipi varsa, yaratma formasında bu sual çıxır. Belə tiplər
     `GET /projects/{p}/document-holders` ilə alınır; yalnız istifadəçinin gördüyü sənəd layihələri nəzərə alınır.
   - Xeyr və ya Bəli seçmək **məcburidir**.
   - "Bəli" seçiləndə bir və ya bir neçə sürücünün adı və sahələri elə həmin formada doldurulur.
   - Yadda saxlayanda əvvəl qeyd yaradılır, sonra hər sürücü onun alt qeydi kimi yaradılır. Etibarnaməni
     `holders: "trigger"` qaydası buraxır.
   - Cədvəlin sonundakı sürətli əlavə sətri belə layihədə həmişə tam formanı açır, ona görə sual buraxıla bilmir.

## Nəticələr

- Prod-da yeni qayda lazımdır: "REY: Sürücü əlavə olunanda etibarnamə". O, `item.created` hadisəsində işləyir;
  şərtlər: layihə = REY, tip = Sürücü; əməliyyat: `holders: "trigger"`. Təsdiq Elmarın adına yazılsın deyə qaydanı
  Elmar saxlamalıdır.
- Sürücünün məlumatları sonradan dəyişsə, etibarnamə özü dəyişmir. Etibarnamə yaranan anda sürücünün məlumatları
  ona köçürülür. Yeni məlumatlar növbəti aylıq yeniləmədə gələcək.
- Prod-da sürücü tipinin öz iş axını olmalıdır. Hazırda "Sürücü" tipi "Lizinq müqaviləsi" iş axınından istifadə edir.
  O iş axını REY müqavilələri ilə ortaqdır və onda ləğv statusu yoxdur. Ora ləğv statusu əlavə etmək onu bütün
  müqavilələrə də əlavə edərdi. Ona görə:
  1. Yeni "Sürücü" iş axını yaradılır: Aktiv (todo) və Çıxarılıb (canceled).
  2. `PATCH /item-types/surucu {"workflow_id": …}` ilə tip ona keçirilir. Tipin iş axını yalnız tipin aktiv qeydi
     və həmin tip üçün sənəd şablonu olmayanda dəyişə bilər. Silinmiş qeydlər sayılmır, çünki silmə qəti işdir və
     qeyd bərpa olunmur, yoxsa 422 qaytarılır.
     Səbəbi: qeydlər və şablonlar köhnə iş axınının statuslarını saxlayır.
  3. Tipdə "Yalnız valideyn kartında" qutusu işarələnir (`card_only: true`).
