# ADR-0112: Tarix sahəsində "yeni qeyddə bu günün tarixi"

- Status: Qəbul edilib
- Tarix: 2026-12-12
- Əsas: [ADR-0105](0105-card-badges.md), [ADR-0107](0107-auto-number-and-document-register.md),
  [ADR-0111](0111-outgoing-letter-blank.md)

## Kontekst

"Məktubların qeydiyyatı"nda (RST) qeydin tarixi (`reg_date`) yalnız etibarnamə və "Gedən sənəd yarat" ilə
yaradılan məktublarda avtomatik yazılırdı. Adi "+ Yeni" forması ilə yaradılan gedən və daxil olan qeydlər tarixsiz
qalırdı (RST-131, RST-132). İstifadəçi: "məktubların reyestri avtomatik tarix qoymur".

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Tarix sahəsinin ayarı `options.default_today` (admin, sahə ayarlarında; `field.updated` auditdə) | Qayda sahəyə aiddir: `reg_date` hər iki növdə (gedən, daxil olan) eyni sahədir | Avtomatika qaydası "bu gün" dəyəri ilə: qayda yaradılandan sonra işləyir və əl ilə verilən tarixi ayırd etmir |
| Yeni qeyddə sahə **verilməyibsə** iş sahəsinin yerli tarixi yazılır. Verilən tarix və açıq `null` saxlanılır | Köhnə məktubu qeydə alan tarixi özü yazır | Hər zaman bu gün: keçmiş tarixli qeydi pozar |
| Tarix yoxlamadan əvvəl yazılır (məcburi sahə və düsturlar onu görür) | Məcburi tarix sahəsi də boş forma ilə yaradıla bilir | — |
| İdxal (CSV) bu ayarı tətbiq etmir | Fayldakı boş tarix "bilinmir" deməkdir, idxal günü deyil | — |
| Mövcud qeydlərə toxunulmur | Ayar yalnız yeni qeydlərə aiddir; köhnələr ayrıca, audit olunan dəyişikliklə doldurulur | — |

## Nəticələr

- Miqrasiya yoxdur: ayar `field_definitions.options` içindədir.
- Prod: `reg_date`-də ayar yandırılır; RST-131 və RST-132-yə yaradılma günü (12.12.2026) yazılır.
- Testlər: `default_today_integration_test.go`.
