# ADR-0097: Avtomatlaşdırma ilə sənəd buraxma və avtomatik təsdiq

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Miqrasiya: `00065_document_auto_issue.sql`
- Əsas: [ADR-0092](0092-document-templates.md) (sənəd şablonları), [ADR-0026](0026-four-eyes-approvals.md) və
  [ADR-0034](0034-approval-inbox-reapproval-deadlines.md) (təsdiq, yenidən təsdiq), [ADR-0056](0056-copy-fields-action.md)
  (uyğunlaşdırma sahəsi), [ADR-0093](0093-rules-after-automation.md) (qayda zənciri), [ADR-0017](0017-in-app-notifications.md) (bildirişlər)

## Kontekst

FinTez-də etibarnamə indi əl ilə yaradılır: REY qeydi → Sənədlər → "Etibarnamə yarat", sonra Elmar təsdiqləyir.
İstifadəçi qərarları (2026-12-09):

- MAH-da müştərinin aylıq qeydi **"Tamamlandı"** olan kimi etibarnamə avtomatik yaradılsın;
- müştərinin özü **və bütün sürücüləri** üçün;
- təsdiq addımı atlana bilsin: sənəd dərhal **imzalı** (təsdiqlənmiş) hazırlansın. Bu ayarlarda **seçim** olsun,
  **default olaraq sönülü** olsun;
- etibarnamə hazır olanda yuxarıda **səsli** və aydın bildiriş çıxsın. Ümumiyyətlə məlumat bildirişləri və xətalar
  yuxarıda göstərilsin.

MAH-da "Tamamlandı" üçün üç işarə tələb olunurdu (Ödədi, Portal, Etibarnamə). Etibarnamə işarəsini isə etibarnamənin
təsdiqi qoyur. Bu dövrəni istifadəçi belə həll etdi: "Tamamlandı" üçün Etibarnamə işarəsi artıq tələb olunmur, o
etibarnamə buraxılandan sonra avtomatik qoyulur.

## Qərar

### 1. Yeni qayda əməliyyatı: `issue_document`

```json
{"type": "issue_document", "template_id": "…", "match": "nv_number", "holders": "all", "approve": false}
```

| Ayar | Mənası |
|---|---|
| `template_id` | şablon (ADR-0092); arxivdə olmamalı və mənbə layihəsi olmalıdır |
| `match` | tətikləyən qeydi şablonun mənbə qeydinə bağlayan sahə (MAH → REY `nv_number`). Boşdursa, tətikləyən qeyd özü mənbədir |
| `holders` | `source` (default): yalnız mənbə qeydi; `all`: mənbə və onun bütün "kimin adına" alt qeydləri (sürücülər) |
| `approve` | sənədi dərhal təsdiqlə. **Default: söndürülüb** |

Yalnız `item.created` və `item.updated` tətiklərində işləyir. Bir qaydada bir şablon üçün bir əməliyyat olur. Qaydaları
yalnız adminlər idarə edir. Ayarlar → Avtomatlaşdırma ekranında "Sənəd yarat (şablondan)" kimi seçilir.

### 2. Bir dövrdə bir sənəd

Hər sənədin `document_issues.auto_key` açarı var: şablon, tətikləyən qeyd, dövr, mənbə və sahib. Dövr tətikləyən qeydin
**son tarixidir** (MAH-da ödəniş ayı). Son tarix yoxdursa, iş sahəsinin cari ayı götürülür. Advisory lock, onun içində
yoxlama və unikal indeks bunları təkrar buraxılışdan qoruyur:

- təkrarlanan job;
- "Tamamlandı" → geri açılma → yenə "Tamamlandı";
- qaydalar zənciri.

Seriyada əvvəlki sənəd varsa (canlı, ləğv olunmamış, hələ yenilənməmiş), yeni sənəd onun yenilənməsidir. "Yenilə"
düyməsində olduğu kimi, köhnəsi bitəndən sonrakı gündən başlayır. Beləcə müddət boşluqsuz davam edir.

Silinmiş sənəd həmin dövr üçün yenidən yaradılmır: silmək qəsdən edilən hərəkətdir. Lazım olsa, əl ilə yaradılır.

### 3. Avtomatik təsdiq — mövcud təsdiq mexanizmi ilə

`approve` açıq olanda sənəd şablonun imzalı statusuna (`signed_status_ids`, FinTez-də "Təsdiqləndi") keçirilir. Bu,
**adi `approval_requests` yazısı** ilə olur: sorğu açılır və həmin tranzaksiyada `approved` bağlanır. Bunun nəticələri:

- imzalı render qapısı (`signedAllowed`) dəyişmədən işləyir;
- yenidən təsdiq (ADR-0034) qüvvədədir: sonra sənədin məzmunu dəyişsə, təsdiq etibarsız olur, sənəd geri qayıdır və adi
  qaydada Elmarın təsdiqi tələb olunur;
- təsdiq tarixçəsində görünür.

**Kimin adına:** qaydanı `approve` ilə saxlayan admin (`approved_by`, server özü yazır, klientin dəyəri nəzərə alınmır).
O, təsdiqə əvvəlcədən icazə verən şəxsdir və audit jurnalında belə görünür:

- `automation_rule.created|updated` hadisəsində `auto_approves_documents: true` yazılır;
- `approval.applied` hadisəsində `auto: {rule_id, rule}` olur;
- tələb edən də, bağlayan da həmin admindir.

Admin artıq admin deyilsə və ya aktiv deyilsə, sənəd yenə yaradılır, amma **təsdiqlənmir**, adi təsdiqi gözləyir (log-da
səbəbi yazılır). Şablonun imzalı statusu təsdiq tələb etmirsə, iş axınında oraya keçid yoxdursa və ya siyasət silinibsə,
nəticə eynidir.

Alternativlər:

| Variant | Niyə yox |
|---|---|
| `document_issues`-da "avtomatik təsdiqlənib" bayrağı və `signedAllowed`-da ayrıca qayda | Yenidən təsdiq məntiqini ikinci dəfə yazmaq lazım gələrdi; sonrakı düzəliş imzanın altına düşərdi |
| `requested_by`-ı NULL etmək ("sistem təsdiqi") | Bütün təsdiq oxuyan kod (inbox, bildiriş, delegasiya) NULL-u nəzərə almalı olardı; məsul şəxs görünməzdi |
| Təsdiqi olduğu kimi saxlamaq (yalnız avtomatik yaratmaq) | `approve` söndürüləndə davranış elə budur; istifadəçi seçim istədi |

### 4. Zəncir: sənəd buraxılışı ayrıca mənbədir

MAH "Tamamlandı"nı özü də bir qayda qoyur (ADR-0093, birinci səviyyə). `issue_document` buraxılışı və təsdiqi
avtomatlaşdırma izi (`automation_depth`) **daşımır**, insanın təsdiqi kimi ayrıca mənbədir. Ona görə ETB-nin
"Etibarnamə təsdiqləndi → MAH və Reyestr" qaydası işləyir: MAH-da Etibarnamə işarəsi qoyulur, REY-də bitmə tarixi
yenilənir.

Sonsuz dövrə mümkün deyil. 2-ci bənddəki açar bir dövrdə ikinci sənədə icazə vermir, ondan sonrakı dəyişikliklər isə adi
qaydada bir səviyyə ilə məhdudlaşır.

Limitlər:

- bir tətik ən çox 5 mənbə qeydi tapır;
- hər mənbədə ən çox 20 sahib olur;
- hər sənəd mənbənin link limitinə (`MaxLinksPerItem`) daxildir.

### 5. Bildiriş: `document_ready`

Avtomatik təsdiqlənən sənəd üçün `document.ready` hadisəsi yazılır. Aktor sistemdir, ona görə qaydanı saxlayan admin də
bildiriş alır. Sənəd layihəsini görən bütün üzvlər (qonaqlar istisna) tətbiqdə bildiriş alır. Mattermost (chat webhook)
üçün mətn: "📄 ETB-12 … hazırdır: … avtomatik təsdiqləndi, imzalı sənəd yüklənə bilər".

### 6. UI: bildirişlər yuxarıda, səslə

- Bütün toast-lar (uğur, məlumat, xəta) ekranın **yuxarısında**, başlığın altında, ortada görünür. Əvvəl aşağı sağda
  idi. Xətalar əvvəlki kimi bağlanana qədər qalır (WCAG 2.2.1).
- Yeni `info` növü var. Gələn bildiriş yuxarıda göy rəngli toast kimi çıxır, onda "Aç" düyməsi olur və qısa iki tonlu
  **səs** çalınır. Səs Web Audio ilə yaradılır, fayl yüklənmir.
- Ayrıca push kanalı yoxdur. Bildiriş sayı onsuz da 30 saniyədən bir sorğulanır (ADR-0017). Say artanda son səhifə
  oxunur və əvvəl görülməmiş oxunmamış bildirişlər göstərilir. Bir sorğuda ən çox 3 toast çıxır. İlk yükləmədə köhnə
  bildirişlər göstərilmir.
- Səsi bildiriş panelindəki 🔊/🔇 düyməsi ilə söndürmək olar (brauzerdə saxlanır). Brauzer istifadəçi səhifəyə toxunana
  qədər səsi bloklaya bilər; o halda yalnız toast görünür.

## Nəticələr

- FinTez konfiqurasiyası (deploy-dan sonra, audit olunan API ilə, birbaşa SQL yox):
  1. MAH "üçü işarəli olanda Tamamlandı" qaydası və `complete_fields` Etibarnamə işarəsini tələb etməsin (Ödədi + Portal);
  2. yeni qayda: MAH, status "Tamamlandı" olanda → `issue_document` (ETB şablonu, `match: nv_number`, `holders: all`),
     "Başqa qaydaların dəyişikliklərində də işlə" açıq, `approve` **söndürülmüş**. Admin istəsə, ayarlardan açır.
- Avtomatik təsdiq dörd göz prinsipini qəsdən atlayır. Bu admin seçimidir, qayda səviyyəsindədir, auditə yazılır və
  default olaraq sönülüdür.
- Dövr son tarixə bağlıdır. Son tarixi olmayan qeydlərdə ay dəyişəndə eyni qeydin yenidən "Tamamlandı" olması yeni sənəd
  yaradır.

## Açıq suallar

- Avtomatik təsdiqlənmiş sənədin məzmunu sonra dəyişərsə, Elmar adi təsdiq sorğusu alır. Bu axın istifadəçi ilə yoxlanmalıdır.
- Bildiriş səsi bütün bildiriş növləri üçündür. Gələcəkdə növlərə görə seçim lazım ola bilər.
