# ADR-0160: Başqa layihəni izləyən sahələr

- Status: qəbul edilib
- Tarix: 2027-01-01
- Miqrasiya: yoxdur
- Əsas: [ADR-0056](0056-copy-fields-action.md) (sahələrin köçürülməsi), [ADR-0051](0051-monthly-period-close.md) (ayın bağlanması)

## Kontekst

"WhatsApp göndərildi" sahəsi reyestrdən aylıq hesabata köçürülür, amma yalnız reyestr kartı dəyişəndə. Hesabatda sahə əl ilə də
dəyişdirilirdi, reyestrin ay başındakı təmizlənməsi isə köçürülmürdü. Nəticədə iki layihədə fərqli dəyər qalırdı.
İstifadəçinin qaydası: reyestrdə nədirsə, hesabatda da o olsun.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `copy_fields` addımına `follow` siyahısı əlavə olunur: köçürülən sahələrdən hansıları hədəfdə həmişə mənbəni izləyir | Mövcud qayda qalır, telefon və ödəniş üsulu kimi sahələr əvvəlki kimi işləyir | Bütün köçürülən sahələri bağlamaq: hesabatda düzəliş etmək mümkün olmazdı |
| İzləyən sahəni hədəfdə heç kim, admin də dəyişə bilmir (409 `field_follows_source`) | Tək mənbə olur | Dəyişikliyi sonradan geri qaytarmaq: istifadəçi işarənin niyə itdiyini anlamaz |
| Mənbədə açıq qeyd yoxdursa (reyestrdə olmayan və ya bağlanmış müştəri), sahə əl ilə dəyişdirilir | İzləyəcək dəyər yoxdur | — |
| Mənbənin ay bağlanışı izləyən sahələr üçün köçürülür, qalanları üçün yox | Ay başında hər iki tərəf birlikdə boşalır | — |
| İzləyən sahələr layihə qaydalarında `followed` kimi qaytarılır, ekranda yalnız oxunur və haradan gəldiyi yazılır | İstifadəçi harada dəyişəcəyini görür | — |

## Nəticələr

- Qayda mənbə layihəni `project eq` şərti ilə göstərməlidir.
- Dəyər fon işi ilə köçürülür: adətən bir neçə saniyə çəkir.
- Qaydanı yandırmaq köhnə fərqləri düzəltmir: mənbə qeydi bir dəfə dəyişməlidir və ya fərq ayrıca düzəldilir.
