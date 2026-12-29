# ADR-0095: Verilmiş sənədlərin PDF-i (Gotenberg) və qeyddə önizləmə

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Əsas: [ADR-0015](0015-production-compose-on-vps.md), [ADR-0022](0022-attachments-markdown.md), [ADR-0092](0092-document-templates.md)

## Kontekst

ADR-0092 sənədləri yalnız .docx kimi yaradırdı; PDF üçün LibreOffice/Gotenberg o vaxt rədd edilmişdi (~1 GB image,
yeni hücum səthi, istifadəçi PDF istəmədi). İndi tələb dəyişib:

- müştəri etibarnaməni imzalamır; etibarnamə təsdiqlə qüvvəyə minir, imza və möhür şəkilləri sənədə təsdiqdən sonra
  düşür (ADR-0092, `nebula:signature`);
- imzalı sənəd həm .docx, həm .pdf kimi yüklənməlidir, REY qeydindən də;
- etibarnamə qeydinə girəndə sənəd PDF kimi açıq göstərilməlidir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Gotenberg 9 sidecar, **yalnız LibreOffice** image-i (`9.13.0-libreoffice`, digest ilə) | Word düzülüşünü (şriftlər, imza/möhür şəkilləri) ən dəqiq saxlayan açıq mənbəli çevirici; Chromium-suz image ~380 MB, Chromium hücum səthi yoxdur | Go-da PDF yaratmaq: Word şablonunu yenidən çəkmək lazımdır, admin şablonu Word-də dəyişə bilməz; brauzerdə .docx önizləmə (JS): PDF deyil, düzülüş fərqlənir, yükləmə yenə .docx qalır |
| Ayrıca `docconv` şəbəkəsi, `internal: true`; yalnız Nebula qoşulur; port açılmır | Çeviricidən kənara yol yoxdur (sənəddəki xarici keçidlər, SSRF); başqa servis ona çata bilmir | Mövcud `edge` şəbəkəsi: internetə çıxışı var |
| Yalnız `/forms/libreoffice/convert` işləyir: `--api-disable-download-from`, `--webhook-disable`, `--pdf-disable-routes`, `--pdf-disable-stages` | Lazım olmayan hər imkan bağlıdır (URL-dən yükləmə, webhook, PDF əməliyyatları) | Standart quraşdırma: SSRF və əlavə səth |
| Hardening: read-only FS, `cap_drop: ALL`, `no-new-privileges`, tmpfs `/tmp` və profil, 1 GB / 1 CPU / 256 pid limiti, `--libreoffice-max-memory=700MB`, növbə 10 | Digər servislərlə eyni invariantlar (ADR-0015); qaçaq çevirmə konteyneri deyil, yalnız LibreOffice-i yenidən başladır | — |
| Nebula çeviriciyə `safehttp` olmadan müraciət edir; ünvan yalnız operatorun `NEBULA_PDF_CONVERTER_URL`-idir, yönləndirmə qəbul edilmir, cavab ≤ 20 MiB və `%PDF-` ilə başlamalıdır | Ünvan qəsdən daxili şəbəkədədir və istifadəçidən gəlmir; `safehttp` özəl ünvanları bloklayır | — |
| `POST …/documents/render` `format: "docx" \| "pdf"` qəbul edir; PDF də fayl (attachment) kimi saxlanır, audit hadisəsi eynidir | İmzalı sənədin hər iki formatı qeyddə qalır, kim nə vaxt yaratdığı görünür | Hər yükləmədə yenidən çevirib saxlamamaq: kimin hansı sənədi götürdüyü itərdi |
| `GET …/documents/preview`: sənədin cari halını PDF kimi qaytarır (təsdiqlidirsə imzalı, deyilsə qaralama), saxlanmır; yalnız üzvlər (render ilə eyni hüquq) | Qeydə girəndə sənəd görünür, amma hər baxış fayl yaratmır | Önizləməni fayl kimi saxlamaq: hər açılışda fayl yığılardı |
| İmzalı önizləmə hər dəfə audit hadisəsi yazır (`document.previewed`, PDF-in SHA-256-ı ilə), qaralama yazmır; hadisə yazılmasa önizləmə verilmir | Önizləmədən PDF saxlamaq olar: imzalı surət şablon yükləməsi kimi uçota alınır (ADR-0092) | Önizləmədə yalnız qaralama: istifadəçi təsdiqlənmiş sənədi görmək istəyir |
| Önizləmə üçün yaddaşda kiçik LRU keş (32 sənəd, .docx-in SHA-256-ı ilə); şəxs başına 30/dəq limit | Dəyişməyən sənədi yenidən açmaq çevirmə tələb etmir; açar məzmundur, ona görə köhnəlmiş nəticə qaytarıla bilməz | Keşsiz: hər açılış ~0,5–1 s LibreOffice |
| Çevirici işləməyəndə 503 `pdf_unavailable`, çeviricinin öz mətni göstərilmir; .docx işləməyə davam edir | Çevirici əlavə imkandır, əsas axını dayandırmamalıdır | — |
| UI: brauzer önizləməni bearer token ilə blob kimi alır və `<iframe src="blob:…">`-da göstərir; CSP-də yalnız `frame-src blob:` açılır | Token URL-ə düşmür; başqa heç nə çərçivəyə alınmır (`frame-ancestors 'none'` qalır) | `frame-src 'self'` ilə birbaşa URL: token cookie-də olmalı idi; pdf.js: böyük asılılıq |
| REY qeydinin "Verilmiş sənədlər" siyahısında təsdiqlənmiş sənədlərin yanında DOCX və PDF düymələri (`signed_allowed` hər sənəd üçün) | İmzalı etibarnamə ETB-yə keçmədən müştəri qeydindən götürülür | — |

## Nəticələr

- Yeni servis `gotenberg` (prod və dev compose); boşda ~110 MB RAM. `NEBULA_PDF_CONVERTER_URL` boşdursa PDF
  düymələri və önizləmə görünmür (`pdf_enabled: false`), .docx əvvəlki kimi işləyir.
- Şriftlər: image-də Liberation (Arial/Times New Roman ilə ölçü uyğun) və Carlito (Calibri) var; FinTez etibarnamə
  şablonu düzgün çevrilir. Başqa şrift işlədən şablonlarda düzülüş bir qədər fərqlənə bilər.
- Gotenberg yeniləmələri: digest `deploy/production/compose.yaml`-da və `docker-compose.yml`-da birlikdə dəyişir.
- Layihə kartlarında açıqlama artıq kartın içində deyil, üstünə gələndə (və fokusda) kiçik izah kimi görünür; layihə
  səhifəsində açıqlama başlığın altında bir sətirlik məlumat zolağıdır (ETB: "REY-dən yaradılır").

## Əlavə (2026-12-29): telefonda önizləmə

Telefon brauzerləri PDF-i çərçivədə düzgün göstərmir (iOS yalnız birinci səhifəni, Android heç nəyi). Toxunma ekranlı cihazlarda
(`TOUCH_ONLY`) önizləmə eyni blob-dan pdf.js ilə səhifə-səhifə çəkilir (`PdfPages`, ən çox 20 səhifə), "Böyüt" iki dəfə
böyüdür. pdf.js artıq məktub vərəqi üçün var (ADR-0115), yalnız önizləmə açılanda yüklənir. Kompüterdə `<iframe>` qalır: brauzerin
öz çap və axtarış düymələri var. CSP dəyişmir.
