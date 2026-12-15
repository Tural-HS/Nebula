# ADR-0130: Toplu status dəyişikliyi status adı ilə

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: yoxdur
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md) (toplu redaktə), [ADR-0099](0099-driver-documents.md) (sürücü kartı)

## Kontekst

Hər tapşırıq növünün öz iş axını (workflow) və öz statusları var. REY layihəsində iki növ var: lizinq kartı və
sürücü kartı, hər ikisinin iş axınında **"Aktiv"** adlı ayrı status var.

Cədvəlin toplu zolağı statusları iş sahəsinin bütün növlərindən id üzrə yığırdı, ona görə siyahıda iki "Aktiv"
görünürdü. İstifadəçi lizinq sətirləri üçün sürücünün "Aktiv"ini seçəndə server hər sətri rədd etdi
(`status does not belong to this item type's workflow`) və heç nə dəyişmədi. Server də bir `status_id` qəbul edirdi,
yəni müxtəlif növlü seçim üçün düzgün sorğu göndərmək mümkün deyildi. Status filtrlərində də eyni ad iki dəfə
görünürdü və hər biri yalnız bir növü süzürdü.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Toplu zolaqda status **adı** seçilir: yalnız seçilən bütün sətirlərin növlərində olan adlar, hər ad bir dəfə, ilk seçilən sətrin iş axını sırası ilə | İstifadəçi "Aktiv" deyir, hansı iş axınının "Aktiv"i olduğunu yox | Növ adı ilə "Aktiv (Sürücü)": seçim yenə səhv ola bilər |
| Ortaq ad yoxdursa, siyahı söndürülür və "Seçilənlərin ortaq statusu yoxdur" yazılır | Boş siyahı səbəbi demir | — |
| API: `POST …/items/bulk`-da hər sətrin öz `items[].status_id`-si ola bilər. Ya hamısında, ya heç birində; ümumi `status_id` ilə birlikdə olmaz | Hamısı bir tranzaksiyada qalır (hamısı və ya heç biri), hər sətir öz iş axınında yoxlanır, audit hər sətir üçün ayrıca `item.updated` (eyni `bulk_id`) | Server ad üzrə xəritələsin (`status_name`): adın yazılışı/dəyişdirilməsi serverdə əlavə qayda olardı, id isə dəqiqdir. Hər növ üçün ayrı sorğu: "hamısı və ya heç biri" pozulur |
| Ümumi `status_id` qalır (geri qaytarma və köhnə klientlər üçün) | Geri qaytarma hər əvvəlki status üçün bir sorğudur, o da bir növdür | — |
| Status filtrləri (Filtrlər pəncərəsi, cədvəlin Status sütunu, filtr çipi) adı bir dəfə göstərir; seçmək o adın bütün status id-lərini filtrə qoyur | Eyni addan iki qutu çaşdırırdı; URL və saxlanmış görünüşlər əvvəlki kimi id siyahısıdır | Filtri ada keçirmək: saxlanmış görünüşlərin formatı dəyişərdi |

Lövhə (board) sütunları artıq eyni adlı statusları birləşdirirdi; dəyişməyib.

## Nəticələr

- Ad müqayisəsi böyük-kiçik hərfə həssas deyil (server də iş axınında adları belə unikal saxlayır).
- Köhnə saxlanmış filtrdə adın yalnız bir id-si varsa, ad seçilmiş görünür; filtri dəyişəndə adın bütün id-ləri
  yazılır.
- Geri qaytarma: əvvəlki image `items[].status_id`-ni tanımır (naməlum açar → 400); miqrasiya yoxdur.
