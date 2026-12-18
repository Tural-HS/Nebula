# ADR-0141: MAH etibarnaməsi yalnız "Tamamlandı" ilə, müştəriyə əl ilə etibarnamə yoxdur

- Status: Qəbul edilib
- Tarix: 2026-12-17
- Miqrasiya: yoxdur
- Əsas: [ADR-0097](0097-auto-issue-documents.md) (avtomatik etibarnamə), [ADR-0106](0106-document-payment-schedule.md)
  (ödəniş qrafiki), [ADR-0136](0136-document-payment-first-and-period-lock.md) (ödəniş olmadan etibarnamə yoxdur)

## Kontekst

İstifadəçi (2026-12-17): MAH-da etibarnamələr yalnız "Tamamlandı" statusu ilə avtomatik yaranmalıdır. "Tamamlandı"
üçün şərtlər "Ödədi" və "Portal"dır. Müştəriyə etibarnaməni əl ilə yaratmaq olmaz, yalnız yeni müştəri (müqavilə)
yaradılanda yaranır.

İndiki vəziyyət:

- "MAH: Ödədi işarələnəndə etibarnamə" qaydası etibarnaməni "Ödədi" işarələnəndə verirdi, "Portal" işarələnməmiş olsa da.
  Bu gün belə yaranan ETB-94 səhvən silindi.
- "MAH: ödədi və portal işarəli olanda Tamamlandı" qaydası statusu artıq düzgün qoyur.
- Kartdakı "Etibarnamə yarat" və sənəddəki "Yenilə" düymələri ilə müştəriyə istənilən vaxt etibarnamə verilə bilirdi
  (ADR-0136-dan sonra yalnız gecikmiş ödəniş olmayanda).

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `issue_document` əməliyyatında yeni seçim **`exclusive`**: belə qayda olan şablonda müştərinin (mənbənin) öz etibarnaməsini **heç kim** (admin də) əl ilə vermir və yeniləmir (409 `document_auto_only`) | Etibarnamə yalnız iki halda yaranır: yeni müqavilə və tamamlanmış ödəniş | Bütün qaydalı şablonlara avtomatik tətbiq: köhnə iş axınlarını (ADR-0104, ADR-0134 və testlər) sındırırdı. Şablonda bayraq: miqrasiya tələb edirdi, qayda isə onsuz da "kim verir" sualının cavabıdır |
| Sürücülərin etibarnaməsi düymə ilə **verilməyə davam edir** | 16.12 qərarı: sürücü etibarnaməsi yalnız düymə ilə. İstifadəçi bu gün yalnız müştərini dedi | Sürücüləri də bağlamaq: sürücü əlavə olunanda etibarnamə heç yaranmazdı |
| `holders: trigger` qaydasında `exclusive` qəbul edilmir (422) | O qayda mənbəyə sənəd vermir | — |
| Panel `templates[].auto_only` qaytarır: kartda "Kimə" siyahısında müştəri yoxdur, sürücü yoxdursa düymə bağlıdır və izah görünür | İstifadəçi səhvi əvvəlcədən görür | Yalnız server xətası: düymə basılandan sonra öyrənərdi |
| Prod konfiqurasiyası (audit olunan store ilə): MAH qaydası "MAH: Tamamlandı olanda etibarnamə" olur: şərt `changed status_id` + `status_category = done`, `exclusive`. REY "yeni müqavilə → etibarnamə" qaydasına `exclusive` | "Ödədi" artıq tək başına etibarnamə vermir | — |

## Nəticələr

- "Ödədi" işarələnib "Portal" işarələnməyibsə, etibarnamə yaranmır. İkisi də işarələnəndə MAH "Tamamlandı" olur və
  etibarnamə yaranır (qayda `after_automation` ilə status dəyişikliyinə reaksiya verir). Etibarnamənin tarixləri
  əvvəlki kimi ödəniş qrafikindən gəlir (ADR-0106).
- Səhv silinən etibarnaməni admin "Bərpa et" ilə qaytarır (ADR-0140). Yenidən yaratmaq üçün əl ilə yol yoxdur.
- "Ödədi"ni geri alma (ADR-0135) yalnız həmin işarənin zəncirində olanları qaytarır. "Ödədi" sonuncu işarələnibsə,
  etibarnamə o zəncirdə yaranır və geri alma onu ləğv edir. "Portal" sonuncu işarələnibsə, etibarnamə Portal-ın
  zəncirində yaranır: "Ödədi"ni geri alanda o qala bilər, onda admin silir.

## Əlavə (2026-12-18): silinən etibarnamə dövrü bağlamır

Bir MAH 18.12-də "Tamamlandı" oldu, qayda işə düşdü, amma etibarnamə yaranmadı. Səbəb: bu dövr üçün etibarnaməni bir gün əvvəl
köhnə qayda ("Ödədi" ilə) verib, sonra o silinib. Qayda hər dövrə bir sənəd verir (`auto_key`), silinmiş
sənədin açarı isə qalırdı, ona görə dövr "artıq verilib" sayılırdı.

Qərar: sənəd silinəndə (ciddi layihədə "Silindi" və ya adi silmə) onun `auto_key`-i buraxılır, audit jurnalına
`document.auto_key_released` yazılır. Qayda növbəti dəfə işə düşəndə həmin dövrün sənədini yenidən verir. Əvvəllər
silinmiş sənədlərin açarı bir dəfəlik audit olunan store əməliyyatı (`ReleaseAutoKey`) ilə buraxılır.
