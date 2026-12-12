# ADR-0110: Ciddi ləğv — yalnız ilk gün, silmə yoxdur, ləğv edilənləri admin görür, nömrə yenidən verilir

- Status: Qəbul edilib
- Tarix: 2026-12-12
- Əsas: [ADR-0101](0101-document-numbers.md), [ADR-0107](0107-auto-number-and-document-register.md),
  [ADR-0108](0108-register-restart.md), [ADR-0109](0109-plain-register-number-and-report-documents.md)

## Kontekst

İstifadəçinin qərarı (2026-12-12), etibarnamələr və məktublar reyestri üçün:

- "Sil" düyməsi olmasın, yalnız "Ləğv et" qalsın. Silmə ilə ləğvin fərqi işçilər üçün aydın deyil.
- Sənədi yalnız **verildiyi gün** ləğv etmək olsun. Bir gün keçəndən sonra heç kim (admin də) ləğv edə bilməz.
- Ləğv edilən sənəd yerində qalsın, amma onu **yalnız admin** görsün.
- Ləğv edilən sənədin nömrəsi **yenidən verilsin**: 103 ləğv olunsa, yeni etibarnamə 103 olsun. Nömrələrdə boşluq qalmasın.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihə ayarı `strict_cancel` (admin, layihə ayarlarında "Ciddi ləğv"; `project.updated` auditdə) | Qayda layihəyə aiddir: ETB və RST-də yandırılır, digər layihələr dəyişmir | Şablon ayarı: reyestrin əl ilə yazılan məktubları da eyni qaydaya tabedir |
| Belə layihədə qeyd yalnız **yaradıldığı gün** (iş sahəsinin saat qurşağı ilə) ləğv statusuna keçir (`409 cancel_window`). Admin və avtomatika da istisna deyil. Keçidlər siyahısı (`/transitions`) ertəsi gün ləğv statusunu təklif etmir | Səhv verilmiş sənəd həmin gün düzəldilir; sonra sənəd müştəridədir | Admin üçün istisna: istifadəçi istəmədi |
| Ləğv edilmiş qeyd geri açılmır (`409 cancel_final`) | Nömrəsi artıq başqasına verilə bilər: geri açmaq dublikat yaradardı | Nömrəsi verilməyibsə açmağa icazə: qaydanı mürəkkəbləşdirir |
| Belə layihədə qeyd silinmir, admin də silə bilmir (`409 strict_cancel_no_delete`), toplu silmə də. Veb "Sil" düyməsini göstərmir | Bir əməliyyat: ləğv. Hər şey auditdə və yerində qalır | Silməni saxlamaq: "silmə ilə ləğvin fərqi nədir" sualı qalır |
| Ləğv edilmiş qeydləri admin olmayanlar görmür: siyahı, say, cəmlər, ixrac, təqvim, qeydin özü (`404`), axtarış, əlaqələr, müqavilə kartındakı "Verilmiş sənədlər". Adminlər görür | "Yerində qalsın, yalnız admin görsün" | Ayrıca arxiv səhifəsi: ikinci yer, ikinci kod yolu |
| Ləğv edilən sənədin nömrəsi buraxılır (`document_issues.doc_number = NULL`, köhnə nömrə `document.number_released` hadisəsində), reyestrdəki qeydi də avtomatik ləğv olunur (`cancelled_with`) | Sənəd nömrəsi şablon üzrə unikaldır: buraxılmasa, yenidən verilə bilməz. Reyestr qeydi sənədin qeydidir, ayrıca qalmamalıdır | Nömrəni saxlayıb yenisinə eyni nömrəni vermək: unikal indeks pozulur |
| Sənədə bağlı reyestr qeydini ayrıca ləğv etmək olmur (`409 cancel_document_first`) | Əks halda reyestr nömrəsi buraxılar, sənəd isə köhnə nömrəni daşıyardı | — |
| Ləğv edilən qeydin avtomatik nömrələri `field_number_pool`-a qayıdır. Növbəti yeni qeyd (sənəd və ya əl ilə məktub) **ən kiçik** boş nömrəni götürür, yoxdursa sayğacdan. Sahə sətri əvvəl kilidlənir: iki qeyd eyni nömrəni ala bilmir | Boşluqsuz sıra. Hovuz sahəyə bağlıdır, layihəyə yox: məktublar və sənədlər bir sıradadır (ADR-0107) | Yalnız sonuncunu geri qaytarmaq: ortadakı ləğv boşluq qoyardı |
| Admin ləğv edilmiş qeydi "Ləğv edildi" statusu ilə görür; yeni qeyd eyni nömrəni daşıya bilər | İstifadəçi qəbul etdi | — |

## Nəticələr

- Miqrasiya `00073_strict_cancel.sql`: `projects.strict_cancel` (default false) və `field_number_pool`.
- Prod: ETB və RST-də `strict_cancel = true` (audit olunan API ilə).
- Bir gün keçəndən sonra sənədi qüvvədən salmaq yolu yoxdur: sənəd müddəti bitəndə "Bitib" olur. Vaxtından əvvəl
  bağlanan müqavilə üçün ehtiyac yaranarsa, ayrıca qərar lazımdır.
- Ana səhifə və hesabatlar ləğv edilmiş qeydləri ayrıca süzmür (ETB/RST qeydləri adətən icraçıya təyin olunmur).
- Testlər: `strict_cancel_integration_test.go`.
