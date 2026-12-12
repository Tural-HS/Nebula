# ADR-0111: Gedən məktub blankı — proqramda yazılan məktub, PDF və DOCX

- Status: Qəbul edilib
- Tarix: 2026-12-12
- Miqrasiya: `00074_letter_templates.sql`
- Əsas: [ADR-0022](0022-attachments-markdown.md) (Markdown açıqlama), [ADR-0092](0092-document-templates.md) (Word şablonları),
  [ADR-0095](0095-document-pdf-gotenberg.md) (PDF), [ADR-0107](0107-auto-number-and-document-register.md) (reyestr nömrəsi),
  [ADR-0109](0109-plain-register-number-and-report-documents.md) (№ 102), [ADR-0110](0110-strict-cancel.md) (ciddi ləğv)

## Kontekst

Məktubların qeydiyyatında (RST) etibarnamələr özü düşür (ADR-0107), əl ilə yazılan məktublar isə yalnız reyestr
sətri kimi qeyd olunur: məktubun özü Word-də, etibarnamənin blankının surətində ayrıca yazılır, nömrə əl ilə
köçürülür. İstək (2026-12-12): RST-də **"Gedən sənəd yarat"** düyməsi yeni gedən məktub yaratsın. Məktub
etibarnamə ilə eyni blankda olsun (loqolar, başlıq, altlıq), amma mətni boş olsun. Mətn proqramda yazılır, sonra PDF
və ya DOCX kimi ixrac olunur. Nömrə etibarnamələrlə eyni sıradandır: № 104 etibarnamədirsə, növbəti məktub № 105-dir.

İstifadəçinin cavabları (2026-12-12):

- məktubun mətni **qeydin açıqlamasıdır** (Markdown);
- formatlama: paraqraflar, **qalın/kursiv**, nöqtəli və nömrəli **siyahılar**;
- blank **ayrıca admin şablonudur** (etibarnamənin Word faylından hazırlanır), etibarnamədən avtomatik götürülmür;
- məktubda **imza və möhür şəkli yoxdur**: çap olunub əl ilə imzalanır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Blank adi sənəd şablonudur (`document_templates`), yeni `letter` ayarı ilə (jsonb: `number_field`, `date_field`, `values`). `project` = reyestr layihəsi (RST), `type_key` = məktub növü (`geden`). Bir layihə və növ üçün bir aktiv blank | Yükləmə, yoxlama, fayl saxlama, arxiv, audit, PDF çevirmə artıq var. Admin blankı API ilə yükləyir, etibarnamə şablonu kimi | Ayrıca "blank" cədvəli və API: eyni kodun ikinci nüsxəsi |
| Blankda mətnin yeri `{{body}}` yer tutucusudur: faylda **bir dəfə**, `word/document.xml`-də, **öz paraqrafında tək**. Başqa yer tutucular etibarnamədəki kimidir (`{{doc_number}}`, `{{issued}}`, `{{today}}`, `{{title}}`, `{{field.<açar>}}`). `{{body}}` sənəd şablonunda qəbul olunmur | Admin etibarnamə faylını Word-də açır, mətni silir, yerinə `{{body}}` yazır: blank piksel-piksel eyni qalır. Mətn yer tutucunun paraqraf və şrift ayarlarını (şrift, ölçü, düzləndirmə, abzas) alır | Blankı etibarnamə faylından avtomatik çıxarmaq: loqo gövdədə ola bilər, mətnin sərhədi təxmin edilməli idi — kövrəkdir (istifadəçi rədd etdi) |
| `{{doc_number}}` məktubda `number_field`-in (G№) dəyəridir | Etibarnamədəki "№ {{doc_number}}" sətri blankda dəyişmədən qalır və "№ 105" çap edir | `{{field.reg_out_no}}` yazmağı tələb etmək: işləyir, amma blankı etibarnamədən fərqləndirir |
| Blankda imza şəkli (`nebula:signature`) qəbul olunmur (422). Məktub həmişə imzasız ixrac olunur; təsdiq axını yoxdur | İstifadəçinin qərarı: məktub əl ilə imzalanır. Boş imza yeri çapda qəribə boşluq qoyardı | Təsdiqdən sonra imza şəkli: RST-yə təsdiq statusu və siyasəti lazım olardı |
| "Gedən sənəd yarat" (`POST …/projects/{p}/letters`, `{"title"}`) məktub növündə adi RST qeydi yaradır: G№ avtomatik nömrədən (ADR-0107, ləğv edilmişlərin hovuzu ADR-0110 daxil), `date_field` = bu gün, `values` (məs. "Sənədin növü: Məktub"). Yaradan şəxs reyestr layihəsinin üzvü olmalıdır (adi qeyd yaratma hüququ) | Nömrə etibarnamələrlə **eyni sayğac və eyni hovuzdandır**: əl ilə yazılan məktublar kimi. Qeyd adi qeyddir: cədvəl, axtarış, audit, ciddi ləğv (ADR-0110) əlavə kodsuz işləyir | Nömrəni ixrac anında vermək: məktub yazılarkən nömrəsiz qalardı, ləğv və hovuz qaydaları iki yerdə olardı |
| Şablon saxlananda yoxlanır: `number_field` növün avtomatik nömrəli sahəsidir, `date_field` tarix sahəsidir, `values` qeyd kimi keçərlidir, növün tələb olunan sahələrinin hamısı dolur (ADR-0107-dəki reyestr yoxlaması ilə eyni kod) | Səhv konfiqurasiya düymə basılanda deyil, admin saxlayanda görünür | — |
| Məktubun mətni qeydin **açıqlamasıdır** (Markdown, 100 000 simvola qədər). İxracda server onu Word paraqraflarına çevirir: boş sətir yeni paraqraf; tək sətir keçidi sətir keçidi olaraq qalır; `**qalın**`, `*kursiv*`; `- ` nöqtəli və `1. ` nömrəli siyahılar (asılı abzasla, Word-ün nömrələmə hissəsinə toxunmadan); `#` başlıq qalın paraqraf olur; keçid və şəkil yalnız mətni ilə; qalan hər şey mətn kimi | Açıqlamanın versiyası, auditi, axtarışı və redaktoru artıq var. Öz kiçik çeviricimiz: yeni asılılıq yoxdur, nəticə yalnız escape olunmuş `w:p`/`w:r`/`w:t`-dir. Məktubda sətir keçidi (ünvan, "Hörmətli …,") yazıldığı kimi qalmalıdır | Ayrıca Word faylı (endir-redaktə et-yüklə): proqramda redaktə yoxdur. Zəngin mətn redaktoru (HTML): böyük asılılıq, XSS səthi. Word nömrələməsi (`numbering.xml`): blankda olmaya bilər, faylın strukturunu dəyişmək lazım gələrdi |
| İxrac mövcud sənəd yollarından keçir: `POST …/items/{n}/documents/render` (`docx`/`pdf`, qeydə fayl kimi yazılır, `document.rendered` auditdə) və `GET …/documents/preview` (saxlanmır). Qeyd ixrac anında dəyişibsə, fayl yazılmır (`409 version_conflict`) | Bir kod yolu, bir hüquq yoxlaması, eyni kvota və limitlər | — |
| Boş mətnli məktub ixrac olunur (boş paraqraf). Blankdakı digər yer tutucuların dəyəri boşdursa, ixrac olunmur (`missing_values`, ADR-0092 kimi) | Boş blank çap edib əl ilə yazmaq mümkündür; amma "Kimə" boş qalan məktub səhvdir | — |
| Veb: layihənin aktiv blankı varsa, RST səhifəsində "Gedən sənəd yarat" düyməsi (yalnız üzvlər) mövzunu soruşur, qeydi yaradır və onu açır. Qeyd panelində "Məktub" bölməsi: mətnin harada yazıldığı, "Önizləmə", "DOCX", "PDF" | Qısa yol: yarat → yaz → ixrac et | — |

## Nəticələr

- Miqrasiya 00074: `document_templates.letter` (jsonb, defaultsuz — yalnız metadata) və aktiv blank üçün qismən unikal
  indeks `(project_id, type_key) WHERE letter IS NOT NULL AND archived_at IS NULL` (cədvəl kiçikdir, kilid millisaniyələrdir).
- API: şablonda `letter` (tam əvəzləmə: göndərilməzsə silinir, `register` kimi); `GET …/projects/{p}/letter-blanks`
  (layihənin aktiv blankları), `POST …/projects/{p}/letters`; qeydin sənəd panelində `letter`.
- Prod quraşdırması (audit olunan API ilə, SQL ilə yox): admin etibarnamə faylından blank hazırlayır (mətn → `{{body}}`,
  imza və möhür şəkilləri silinir, "№ {{doc_number}}", tarix `{{issued}}`), RST-də `geden` növü üçün yükləyir:
  `letter = {number_field: "reg_out_no", date_field: "reg_date", values: {reg_kind: <Məktub seçimi>}}`.
- Məktub ləğvi ADR-0110 ilə eynidir: yalnız yaradıldığı gün, nömrə hovuza qayıdır, növbəti sənəd (etibarnamə və ya
  məktub) onu götürür.
- Proqramdakı Markdown görünüşündə tək sətir keçidi boşluq kimi görünür, ixracda isə sətir keçidi qalır. Məktubun
  son görünüşü önizləmədir (PDF).
- Testlər: `doctemplate` (Markdown → Word, `{{body}}` yoxlamaları, escape), `letters_integration_test.go` (blankın
  yoxlaması, nömrənin etibarnamə ilə ortaq sırası, hovuz, ixrac, hüquqlar), `Documents.test.tsx`, `e2e/letters.spec.ts`.
