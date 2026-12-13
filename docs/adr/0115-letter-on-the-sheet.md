# ADR-0115: Məktub blankın üzərində yazılır

- Status: Qəbul edilib
- Tarix: 2026-12-13
- Əsas: [ADR-0095](0095-document-pdf-gotenberg.md) (PDF, önizləmə), [ADR-0111](0111-outgoing-letter-blank.md) (məktub blankı),
  [ADR-0113](0113-signed-letters.md) (imzalı məktub)

## Kontekst

ADR-0111-də məktubun mətni qeydin ayrıca "Təsvir" sahəsində Markdown kimi yazılırdı (`**qalın**`, `1. `), kağızda
necə görünəcəyi isə yalnız "Önizləmə" (PDF) ilə görünürdü. İstifadəçi (2026-12-13): bu narahatdır, məktub Word-dəki
kimi birbaşa vərəqin üstündə yazılsın. İstifadəçi OnlyOffice/Collabora kimi tam redaktoru deyil, "blankın üstündə
yazmağı" seçdi.

Prod blankı (etibarnamə blankından): yuxarı kolontitulda loqo, gövdədə telefon/e-poçt sətri, solda "№ {{doc_number}}"
və sağda `{{issued}}`, sonra `{{body}}`, ondan sonra "Baş direktoru … Aydınov Elmar" bloku imza və möhür şəkilləri ilə,
aşağı kolontitulda loqo və www.fintez.az. Mətn uzandıqca imza bloku aşağı sürüşür; kolontitullar səhifəyə bağlıdır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Server məktubu **mətnin yerində iki marker paragrafı** ilə (`NEBULABODYA`↵`NEBULABODYB`, `NEBULABODYC`) doldurur, PDF-ə çevirir və qaytarır: `GET …/items/{n}/letter/sheet` → `{pdf (base64), layout, signed}` | Vərəqin şəkli LibreOffice-in özüdür: loqo, şriftlər, № və tarix, imza/möhür, kolontitullar çapdakı kimidir. Markerlərin PDF-dəki yeri mətnin harada başladığını, sətir hündürlüyünü, paraqraflararası məsafəni və sol kənarı **ölçür**, təxmin etmir | Blankı brauzerdə HTML ilə yenidən çəkmək (DOCX → HTML): kolontitullar, şəkillərin yeri, şriftlər fərqlənir — "çapdakı kimi" olmaz. Hər hərfdən sonra PDF yaratmaq: LibreOffice ~1 s, yazmaq mümkün olmaz |
| Brauzer PDF-in 1-ci səhifəsini **pdf.js** ilə canvas-a çəkir və onu üç hissəyə bölür: markerdən yuxarı (başlıq, №, tarix), markerdən aşağı imza bloku və səhifənin altı (kolontitul). Aradakı yerdə redaktə olunan sahə (`contenteditable`) dayanır | Yazılan mətn vərəqin içində, blankın şriftində, sol/sağ kənarında və düzləndirməsində görünür; imza bloku mətnlə birlikdə aşağı sürüşür, kolontitul səhifənin altında qalır | Fonda bütöv səhifə şəkli: mətn uzananda imza blokunun üstünə düşərdi |
| İmza bloku ilə kolontitul arasındakı ən uzun boş zolaq (pikselə görə) "dolan yer"dir: mətn uzandıqca əvvəl o boşluq azalır, vərəq A4 qalır. Mətn bir səhifəyə sığmayanda vərəq uzanır, 1-ci səhifənin bitdiyi yerdə "Səhifə sonu" xətti və xəbərdarlıq görünür; dəqiq bölgü "Önizləmə"dədir | Bir səhifəlik məktub (əsas hal) piksel-piksel çapdakı kimidir. Contenteditable-i səhifələrə bölmək (Word kimi) ayrıca düzülüş mühərriki tələb edir | Uzun mətni qadağan etmək: real məktublar bəzən 2 səhifədir |
| `layout` serverdə DOCX-dən oxunur: mətnin şrifti (run → paraqraf stili → Normal → docDefaults → tema), düzləndirmə (`jc`), sağ kənar (səhifə eni − sağ sahə − sağ abzas). Ölçü, sətir addımı, sol kənar PDF-dən ölçülür | Şrift adı və sağ kənar PDF-dən etibarlı oxunmur; qalan hər şey ölçülür | Hamısını DOCX-dən hesablamaq: LibreOffice-in sətir hündürlüyü şriftin metrikasından asılıdır, hesablama ilə üst-üstə düşməz |
| Mətn əvvəlki kimi **`description`-da Markdown** saxlanır (paraqraf, sətir keçidi, qalın, kursiv, nöqtəli və nömrəli siyahı). Yeni: tək `\` sətri **boş paraqrafdır** (məktubda Enter ilə qoyulan boş sətirlər ixracda da qalsın; əvvəl boş sətirlər itirdi). Redaktor açılarkən Markdown serverdəki çeviricinin (`ParseMarkdown`) TS surəti ilə DOM-a çevrilir, saxlananda DOM yalnız bu alt çoxluğa seriyalaşdırılır (xüsusi simvollar `\` ilə qorunur) | İxrac, audit, axtarış, versiya yoxlaması dəyişmir; köhnə məktublar olduğu kimi açılır. Brauzerdə görünən ilə ixrac eyni qaydadan keçir (ortaq test cədvəli: `web/src/lib/letter-markdown-cases.json` həm Go, həm vitest-də) | HTML saxlamaq: XSS səthi, ixrac üçün ikinci çevirici. Word faylı saxlamaq: redaktə brauzerdə deyil |
| Redaktor öz kiçik kodumuzdur: `contenteditable` + brauzerin əmrləri (`bold`, `italic`, siyahılar); alətlər paneli: **Q**, *K*, nömrəli, nöqtəli siyahı. Yapışdırma yalnız düz mətndir. DOM heç vaxt `innerHTML` ilə qurulmur (yalnız `createElement`/`textContent`); seriyalaşdırma ağ siyahıdır (`p`, `div`, `br`, `b/strong`, `i/em`, `ol/ul/li`), qalan hər şey yalnız mətni ilə | Asılılıq yoxdur; xarici HTML redaktora düşmür; saxlanan yalnız Markdown alt çoxluğudur | ProseMirror/Tiptap/Lexical: 60–200 KB, öz sxemi, bu dörd əmr üçün çoxdur. `execCommand` köhnəlmiş sayılır, amma bütün brauzerlərdə işləyir və əvəzi yoxdur; sınarsa yalnız alətlər paneli işləməz, yazmaq işləyər |
| **Düzləndirmə düyməsi yoxdur**: mətn blankdakı `{{body}}` paraqrafının düzləndirməsini alır (FinTez: eninə) | Markdown alt çoxluğunda düzləndirmə yoxdur; blank vahid görünüş verir | Paraqraf üzrə düzləndirmə: saxlama formatı dəyişməli idi |
| Avtomatik saxlama: yazmağa 1,5 s ara veriləndə, fokus çıxanda və bağlananda; versiya yoxlaması (`version_conflict`) əvvəlki kimi. Panel "Saxlanılır… / Yadda saxlanıldı" göstərir | Word kimi: "Yadda saxla" düyməsi unudulmur | Yalnız düymə ilə saxlama: bağlayanda mətn itə bilərdi |
| Məktubda ayrıca "Təsvir" sahəsi göstərilmir (mətn vərəqdədir). PDF çevirici yoxdursa (`pdf_enabled: false`) və ya vərəq açılmırsa, köhnə "Təsvir" sahəsi qalır | Bir mətn, bir yer. Çevirici əlavə imkandır (ADR-0095), məktub yazmağı dayandırmamalıdır | — |
| pdf.js (`pdfjs-dist`, dəqiq versiya) yalnız məktub vərəqi açılanda yüklənir (ayrıca chunk), worker eyni mənbədən (`script-src 'self'`); pdf.js 6-da `eval` yoxdur, XFA və WebAssembly söndürülüb; CSP dəyişmir | ~1,5 MB yalnız məktub yazanlara; PDF yalnız öz serverimizdən gəlir (LibreOffice çıxışı), kənar PDF açılmır | Serverdə PDF-i şəklə çevirmək: Gotenberg şəkil vermir, Go image-ə yeni binar (poppler/mupdf) lazım olardı |
| Vərəq hüququ və imzası önizləmə ilə eynidir: üzvlər; məktub imzalanırsa (ADR-0113) vərəq imzalı çəkilir və hər yükləmə `document.previewed` auditinə düşür; önizləmə limiti (30/dəq) ortaqdır. Vərəq yalnız şablon və qeydin sahələri dəyişəndə yenidən istənir (mətn dəyişəndə yox) | Vərəqdə imza və möhür görünür: onun hər surəti önizləmə kimi uçota alınır | İmzasız vərəq: imza yeri boş görünərdi, "çapdakı kimi" olmazdı |

## Nəticələr

- Miqrasiya yoxdur. Yeni endpoint `GET …/items/{n}/letter/sheet`; `doctemplate`-də `Template.BodyLayout()` və
  `SheetBody()`; Go-dakı Markdown çeviricisində `\`-lə qorunan simvollar artıq keçid/kod qaydalarına da düşmür, `~`
  də qorunur, tək `\` sətri boş paraqrafdır.
- Veb: `LetterSheet` (lazy chunk) — pdf.js, vərəqin bölünməsi, redaktor, alətlər paneli, avtomatik saxlama;
  `lib/letterMarkdown.ts` — Markdown ↔ DOM.
- Brauzerin şrifti LibreOffice-in şriftindən fərqlənə bilər (Times New Roman ↔ Liberation Serif metrik uyğundur);
  sətir bölgüsü nadir hallarda bir söz fərqlənə bilər. Son yoxlama "Önizləmə"dir.
- Asılılıq: `pdfjs-dist` (Mozilla, aktiv saxlanılır). Onun Node üçün opsional `@napi-rs/canvas` paketi yalnız
  `node_modules`-a düşür, bundle-a girmir.
- Testlər: `doctemplate` (layout, marker gövdəsi, escape), `letters_integration_test.go` (vərəq: hüquq, imza/audit,
  çevirici yoxdursa 409), `letterMarkdown.test.ts` (ortaq cədvəl, gediş-dönüş, escape, təhlükəli HTML), `e2e/letters.spec.ts`.
