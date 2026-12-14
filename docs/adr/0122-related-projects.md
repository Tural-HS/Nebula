# ADR-0122: Layihənin içində əlaqəli layihələrə keçid

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Miqrasiya: `00079_project_relations.sql` (yeni, boş cədvəl)
- Əsas: [ADR-0013](0013-project-privacy.md) (layihə görünürlüyü), [ADR-0043](0043-workspace-api-tokens.md) (servis
  tokenləri), [ADR-0056](0056-copy-fields-action.md) və [ADR-0079](0079-create-linked-items.md) (başqa layihəyə yazan
  qaydalar), [ADR-0075](0075-year-tabs-above-the-table.md) (dövr cədvəli), [ADR-0089](0089-linked-overdue-risk.md) və
  [ADR-0102](0102-cumulative-link-lateness.md) (əlaqəli formula), [ADR-0092](0092-document-templates.md),
  [ADR-0097](0097-auto-issue-documents.md), [ADR-0107](0107-auto-number-and-document-register.md),
  [ADR-0111](0111-outgoing-letter-blank.md) (sənəd şablonu, reyestr), ADR-0120 (gecikənlər RSK-ya)

## Kontekst

İstifadəçi: "layihələrin içində bir-biri ilə əlaqəli layihələr üçün keçid olsun". FinTez-də beş layihə bir yerdə
işləyir:

- **REY** (lizinq reyestri) → **MAH** (aylıq ödənişlər; REY-in risk formulası MAH-ı oxuyur, qaydalar REY-dən MAH-a
  köçürür);
- **REY** → **ETB** (etibarnamələr REY qeydindən buraxılır: şablonun `source_project_id`-i);
- **ETB** → **RST** (məktubların qeydiyyatı: şablonun `register.project`-i);
- **MAH** → **RSK** (güzəşti keçən gecikənlər RSK-ya düşür: `item.late` qaydası, `create_linked`/`delete_linked`).

İndi bir layihədən digərinə keçmək üçün breadcrumb-dakı ümumi layihə siyahısını açmaq lazımdır: orada bütün
layihələr var, hansının bu layihə ilə işlədiyi görünmür.

Bu bağlantıların hamısı artıq konfiqurasiyada yazılıb. Sual: keçidləri oradan avtomatik çıxarmaq, admin əl ilə
siyahı versin, yoxsa hər ikisi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| **Hər ikisi:** qrup konfiqurasiyadan **avtomatik** çıxarılır, admin layihə ayarlarında **əlavə edə** və **gizlədə** bilər (istifadəçinin seçimi, 2026-12-14) | Deploy-dan sonra prod-da heç bir ayar olmadan işləyir (5 layihənin hamısı artıq bağlıdır). Konfiqurasiya dəyişəndə (yeni şablon, yeni qayda) keçidlər özü yenilənir. Avtomatikanın görmədiyi (məs. heç bir ayarla bağlı olmayan iki layihə) və ya lazımsız saydığı bağlantı admində qalır | **Yalnız avtomatik:** lazımsız keçidi gizlətmək olmur. **Yalnız admin siyahısı:** deploy-dan sonra 5 layihədə əl ilə ayar, yeni layihədə unudulur, konfiqurasiya ilə ayrışır |
| **Bütün qrup** göstərilir (bağlantılar üzrə əlçatan bütün layihələr, zəncir boyu), birbaşa qonşular yox (istifadəçinin seçimi) | REY, MAH, ETB, RST, RSK bir iş axınıdır: hər birinin içində qalan dördü görünür. RST-dən REY-ə (ETB üzərindən) bir kliklə keçmək olur | Yalnız birbaşa: RST-də yalnız ETB, RSK-da yalnız MAH görünərdi, zəncirdə gəzmək üçün iki-üç klik |
| **Avtomatik bağlantı mənbələri:** (1) canlı sənəd şablonu: `project_id` ↔ `source_project_id`; (2) şablonun reyestri: `project_id` ↔ `register.project`; (3) **aktiv** qayda: `project` şərti (`eq`/`in`) olan qaydanın `copy_fields`/`create_linked`/`delete_linked` hədəf layihəsi; (4) əlaqəli formula: default tipində formula sahəsi olan layihə ↔ formulanın `link.project_id`-i; (5) dövr cədvəli: `project_rules.periods.project` | Bunlar "bu layihənin qeydləri o layihənin qeydlərini yaradır/oxuyur/dəyişir" deməkdir: işdə bir yerdə istifadə olunan layihələr. Bağlantılar hər iki istiqamətdə sayılır | `project` şərti olmayan qayda (bütün layihələr üçün): heç bir layihə cütünü ifadə etmir, qrupları birləşdirib hər şeyi bir-birinə bağlayardı. Söndürülmüş qayda və arxivlənmiş şablon: artıq işləmir. Item linkləri (`item_links`): qeyd səviyyəsindədir, istənilən iki qeyd təsadüfən bağlana bilər, layihə əlaqəsi demək deyil. `remind_project`: xatırlatma kimə gedəcəyini deyir, iş axını deyil |
| Formula sahəsi layihəyə **default tipi** ilə bağlanır | Sahələr workspace-ə aiddir, tiplərə bağlanır. Layihənin default tipi ([ADR-0087](0087-calendar-card-chips-and-default-type.md)) onun əsas tipidir (REY → lizinq). Ucuz və dəqiq | Layihədə həmin tipdən qeyd olub-olmadığını yoxlamaq: böyük `items` cədvəlində sorğu, təsadüfi bir qeyd layihəni bağlayardı |
| Admin düzəlişi: `project_relations` cədvəli (miqrasiya 00079), `mode = 'add'` və ya `'hide'`. **Əlavə** iki layihəni bağlayır (avtomatik bağlantı kimi, hər iki istiqamətdə, qruplar birləşir). **Gizlətmə** yalnız həmin layihənin zolağına aiddir | "Əlavə" gözlənildiyi kimi işləyir: A-ya B əlavə edilibsə, B-də də A görünür. "Gizlət" sadə qaydadır: bu layihədə görünməsin; qrupu başqa layihələr üçün sındırmır | Gizlətmə bağlantını kəssin: zəncirin ortasında gizlədilən layihə qrupu ikiyə bölərdi, nəticə gözlənilməz olardı. `project_rules`-a jsonb: o, tam əvəz olunan böyük obyektdir, köhnə UI-ın saxlaması yeni sahəni silə bilərdi; FK yoxdur, silinmiş layihə ilişib qalardı |
| Cədvəldə FK (`ON DELETE CASCADE`), `project_id <> other_id`, siyahı başına ən çoxu 20, eyni layihə iki siyahıda ola bilməz, yalnız aktiv layihə; layihə sətri `FOR UPDATE` ilə kilidlənir; dəyişiklik **`project.relations_updated`** audit hadisəsi (dəyişiklik yoxdursa, hadisə yazılmır) | Konfiqurasiya audit olunan API ilə dəyişir (layihə qaydası); iki admin eyni anda saxlayanda biri digərini yarımçıq üstələmir | — |
| **Görünürlük:** zolaqda yalnız istifadəçinin aça bildiyi layihələr (ADR-0013: workspace layihəsi, gizli layihənin üzvü, admin; servis tokeni yalnız öz siyahısındakılar). Qrup **yalnız görünən layihələr üzərindən** gəzilir | Gizli layihə görünmür və onun üzərindən bağlanan layihələr də görünmür: gizli layihənin varlığı və bağlantıları sızmır | Bütün layihələr üzərindən gəzib nəticəni süzmək: gizli layihənin vasitəçi olduğu dolayı yolla bilinərdi |
| Sıra: **açar üzrə** (ETB · MAH · REY · RSK · RST), cari layihə işarəli (`aria-current="page"`); ən çoxu 20 (cari həmişə daxil) | Hər layihədə eyni sıra: tablar səhifədən səhifəyə yerini dəyişmir | Qrafda məsafəyə görə: hər layihədə fərqli sıra |
| Qrupda istifadəçinin görə biləcəyi başqa layihə yoxdursa, zolaq **göstərilmir** | Tək layihədə boş zolaq yer tutmasın | — |
| **UI:** siyahının üstündə bir sətirlik nazik zolaq ("Əlaqəli layihələr:" + tablar). Masaüstündə açar + ad, telefonda yalnız açar, sətir yana sürüşür, heç vaxt ikinci sətrə keçmir; toxunma hədəfi ≥ 32 px. Ayarlar: "Layihə ayarları" → "Əlaqəli layihələr" (avtomatik bağlılar oxunur, "Layihə əlavə et", "Bu layihədə gizlət") | Başlıqda yer yoxdur (telefonda başlıq artıq "⋯" menyusuna yığılır). Zolaq tablar kimi oxunur, mobil üçün kompaktdır | Başlıqdakı breadcrumb menyusu: gizli, iki klik. Sol panel: Nebula-da layihə üçün yan panel yoxdur |
| API: `GET …/projects/{key}/related` (layihəni görə bilən hər kəs), `GET/PUT …/projects/{key}/related/settings` (admin+) | Mövcud layihə route-larının qaydası: `loadProject` görünürlüyü yoxlayır, yazma admin-dir | — |

## Nəticələr

- Deploy-dan sonra REY, MAH, ETB, RST, RSK-nın hər birində qalan dördünə keçid görünür; heç bir prod ayarı lazım
  deyil. RSK-nın MAH ilə bağlantısı ADR-0120-nin qaydalarından gəlir (`project` şərti ilə): o qaydalar olmasa,
  RSK zolağa düşmür, admin onu əl ilə əlavə edə bilər.
- Yeni şablon, reyestr və ya qayda əlavə ediləndə zolaq özü yenilənir (5 dəqiqəlik keş, layihə ayarları
  dəyişəndə dərhal).
- Avtomatika səhv qrup qurarsa (məs. bir qayda iki əlaqəsiz layihəni bağlayır), admin hər iki layihədə
  gizlədə bilər; gizlətmə qrupu sındırmır, yalnız həmin layihənin zolağını süzür.
- Bilinən məhdudiyyət: formula bağlantısı yalnız default tipi olan layihəyə düşür. Default tipi olmayan layihə
  formulası ilə bağlanmır (admin əl ilə əlavə edə bilər).
