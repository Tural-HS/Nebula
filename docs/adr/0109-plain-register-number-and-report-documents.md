# ADR-0109: Prefikssiz sənəd nömrəsi (№ 102) və aylıq hesabat kartında müqavilənin sənədləri

- Status: Qəbul edilib
- Tarix: 2026-12-12
- Əsas: [ADR-0097](0097-auto-issue-documents.md), [ADR-0101](0101-document-numbers.md),
  [ADR-0106](0106-document-payment-schedule.md), [ADR-0107](0107-auto-number-and-document-register.md)

## Kontekst

İstifadəçinin istəkləri (2026-12-12):

1. Etibarnamənin kodu `ETL-102` deyil, yalnız **№ 102** olsun. Nömrə reyestrin G№-i ilə eynidir (ADR-0107).
2. REY kartında etibarnamə yaradılan hissə (sürücülər, "Etibarnamə yarat", verilmiş sənədlər) **MAH-dakı müştəri
   kartında** da olsun. MAH qeydi aylıq hesabatdır, sənəd isə REY müqaviləsindən verilir. Onları NV nömrəsi bağlayır
   (MAH qaydası: `issue_document`, `match: nv_number`).

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Reyestri olan şablonda `number_prefix` boş ola bilər. Sənəd nömrəsi onda reyestr nömrəsinin özüdür (`102`). Şablon faylında `№ {{doc_number}}` → "№ 102" | Reyestr nömrəni özü verir (ADR-0107), prefiks yalnız bəzəkdir. Şablon faylı dəyişmir | Prefiks "№ ": prefiks kəsilir (trim), "№102" olardı, faylda da "№ № 102" olmasın deyə şablonu dəyişmək lazım gələrdi. Yeni filtr (`{{doc_number \| digits}}`): şablon faylı yenidən yüklənməli idi, panel və reyestr yenə ETL-102 göstərərdi |
| Reyestri olmayan şablonda prefiks əvvəlki kimi məcburidir (`{{doc_number}}` işlənirsə) | Öz sayğacı olan şablonda prefikssiz nömrə başqa şablonun nömrəsi ilə qarışar | — |
| Prefiks dəyişəndə artıq verilmiş nömrələr dəyişmir (`ETL-1…131` qalır, ADR-0101) | Çap olunmuş sənəd dəyişmir | — |
| Sənəd nömrəsi `(template_id, doc_number)` üzrə unikaldır: `102` ilə `ETL-102` fərqlidir. Ləğv edilmiş `ETL-129…131`-dən sonra yeni sənəd `129…131` nömrələrini də ala bilər (ADR-0108-in ötürməsi yalnız eyni mətnli nömrəyə baxır) | Biznes reyestrdə G№ təkrarını artıq qəbul edib (ADR-0108). Sıra boşluqsuz davam edir | Köhnə nömrələrin rəqəmini də "tutulmuş" saymaq: prefiksdən asılı müqayisə, kövrəkdir |
| `GET …/items/{n}/documents` cavabında yeni `sources` siyahısı: qeydin layihəsinə `project eq` şərti ilə bağlı, **aktiv** `issue_document` qaydalarının `match` sahəsi ilə tapılan mənbə qeydləri (arxivlənməmiş şablonun mənbə layihəsində, yuxarı səviyyəli, silinməmiş). Ən çox 5 (qaydanın özü də ən çox 5 mənbəyə sənəd verir) | Kart avtomatik verilmə ilə **eyni** qaydaya baxır: hesabat kartında hansı müqavilə görünürsə, sənəd də ondan verilir. Konfiqurasiya əlavə etmək lazım deyil | Şablonda ayrıca "göstərilən layihələr" ayarı: ikinci, qayda ilə ayrıla bilən konfiqurasiya. Linklər: MAH qeydləri REY-ə link ilə bağlı deyil |
| Mənbə yalnız istifadəçinin gördüyü layihədən göstərilir (gizli layihə: üzv və ya admin), xidmət tokenində yalnız icazəli layihələr | Gizli layihənin qeydi sızmır | — |
| Veb: MAH kartında "Sənədlər — REY-12" bölməsi, REY kartındakı panelin **eynisi** (sürücülər, "Etibarnamə yarat", verilmiş sənədlər, imzalı DOCX/PDF). Sorğular və əməliyyatlar REY qeydinin ünvanına gedir | Hər yerdə bir komponent, bir hüquq yoxlaması (server REY üzərində yoxlayır) | Ayrıca sadələşdirilmiş panel: iki kod yolu |

## Nəticələr

- Prod quraşdırması (audit olunan API/store ilə): etibarnamə şablonunda `number_prefix = ""`. Növbəti etibarnamə
  "№ 102" olur, reyestrin "Sənəd №" sütununa `102` yazılır.
- Əl ilə verilən sənədin tarixi ADR-0106 ilə eynidir (son ödənilmiş taksitin dövrü), MAH kartından verilsə də.
- MAH kartı açılanda bir əlavə sorğu (müqavilənin özü) gedir. Uyğun müqavilə yoxdursa, heç nə göstərilmir.
- Testlər: `documents_sources_integration_test.go` (uyğun/uyğunsuz/boş dəyər, söndürülmüş qayda, müqavilənin öz
  kartı), `documents_register_integration_test.go` (prefikssiz nömrə = reyestr nömrəsi; reyestrsiz şablonda prefiks
  məcburi), `Documents.test.tsx` (hesabat kartından müqavilənin sənədi verilir).
