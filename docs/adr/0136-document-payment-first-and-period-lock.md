# ADR-0136: Etibarnamə ödənişdən sonra; verilmiş sənədin tarixi yalnız admin tərəfindən, verildiyi gün

- Status: Qəbul edilib; "əvvəlcə ödəniş" hissəsini [ADR-0150](0150-issue-while-overdue.md) əvəz edib
- Tarix: 2026-12-16
- Miqrasiya: yoxdur
- Əsas: [ADR-0104](0104-manual-issue-payment-day.md) (əl ilə vermə), [ADR-0106](0106-document-payment-schedule.md)
  (ödəniş qrafiki), [ADR-0134](0134-per-customer-document-months.md) (müştərinin müddəti),
  [ADR-0135](0135-payment-undo-journal.md) (ödənişin geri alınması, eyni gün qaydası)

## Kontekst

İstifadəçi qərarı (2026-12-16): yeni müştəri deyilsə və ödəniş vaxtında ödəniş etməyibsə, ona **heç bir halda**
etibarnamə yaradılmamalıdır. Əvvəlcə ödəməlidir, sonra etibarnamə avtomatik yaranır. Etibarnamə yarandıqdan sonra
yalnız admin, yalnız həmin gün, onun tarixlərini düzəldə bilər.

Problem: əl ilə verəndə başlanğıc son ödənilmiş ayın son tarixindən hesablanır, sonra isə ADR-0106 bunu bu günü əhatə
edən dövrə qədər irəli çəkir. Ona görə ödəməyən müştəri kartdakı düymə ilə ödənilməmiş dövr üçün etibarnamə ala
bilirdi. Bundan əlavə, verilmiş sənədin tarixlərini istənilən üzv istənilən vaxt dəyişə bilirdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Şablonun aktiv **ödəniş qaydası** varsa (`issue_document`, `match` + `start_on`, şərtdə "layihə = X"), insan əl ilə vermək, sürücüyə vermək və ya "Yenilə" istəyəndə yoxlanılır: X layihəsində mənbə ilə eyni `match` dəyərli qeydlərdə son tarixi **bu gündən əvvəl** olan, `start_on` ("Ödədi") işarələnməmiş qeyd varsa, 409 `document_unpaid` qaytarılır | Ödəniş layihəsi və sahəsi artıq qaydadadır, ayrıca ayar lazım deyil. Ödəniş edilib "Ödədi" işarələnəndə həmin qayda sənədi özü verir | Şablonda ayrıca "ödəniş layihəsi" ayarı: eyni məlumat iki yerdə |
| Son tarixin günü hələ gecikmə sayılmır; passiv, silinmiş, "Tamamlandı"/"Ləğv" statuslu qeydlər sayılmır | İstifadəçi seçimi: "ödəniş günü keçəndə" | — |
| **Yeni müştəri** bloklanmır: ödənişi hələ gəlməyibsə, gecikmiş qeyd yoxdur. Qaydaların (sistemin) verdiyi sənədlər yoxlanılmır: yeni müqavilə qaydası və "Ödədi" qaydası ödənişin özüdür | Qadağa yalnız ödəməyən köhnə müştəriyə aiddir | — |
| Sənədlər panelində şablon üçün `unpaid` (`key`, `due`): düymə bağlanır, altında səbəb yazılır | İnsan nə üçün verə bilmədiyini görür | Yalnız xəta bildirişi: düyməyə basmadan bilinmir |
| Verilmiş, müddətli sənədin **başlanğıc və bitmə sahələri** (şablonun `start_field`, `end_field`) insan tərəfindən yalnız **admin** və yalnız sənədin **verildiyi gün** (iş sahəsinin saat qurşağı ilə) dəyişdirilə bilər; bitmə başlanğıcdan sonra, ən çox 120 ay. Digər sahələr əvvəlki kimidir. Sistem (qaydalar, ödənişin geri alınması) bu yoxlamadan keçmir | Etibarnamənin tarixi hüquqi mənadadır; səhv elə həmin gün düzəldilir, sonra tarix sabit qalır. "Ödədi"nin admin geri alması ilə eyni gün qaydası | Kilidsiz qalmaq: hər üzv istənilən vaxt dəyişə bilir. Tam kilid: verən zaman edilən səhv düzəldilə bilmir |

## Nəticələr

- API: `POST …/items/{n}/documents` və `POST …/documents/renew` → 409 `document_unpaid`; `GET …/items/{n}/documents`
  → `templates[].unpaid`; sənəd qeydinin tarix sahəsinin dəyişdirilməsi → 409 `document_period_admin` /
  `document_period_locked`, 422 (bitmə ≤ başlanğıc).
- Toplu redaktə ilə tarixləri admin də dəyişə bilmir (yalnız kartdan).
- Deploy anında prod-da gecikmiş, ödənilməmiş 4 MAH qeydi var (MAH-15, 34, 36, 52): bu müştərilərə ödənişə qədər
  etibarnamə əl ilə verilmir.
