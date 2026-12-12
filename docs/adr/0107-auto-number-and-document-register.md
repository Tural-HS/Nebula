# ADR-0107: Avtomatik nömrəli sahələr və sənəd reyestri

- Status: Qəbul edilib; sayğacın aşağı salınması [ADR-0108](0108-register-restart.md) ilə dəyişib
- Tarix: 2026-12-11
- Əsas: [ADR-0079](0079-create-linked-items.md), [ADR-0092](0092-document-templates.md), [ADR-0093](0093-rules-after-automation.md), [ADR-0097](0097-auto-issue-documents.md), [ADR-0101](0101-document-numbers.md)

## Kontekst

FinTez gedən və daxil olan məktubları Excel reyestrində aparır ("Gedən": G№, tarix, kimə, sənədin növü, qısa məzmun,
poçt, qaimə; "Daxil olan": D.O №, tarix, kimdən, növ, məzmun, təhvil). Biznesin tələbləri:

1. Nebula-nın verdiyi hər sənəd (bu gün etibarnamə, `ETL-N`) gedən reyestrə **özü** düşməlidir, sənədə link ilə.
2. Məktub, bildiriş, müraciət, əmr əl ilə yazılır; daxil olan məktublar da.
3. Gedən və daxil olan **bir layihədə** (iki növ) olsun, amma G№ və D.O № ayrı saylansın.
4. Etibarnamə nömrəsi G№ ilə eyni olsun: ETL-132 = G№ 132; məktublar da eyni sıradan nömrə alır.
5. Sonra onlayn müraciətlər reyestri əlavə olunacaq.

Platformada bunlar yox idi:

- Qeydin kodu (`REY-7`) layihə üzrə saylanır: bir layihədə iki növ ayrı nömrə ala bilmir.
- `create_linked` (ADR-0079) sənəd nömrəsini köçürə bilmir: nömrə qeydin sahəsində deyil, `document_issues`-dədir.
- `create_linked` avtomatik hadisə zəncirinə bağlıdır (ADR-0093): sənədi verən qayda özü başqa qaydanın dəyişikliyi ilə
  işləyibsə, ETB qeydinin yaranması 2-ci dərinlikdir və heç bir qayda işə düşmür. Reyestr qeydi **səssizcə** düşmür:
  reyestr üçün qəbuledilməzdir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| **Avtomatik nömrəli sahə**: `number` sahəsində sayğac (`field_definitions.next_number`; NULL = adi sahə). Növü bu sahəni işlədən hər yeni qeyd yaranarkən növbəti dəyəri alır | Sayğac sahəyə bağlıdır: bir layihədə "G№" və "D.O №" ayrı sahələrdir, ayrı saylanır. Ümumi xüsusiyyətdir, onlayn müraciətlər üçün də yarayır | Növ üzrə sayğac: sahəni yenə də ayrıca göstərmək lazım idi; layihə nömrəsi: bir layihədə iki sıra mümkün deyil |
| Nömrəni yalnız server yazır: insan, qayda, idxal sütunu, toplu redaktə dəyişə və silə bilmir (422); eyni dəyəri saxlamaq olar. Yaranışda göndərilən dəyər (kopyalanan və ya təkrarlanan qeyd) nəzərə alınmır, server öz nömrəsini verir. Sahə tələb olunan ola bilər: yoxlama nömrədən əvvəl keçir, nömrə onu ödəyir | Reyestr nömrəsi əl ilə dəyişərsə təkrarlanır və ya boşluq yaranır | Redaktə edilə bilən nömrə: dublikat riski |
| Sayğac yalnız `UPDATE ... RETURNING` ilə, yaradan tranzaksiyada götürülür; sətir kilidi eyni anda yaradılanları növbəyə düzür. Geri qaytarılan yaratma nömrəsini qaytarır, silinən qeydin nömrəsi bir daha verilmir | ADR-0101 ilə eyni model: boşluqsuz və dublikatsız | Sequence: tranzaksiya geri qayıdanda boşluq qoyur |
| Admin sayğacı dəyişə bilər (`PATCH /fields/{key}` `next_number`), yalnız indiyə qədər verilmiş (silinmiş qeydlər daxil) ən böyük nömrədən **yuxarı**; `null` nömrələməni söndürür. Hər dəyişiklik auditdə (`field.updated`) | Excel-dən keçid (G№ 99 → 102), səhv düzəltmə | Sayğacı aşağı salmaq: dublikat |
| Nömrə formulalar hesablanandan sonra verilir | Kilid sırası `UpdateField` ilə eynidir (workspace, sonra sahə sətri): deadlock olmur | Formula yaranış anında nömrəni görmür; sonrakı yenidən hesablamada görür |
| İdxal sətirləri fayl sırası ilə nömrələnir; sınaq (dry run) və səhvli idxal sayğacı geri qaytarır | Tarixi reyestrin köçürülməsi | — |
| **Sənəd reyestri**: şablonda `register` ayarı (layihə, növ, nömrə sahəsi, sənəd № sahəsi, tarix sahəsi, sabit dəyərlər, köçürülən sahələr). Sənəd hansı yolla verilirsə verilsin (kartdan, `issue_document` qaydası, yeniləmə), reyestr qeydi **eyni tranzaksiyada** yaranır və sənədə `relates` linki ilə bağlanır | Ya sənəd də, qeyd də yaranır, ya heç biri: reyestrdə boşluq olmur. Qayda zəncirindən asılı deyil | `create_linked` qaydası: nömrəni köçürə bilmir, 2-ci dərinlikdə səssizcə düşür |
| Sənəd nömrəsi reyestrin sayğacından götürülür: `<prefix><reyestr №>` (ETL-132 = G№ 132). Reyestri olan şablonun öz sayğacı (`next_number`, ADR-0101) işlənmir | "Bir sıra" tələbi: məktublar və sənədlər eyni sayğacdan | İki sayğacı sinxron saxlamaq: kövrəkdir |
| Reyestr qeydini sistem yaradır (reporter yoxdur), hadisədə `issued_by`, `document_item_id`, `document_number` yazılır | Sənədi verən reyestr layihəsinin üzvü olmaya bilər; reyestr gizli layihədir | Verənin adına: onu qeydə izləyici edər, gizli layihəyə giriş tələb edərdi |
| Reyestr qeydi yarana bilmirsə (layihə arxivdə, sayğac söndürülüb, tələb olunan sahə boş qalıb), sənəd **verilmir** (422 / qaydanın jurnalında xəbərdarlıq) | Reyestrsiz sənəd çıxmamalıdır | Sənədi verib reyestri sonra düzəltmək: boşluq gözdən qaçır |
| Şablon saxlananda reyestr yoxlanır: nömrə sahəsi növün avtomatik nömrəli sahəsi olmalıdır; sahə tipləri uyğun olmalıdır; bir sahə iki yerdən dolmur; sabit dəyərlər qeyd kimi yoxlanır; növün tələb olunan sahələrinin hamısı dolmalıdır | Səhv konfiqurasiya sənəd verilərkən deyil, admin saxlayarkən görünür | — |
| Reyestrdən əvvəl verilmiş sənədlər üçün `Store.RegisterIssuedDocument` (yalnız birdəfəlik proqram üçün, API yoxdur): sənəd öz nömrəsini saxlayır, reyestr qeydi növbəti G№-i və sənədin verilmə gününü alır; təkrar işə salınanda mövcud qeydi tapır | Çap olunmuş nömrə dəyişmir; təkrar işə salmaq təhlükəsizdir | Köhnə sənədləri yenidən nömrələmək: verilmiş kağızla uyğunsuzluq |

## Nəticələr

- Miqrasiya 00072: `field_definitions.next_number` (yalnız `number` tipində) və `document_templates.register` (jsonb).
  Hər ikisi defaultsuz `ADD COLUMN`: yalnız metadata.
- API: sahədə `next_number` (POST/PATCH/GET; PATCH-də `null` söndürür); şablonda `register` (tam əvəzləmə: göndərilməzsə
  silinir, ADR-0101-dəki `number_prefix` kimi).
- Veb: avtomatik nömrəli sahə qeyd panelində, cədvəldə, yaratma formasında, toplu redaktədə, qayda və dövr
  ayarlarında yalnız oxunandır.
- Ləğv edilən sənədin reyestr qeydi qalır (nömrə boşluğu olmasın); statusu avtomatik dəyişmir.
- Elementin növü dəyişəndə (mövcud olsa) nömrə verilmir: nömrə yalnız yaranışda verilir.
- FinTez prod: "Reyestr" layihəsi, `gedən` (G№) və `daxil` (D.O №) növləri; G№ 1–99 Excel-dən idxal olunur, ETL-1…30
  G№ 102–131 alır (öz nömrələri qalır), sayğac 132-dən davam edir, yeni etibarnamə ETL-132-dən başlayır.
