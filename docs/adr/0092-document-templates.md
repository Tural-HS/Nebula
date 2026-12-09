# ADR-0092: Word şablonundan sənəd (etibarnamə bazası)

- Status: Qəbul edilib
- Tarix: 2026-12-08
- Miqrasiya: `00063_document_templates.sql`
- Əsas: [ADR-0022](0022-attachments-markdown.md) (fayllar), [ADR-0021](0021-subtasks.md) (alt tapşırıqlar),
  [ADR-0026](0026-four-eyes-approvals.md) və [ADR-0034](0034-approval-inbox-reapproval-deadlines.md) (təsdiq, yenidən təsdiq),
  [ADR-0091](0091-project-approvers.md) (layihənin təsdiqləyiciləri), [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) (tarix xatırlatmaları)

## Kontekst

FinTez lizinq reyestrində (REY) hər müştəri üçün maşını idarə etmək hüququ verən **etibarnamə** hazırlanır. İndi
Word sənədi əl ilə yazılır: sürücünün adı, sürücülük vəsiqəsi, maşının markası, modeli, ili, ban nömrəsi, rəngi,
dövlət nömrə nişanı və tarixlər hər dəfə köçürülür. Etibarnamə bir aylıqdır və hər ay yenidən verilir. Bəzi
maşınları müştəridən başqa sürücülər də idarə edir. Hazır sənədlər bir yerdə saxlanılmır, lazım olanda tapmaq
çətindir. Sənədin yuxarısında "№ EETL" yanında etibarnamə verilən şəxsin telefon nömrəsi baştakı 0 olmadan
yazılmalıdır. İmza və möhür sənədin içində şəkil kimi durur.

İstifadəçi qərarları (2026-12-08):

- imza və möhür yalnız **Elmar Aydınovun təsdiqindən sonra** sənədə düşür; ondan əvvəl imzasız qaralama hazırlanır;
- etibarnamə **hər ay** verilir, bitməsinə **5 gün qalmış** mail və Mattermost bildirişi gəlir;
- server yalnız **.docx** yaradır (PDF yox); imzalanmış sənədin PDF-ini Nəzirə yükləyir;
- PDF yüklənəndə etibarnamə "Qüvvədədir" olur, MAH-da həmin ayın "Etibarnamə" işarəsi qoyulur və REY-də
  etibarnamənin bitmə tarixi yenilənir;
- əlavə sürücülər REY qeydinin içində ayrıca siyahıdır (alt qeydlər).

## Qərar

### 1. Ümumi xüsusiyyət: sənəd şablonu

Etibarnaməyə xas kod yazılmır. Nebula-ya ümumi **"sənəd şablonu"** əlavə olunur. Şablon bir Word faylıdır. Onun
mətnində yer tutucular var: `{{field.dl_number}}`, `{{field.full_name | upper}}`, `{{title}}`, `{{key}}`,
`{{today}}`. Admin şablonu yükləyəndə bunları müəyyən edir:

| Ayar | Mənası (FinTez nümunəsi) |
|---|---|
| `project` | sənədlərin düşdüyü layihə (`ETB` — etibarnamələr bazası) |
| `source_project` | sənədin yaradıldığı layihə (`REY`) |
| `type_key` | sənəd qeydinin tipi (`etibarname`) |
| `copy_fields` | mənbə qeyddən köçürülən sahələr (maşın, müştəri, vəsiqə) |
| `holder_type_key`, `holder_fields` | "kimin adına": mənbənin bu tipdə alt qeydləri (`surucu`) və onlardan götürülən sahələr (hər iki tipdə olmalıdır) |
| `start_field`, `end_field`, `valid_months` | verilmə və bitmə tarixi, müddət (1 ay) |
| `signed_status_ids` | imzalı sənədin hazırlana biləcəyi statuslar (təsdiq tələb etməli və şablondakı məzmun dəyişəndə yenidən təsdiq istəməlidir) |
| `uploaded_status_id` | imzalı PDF yüklənəndən sonra keçilən status (`Qüvvədədir`) |

### 2. Hər sənəd ayrıca qeyddir — "etibarnamə bazası"

"Etibarnamə yarat" düyməsi `ETB` layihəsində **yeni qeyd** yaradır. Bu qeyd verildiyi andakı məlumatın
**snapshot**-ıdır: REY-də sonradan dəyişən ünvan, vəsiqə və ya rəng köhnə sənədi dəyişmir. Hüquqi sənəd üçün bu
vacibdir. Qeyd mənbəyə `relates` əlaqəsi ilə bağlanır. `document_issues` cədvəli şablonu, mənbəni, sahibi (sürücü)
və yenilənmə zəncirini saxlayır. Beləliklə etibarnamələr adi qeydlərdir: cədvəl, filtrlər, axtarış, ixrac, audit
və bildirişlər əlavə kod olmadan işləyir.

Niyə ayrıca cədvəl və ya JSON sahəsi yox: bunlar axtarış, görünüş, icazə və audit-i yenidən yazmağı tələb edərdi.

### 3. Sürücülər — mənbənin alt qeydləri

Əlavə sürücü REY qeydinin alt qeydidir (ADR-0021), tipi `surucu`-dur. Onun sahələri: tam ad, telefon, sürücülük
vəsiqəsinin nömrəsi, verən orqan, etibarlılıq tarixi. Etibarnamə yaradılanda "Kimin adına" seçilir: müştərinin
özü və ya sürücülərdən biri. Sürücü seçilibsə, `holder_fields` sürücüdən, qalan sahələr REY qeydindən gəlir.

### 4. Doldurma: öz kodumuz, xarici kitabxana yox

`internal/doctemplate` paketi `.docx`-i (zip + XML) özü doldurur:

- Word bir yer tutucunu bir neçə "run"-a bölə bilər (orfoqrafiya yoxlaması, redaktə). Mətn paraqraf daxilində
  birləşdirilir, yer tutucu tapılır və dəyər onun başladığı run-a yazılır. Beləliklə dəyər həmin run-un şriftini
  alır. Yer tutucu iki paraqrafa bölünə bilməz.
- Dəyərlər XML-escape olunur. Tarix `dd.mm.yyyy`, seçim sahəsi öz adı, bəli/xeyr sözlə yazılır.
- Filtrlər: `upper` (Azərbaycan əlifbası ilə: i → İ, ı → I), `phone_local` (`+994 50 …`, `050…` → `50…`, baştakı 0
  və ölkə kodu silinir — "№ EETL" üçün).
- Boş dəyər varsa, sənəd **yaradılmır**. Cavabda boş sahələrin adları göstərilir (`missing_values`). Boşluqlu
  hüquqi sənəd sənədsizlikdən pisdir.
- Qalan hər şey (şriftlər, loqo, başlıq/altlıq, Corel obyektləri) bayt-bayt saxlanılır.

Yükləmədə yoxlamalar: maksimum 10 MiB, 1000 hissə, açılmış həcm 100 MiB-ə qədər (zip bombası). Makros olan sənəd
qəbul olunmur. `..`, `\` və təkrarlanan adlar rədd edilir. Bilinməyən yer tutucu və ya sahə **yükləmə zamanı**
422 qaytarır, yəni səhv müştəri gözləyərkən deyil, əvvəlcədən görünür.

Alternativlər: LibreOffice/Gotenberg sidecar ilə PDF (~1 GB image, yeni hücum səthi; istifadəçi PDF istəmədi);
`docx` kitabxanaları (yeni asılılıq; bizə yalnız mətn əvəzi lazımdır).

Yeniləmə (2026-12-09): PDF tələb olundu; Gotenberg (yalnız LibreOffice, daxili şəbəkə) ilə PDF ixracı və qeyddə
önizləmə [ADR-0095](0095-document-pdf-gotenberg.md)-dədir. .docx doldurma bu ADR-dəki kimi qalır.

### 5. İmza və möhür — yalnız təsdiqdən sonra

Şablonda imza və möhür şəkillərinin Word "alt text"-ində `nebula:signature` yazılır.

- **Qaralama** şəkillərin yerini saxlayır (səhifənin tərtibatı dəyişmir, imza və möhürün yeri boş qalır), amma
  **onların fayllarını zip daxilində ağ/şəffaf 1×1 şəkillə əvəz edir**. Qaralamanı açıb şəkli zip-dən çıxarmaq
  mümkün deyil.
- **İmzalı sənəd** yalnız bu şərtlər ödənəndə hazırlanır: qeyd `signed_status_ids` statuslarından birindədir, o
  status hələ də təsdiq tələb edir, qeyd ora **etibarlı təsdiq** ilə gəlib və açıq təsdiq sorğusu yoxdur. Şablon
  saxlananda da bu statusların təsdiq tələb etdiyi yoxlanılır.
- Təsdiq siyasətində `reapprove_on_change` açıq olmalı və `reapprove_fields` boş (hamısı) olmalı və ya şablondakı
  `title` və bütün `field.<açar>`-ları əhatə etməlidir. Bu, həm şablon saxlananda (siyasətə görə), həm də imzalı
  sənəd hazırlananda (təsdiqin öz anındakı ayarlarına görə) yoxlanılır. Əks halda təsdiqdən sonrakı düzəliş
  Elmarın görmədiyi məzmunu imzanın altına salardı.
- Təsdiqdən sonra sahə dəyişsə, ADR-0034 təsdiqi etibarsız edir və qeydi geri qaytarır, imzalı sənəd yenə bağlanır.
  Sənəd hazırlanarkən qeyd dəyişibsə (`version` fərqli), fayl qeydə yazılmır (`409 version_conflict`), yəni köhnə
  mətn imzanın altına düşmür.
- Şablon faylının özü (imza onun içindədir) yalnız adminlərə endirilir.
- FinTez-də `Təsdiqləndi` statusunu yalnız Elmar Aydınov təsdiqləyir (ADR-0091, layihənin öz təsdiqləyicisi).

### 6. Yeniləmə və bildiriş

"Növbəti dövr üçün yenilə" eyni şablon, mənbə və sahib üçün yeni qeyd yaradır. Məlumat REY və sürücüdən **təzə**
götürülür. Köhnə sənəd bitmə tarixi daxil olmaqla qüvvədədir, ona görə yenisi **növbəti gündən** başlayır (köhnəsi
bu gündən əvvəl bitibsə, bu gün). Yeniləyən şəxs mənbə layihəni (REY) də görməlidir, çünki təzə məlumat oradan
köçürülür. Bir sənəd yalnız bir dəfə yenilənir
(`409 already_renewed`). Bitməyə 5 gün qalmış xatırlatma mövcud tarix xatırlatması ilə qurulur (ADR-0069,
`ETB` layihə qaydası, mail + webhook). Yeni kod yazılmır.

### 7. PDF yüklənəndən sonra

Sənəd panelindəki "İmzalı PDF-i yüklə" faylı adi fayl kimi yükləyir (ADR-0022) və qeydi `uploaded_status_id`
statusuna keçirir. Keçid adi qaydalarla (workflow keçidləri, təsdiq) yoxlanılır. MAH-dakı işarə və REY-dəki bitmə
tarixi mövcud `copy_fields` avtomatlaşdırması ilə yenilənir (ADR-0056). Bu, konfiqurasiyadır, kod deyil.

Yeniləmə (2026-12-09): PDF addımı məcburi deyil. `uploaded_status_id` boşdursa, panel "İmzalı PDF-i yüklə" düyməsini
göstərmir; təsdiqlənmiş, imzalı .docx sənədin özüdür. FinTez-də müştəri imzalamır: qayda Elmarın təsdiqindən sonra
(`Təsdiqləndi`) işləyir, MAH və REY ondan yenilənir (ADR-0093).

### 8. İcazələr və audit

- Şablonu yalnız admin idarə edir (yaratma, ayarlar, faylı dəyişmə, arxiv). Faylın açarı API-də heç vaxt göstərilmir.
- Sənəd yaratmaq, hazırlamaq və yeniləmək üçün mənbə layihədə və sənəd layihəsində `member` olmaq lazımdır.
  `ETB` gizli layihədirsə, onu görməyən şəxs düyməni görmür, API isə `403` qaytarır.
- Hadisələr: `document_template.created|updated|file_replaced|archived|restored`, `document.issued`,
  `document.rendered` (imzalı/qaralama, faylın SHA-256-sı).
- Hazırlanan fayllar workspace kvotasına və qeyd başına fayl limitinə daxildir. Sorğu limiti yükləmə limiti ilə
  eynidir.
- Köhnə şablon faylı əvəz olunanda və ya silinəndə adi fayllar kimi gecikmə ilə təmizlənir (trigger, purge növbəsi).
  Canlı şablonun faylı heç vaxt təmizlənmir.

## Nəticələr

- Yeni API: `GET/POST /workspaces/{ws}/document-templates`, `PATCH …/{id}`, `PUT|GET …/{id}/file`,
  `POST …/{id}/archive|restore`; qeyd üçün `GET|POST …/items/{n}/documents`, `POST …/documents/render`
  (`{"signed": bool}`), `POST …/documents/renew`.
- UI: qeyd panelində "Sənədlər" bölməsi. Mənbədə sürücü siyahısı, "Kimin adına" seçimi və "… yarat" düyməsi,
  verilmiş sənədlər görünür. Sənəddə mənbə/sahib/yeniləmə əlaqələri, "Qaralama", "İmzalı sənəd", "İmzalı PDF-i
  yüklə", "Yenilə" düymələri var. Dörd dildə.
- Şablonların admin ekranı hələ yoxdur: şablon API ilə yüklənir və ayarlanır. Növbəti addım ayarlar səhifəsidir.
- FinTez prod ayarları (sahələr, `surucu` və `etibarname` tipləri, `ETB` layihəsi, workflow, Elmarın təsdiqi,
  xatırlatma, `copy_fields` qaydaları, şablonun yüklənməsi) API ilə, audit altında, skriptlə qurulur. Birbaşa SQL
  istifadə olunmur.
- Nümunə sənəddəki müştəri məlumatları repoya düşmür. Testlərdə yalnız uydurma adlar istifadə olunur.

## Açıq suallar

- `copy_fields` REY → MAH-da yalnız `nv_number` ilə uyğunlaşır. Bir müştərinin bir neçə müqaviləsi olsa, bütün
  uyğun MAH qeydlərinə yazılır (mövcud davranış).
- "Tamamlandı statusundan sonra məlumat yenilənir" tələbi bu ADR-də 7-ci bənd kimi şərh olunub. Nəzirə ilə
  dəqiqləşdirilməlidir.

## Yeniləmə 2026-12-09: imza altında yalnız təsdiq olunmuş məzmun

**Problem:** imzalı sənəd təsdiqləyicinin görmədiyi məzmunu daşıya bilərdi. Formula sahəsinin dəyəri (ADR-0030)
qeyd redaktə olunmadan yenidən hesablanır (`today()`, son tarix, əlaqəli qeydlər, formulanın özü dəyişəndə). Bu
yazı versiyanı artırmır və yenidən təsdiq (ADR-0034) tələb etmir. Son tarix isə ümumiyyətlə yenidən təsdiqə səbəb
olmur. Nəticədə `{{field.<formula>}}` olan şablonun imzalı nüsxəsi təsdiqdən sonra dəyişmiş rəqəmi imza altında
çıxara bilərdi. Qaralamada isə Word-un səhifə şəkli (`docProps/thumbnail.*`) imzanı göstərirdi.

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `signed_status_ids` dolu olan şablonda formula sahəsinin yer tutucusu qəbul olunmur: `422 validation_failed`, `field: signed_status_ids`, mesajda sahələrin adı. Yaratma, ayar dəyişmə və fayl əvəzləmə eyni yoxlamadan keçir | Formula dəyəri təsdiqdən asılı olmadan dəyişir. Yeganə etibarlı yol onu imzalı sənədə buraxmamaqdır. İmzasız (yalnız qaralama) şablonda formula sahəsi yenə istifadə oluna bilər | Təsdiq anında yer tutucu dəyərlərinin hash-ini saxlayıb imzalı render-də müqayisə etmək: daha geniş (seçim etiketlərinin, şəxs adlarının dəyişməsini də tutardı), amma yeni sütun, təsdiq axınında dəyişiklik və köhnə təsdiqlər üçün keçid tələb edir |
| İmzalı render-in qapısı (`signedAllowed`) da formula yer tutucusunu yoxlayır | Bu qaydadan əvvəl saxlanmış şablon imzalı sənəd çıxara bilməz; panel səbəbi göstərir | Miqrasiya ilə köhnə şablonları dəyişmək: şablonu admin özü düzəltməlidir |
| Son tarix (`due_date`) yer tutucu deyil (yalnız `title`, `key`, `today`, `field.<key>`); ona yalnız formula vasitəsilə çatmaq olar və bu da yuxarıdakı qayda ilə bağlanır | Yenidən təsdiq qaydasını dəyişmədən boşluq bağlanır | `due_date`-i yenidən təsdiq tətikləyicisinə əlavə etmək: son tarixin dəyişməsi bütün təsdiqli qeydləri geri qaytarardı |
| Qaralama render-i `docProps/thumbnail.*` faylını, onun `_rels/.rels` əlaqəsini və `[Content_Types].xml`-dəki `Override`-ı silir. İmzalı render-də şəkil qalır | Fayl menecerləri və poçt proqramları bu şəkli göstərir: qaralamada imza görünürdü | Şəkli boş şəkillə əvəz etmək: thumbnail `.wmf`/`.emf` də ola bilər, onların boş nüsxəsi yoxdur |
| Şablon faylının endirilməsi auditə yazılır: `document_template.downloaded` (aktor, fayl adı, ölçü, SHA-256). Hadisə yazılmasa, fayl verilmir | Fayl imza şəkillərini daşıyır: kim, hansı versiyanın nüsxəsini götürdü, bilinməlidir | — |
| Sənəd panelində mənbə, sahib və yeniləmə açarları yalnız izləyicinin gördüyü layihədən olduqda qaytarılır, əks halda `null` | Gizli layihənin qeyd açarı görünməməlidir (`issued` siyahısı ilə eyni qayda) | — |
| Sənəd yaradanda və yeniləyəndə mənbə qeyd `FOR UPDATE` ilə kilidlənir (`AddItemLink` kimi) | `FOR SHARE` ilə iki paralel yaratma əlaqə sayını eyni vaxtda oxuyub `MaxLinksPerItem` limitini keçə bilərdi | — |
| Miqrasiya 00063-ün Down hissəsi cədvəli silməzdən əvvəl şablon fayllarını purge növbəsinə yazır | `DROP TABLE` sətir trigger-lərini işə salmır: fayllar heç nəyə bağlı olmadan anbarda qalardı | — |

Qalan risk: seçim etiketləri, şəxs adları və iş sahəsinin saat qurşağı render anında oxunur. Onların dəyişməsi
təsdiqdən sonra imzalı mətndə görünə bilər. Lazım olsa, yuxarıdakı hash yanaşması ayrıca ADR ilə gəlir.
