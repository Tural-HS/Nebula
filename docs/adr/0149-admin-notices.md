# ADR-0149: Vacib dəyişikliklər adminlərin zəngində

- Status: qəbul edilib
- Tarix: 2026-12-24

## Kontekst

Zəngdəki bildirişlər (ADR-0017, ADR-0028) yalnız status, icraçı, son tarix və əlaqə dəyişikliklərini, onları da yalnız izləyicilərə
deyir. Əməkdaş sığorta tarixini və ya "Ödədi" işarəsini dəyişəndə admin bunu ancaq "Dəyişikliklər" səhifəsinə (ADR-0147) baxsa
görür. Hər dəyişikliyi bildirmək isə həftədə yüzlərlə bildiriş deməkdir: vacib olan itər.

## Qərar

| Qərar | Səbəb |
|---|---|
| Sahənin ayarında "Dəyişəndə adminlərə bildir" (`options.notify_admins`), düsturdan başqa hər növ üçün | Nəyin vacib olduğunu admin seçir, kodda sahə adı yoxdur |
| Silinmə həmişə bildirilir: `item.deleted`, ciddi layihədə (ADR-0110) isə ləğv statusuna keçid | Ciddi layihədə "Sil" elə statusdur |
| Alıcılar workspace-in admin və sahibləridir; dəyişikliyi edən özü almır | Bildiriş nəzarət üçündür |
| Yalnız insanın birbaşa etdiyi dəyişiklik; qayda və sistem dəyişiklikləri yox | Bir işarədən sonra bir neçə qayda işləyir, eyni iş dəfələrlə bildirilərdi |
| Toplu redaktə də bildirilir (ADR-0028-dən fərqli) | Ciddi layihədə silmək toplu əməliyyatdır; səssiz qalsa, məqsəd itər |
| Mətn nəyin nədən nəyə dəyişdiyini deyir; hadisə jurnalından oxunur, kopyası saxlanmır | Kartı açmadan qərar vermək olur |
| Silinmə bildirişi "Dəyişikliklər" səhifəsində həmin qeydin tarixçəsini açır | Kartın özü artıq yoxdur |
| Adminlikdən çıxan şəxs bu bildirişləri görmür | Giriş oxuyanda yoxlanılır (ADR-0017) |

## Nəticələr

- Bir hadisədən bir nəfərə bir bildiriş qalır: admin həm də izləyicidirsə, "nə dəyişdi" mətnini alır.
- Sahədən işarə götürüləndə köhnə bildirişlər qalır, amma "vacib sahəni dəyişdi" kimi görünür.
- Mail göndərilmir.
- Miqrasiya 00093: iki yeni bildiriş növü.
