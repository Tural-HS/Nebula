# ADR-0101: Sənədlərin ardıcıl nömrəsi (ETL-1, ETL-2, …) və sürücü formunda telefonun soruşulmaması

- Status: Qəbul edilib
- Tarix: 2026-12-10
- Miqrasiya: `00069_document_numbers.sql`
- Əsas: [ADR-0092](0092-document-templates.md) (sənəd şablonları), [ADR-0097](0097-auto-issue-documents.md) (avtomatik sənəd),
  [ADR-0098](0098-document-output-name-issued.md) (fayl adı), [ADR-0099](0099-driver-documents.md) (sürücülər)

## Kontekst

İstifadəçinin istəkləri (2026-12-10):

- Etibarnamənin yuxarısındakı kod indi müştərinin telefonundan qurulur: `EETL {{field.phone | phone_local}}`. Bunun
  əvəzinə kod **ETL-1** ilə başlamalı və verilmə sırası ilə davam etməlidir: ETL-1, ETL-2, …
- Əlavə sürücünün məlumatı doldurulanda telefon nömrəsi soruşulmamalıdır.

Nömrə hüquqi sənədin üzərindədir, ona görə:

- iki sənəd eyni nömrəni ala bilməz;
- verilmiş nömrə dəyişmir;
- silinmiş sənədin nömrəsi başqasına verilmir.

Sənəd həm əl ilə, həm də avtomatik verilə bilər (ADR-0097). Hər ikisi eyni vaxtda işləyə bilər.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Şablonun öz sayğacı var: `number_prefix` (məs. `ETL-`) və `next_number`. Prefiks boşdursa, şablon nömrə vermir. | Hər sənəd növünün öz seriyası olur. Prefiks qoyulan an seriya 1-dən başlayır. | Postgres `SEQUENCE`: geri qaytarılan tranzaksiyada nömrə itir, yəni boşluq yaranır. Şablon başına ayrıca sequence də DDL tələb edir. İş sahəsi üzrə vahid sayğac: fərqli sənəd növləri bir-birinin nömrəsini "yeyərdi". |
| Nömrə sənədi verən tranzaksiyada `UPDATE document_templates SET next_number = next_number + 1 … RETURNING` ilə götürülür. | Sətir kilidi eyni anda verilən sənədləri növbəyə düzür, hər biri öz nömrəsini alır. Tranzaksiya geri qaytarılsa, sayğac da geri qayıdır və nömrə itmir. Prefiks də eyni əmrdə oxunur, köhnə nüsxədən götürülmür. | `SELECT max(...) + 1`: paralel verilmədə iki sənəd eyni nömrəni alar. Advisory lock: sətir kilidi onsuz da var. |
| Nömrə `document_issues.doc_number` sütununda **dondurulur**. `(template_id, doc_number)` unikal indeksdir. | Sənəd yenidən hazırlansa, prefiks dəyişsə və ya şablon yenilənsə, nömrə eyni qalır. Unikal indeks son müdafiə xəttidir. | Nömrəni hər dəfə yenidən hesablamaq: prefiks dəyişəndə köhnə sənədlərin nömrəsi də dəyişərdi. |
| Sayğac yalnız artır. Prefiks dəyişsə də sayğac sıfırlanmır. | Silinmiş sənədin nömrəsi və köhnə prefikslə verilmiş nömrə bir daha verilmir. | Prefiks dəyişəndə 1-dən başlamaq: prefiks geri qaytarılsa, nömrələr təkrarlanardı. |
| Yeniləmə (renew), seriya üzrə avtomatik verilmə və sürücü sənədi öz **yeni** nömrəsini alır. | Hər sənəd ayrıca hüquqi sənəddir. Bütün yollar eyni `issueTx` funksiyasından keçir. | Seriyaya bir nömrə vermək: eyni nömrəli iki etibarnamə qarışıqlıq yaradar. |
| `{{doc_number}}` yer tutucusu həm sənədin mətnində, həm də `output_name` daxilində işlənə bilər. | Sənədin kodu (`№ {{doc_number}}`) və fayl adı (`{{title \| upper}} - {{doc_number}}`) eyni nömrəni göstərir. Bu qeydin məzmunu deyil, ona görə təsdiq siyasətinin izlədiyi sahələrə aid deyil (`key` və `issued` kimi). | — |
| Şablon `{{doc_number}}` işlədirsə, amma prefiksi yoxdursa, saxlanması rədd edilir (`422 number_prefix`). | Əks halda bütün sənədlərdə nömrə səssizcə boş qalardı. | Boş dəyər göstərmək: səhv sənəd müştəriyə gedənə qədər görünməzdi. |
| Eyni iş sahəsində iki şablon eyni prefiksi (böyük-kiçik hərf fərq etmir) işlədə bilməz. Prefiks ən çox 20 simvoldur; `/ \ { }` və idarəetmə simvolları qadağandır. | İki şablon eyni "ETL-1"-i verməsin. Prefiks fayl adına da düşür. | — |
| Artıq verilmiş etibarnamələr nömrəsiz qalır (`doc_number` NULL) və köhnə EETL kodlarını saxlayır. Yeni seriya ETL-1-dən başlayır. | İstifadəçinin qərarıdır (2026-12-10). | Köhnələrə ETL nömrəsi vermək: istifadəçi istəmədi. |
| Nömrə sənəd panelində və sürücülər blokunda göstərilir. `document.issued` audit hadisəsinə də yazılır. | Nömrəyə görə axtarmaq və yoxlamaq olur. | — |
| Sürücü əlavə etmə formu (sürücülər bloku, ADR-0099) yalnız **sənədin çap etdiyi** sahələri soruşur: şablonun `holder_fields` siyahısından faylda və ya `output_name`-də `{{field.X}}` kimi işlənənlər, üstəgəl tipin məcburi sahələri. Server bunu `holder_form_fields` kimi qaytarır. Yeni lizinq formundakı "Əlavə sürücü olacaq?" hissəsi də eyni qaydanı işlədir: `document-holders` cavabında `form_fields` həmin tipə sənəd verən şablonların çap etdiyi sahələrin birləşməsidir. | Kod artıq telefondan qurulmadığı üçün sürücünün telefonu sənəddə yoxdur. Sənədin işlətmədiyi məlumatı soruşmaq lazım deyil. Qayda məlumatdan çıxır: yeni sahə sənədə əlavə olunanda formda da görünür. | Telefon sahəsini kodda gizlətmək: konkret bir sahənin adı koda yazılmamalıdır. Telefonu `surucu` tipindən çıxarmaq: şablonun `holder_fields` siyahısı onu hələ də göstərir, saxlanmazdı. |

## Nəticələr

- Prod quraşdırması (audit-li API ilə, SQL ilə yox): ETB şablonunda `number_prefix = "ETL-"`, faylda
  `№ EETL {{field.phone | phone_local}}` əvəzinə `№ {{doc_number}}` və `output_name = "{{title}}"` (fayl adı sahibin adıdır).
  Şablonu yeniləyən skriptlər `number_prefix`-i də göndərməlidir: ayarlar tam əvəz olunur. Prefiks göndərilməsə, sənəd
  `{{doc_number}}` işlətdiyi üçün yeniləmə rədd edilir.
- Şablondakı `{{field.phone}}` götürüləndən sonra sürücü formu telefonu soruşmur. Telefonsuz sürücünün sənədi tam
  hazırlanır, çünki heç bir yer tutucu telefon tələb etmir. `surucu` tipində telefon məcburi olmamalıdır.
- Nömrə yalnız sənəd **verildikdə** götürülür. Sonra sənəd silinsə, ləğv edilsə və ya yenidən hazırlansa, nömrə dəyişmir
  və başqasına verilmir. Seriyada boşluq yalnız silinmiş sənədin yerində qalır.
- Eyni şablondan paralel verilən sənədlər sayğac sətrində qısa müddət növbəyə düzülür. Bu, tranzaksiyanın sonuna qədər
  davam edir. Sənəd vermə tez-tez baş vermir, ona görə bu, problem deyil.
- Testlər: paralel verilmədə nömrələrin unikal və boşluqsuz olması, yenidən hazırlama, yeniləmə, silmə və prefiks
  dəyişikliyi (`documents_number_integration_test.go`). Sürücü formunda telefonun soruşulmaması: vitest və
  `e2e/drivers.spec.ts`.
