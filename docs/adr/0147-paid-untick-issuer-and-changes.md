# ADR-0147: "Ödədi" götürüləndə status geri qayıdır, etibarnaməni kimin verdiyi görünür, adminə "Dəyişikliklər"

- Status: Qəbul edilib
- Tarix: 2026-12-20
- Miqrasiya: 00092 (`document_issues.issued_rule`)
- Əsas: [ADR-0135](0135-payment-undo-journal.md), [ADR-0142](0142-poa-payment-day.md)
- Dəyişdirir: ADR-0142 (ödəniş günü əl ilə vermə qadağası götürülür)

## Kontekst

2026-12-19-da üç aylıq ödəniş kartında "Ödədi" işarələndi, qayda statusu "Tamamlandı" etdi, sonra işarə adi qutudan
götürüldü. Status "Tamamlandı" qaldı, ödəniş isə yox idi. Qayda yalnız bir istiqamətdə işləyirdi. İstifadəçi qərarları:

1. "Ödədi" və ya "Portal" götürüləndə status "Tamamlandı"dan çıxsın: son tarix keçibsə "Gecikir", keçməyibsə
   "Görüləcək". Verilmiş etibarnamə silinmir.
2. Ödəniş günü də etibarnaməni əl ilə vermək olsun; avtomatik vermə qalır. Əl ilə verilibsə, sistem ikinci etibarnamə
   yaratmasın.
3. Kartda etibarnamənin avtomatik, yoxsa əl ilə, kim tərəfindən verildiyi mütləq görünsün.
4. Bütün layihələrdə kimin nə vaxt nəyi dəyişdiyi bir yerdə, adminin panelində, filtrlərlə görünsün. Yalnız admin.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Qayda şərtlərinə `past_due` (son tarix bu gündən əvvəldir, statusdan asılı olmayaraq) əlavə olunur; geri qayıtma layihənin qaydaları ilə qurulur (`changed` + `fields.paid ≠ bəli` + `status_category = done` + `past_due`) | Hər layihə öz statuslarını seçir, qayda adminə görünür və dəyişdirilə bilir | Kodda sabit "complete_fields geri" məntiqi: hansı statusa qayıtmaq layihədən asılıdır |
| Qayda redaktorunda bəli/xeyr dəyərləri boolean kimi saxlanır | Əvvəl redaktordan saxlanan `"true"` sətri bəli/xeyr sahəsi ilə heç vaxt üst-üstə düşmürdü | — |
| Ödəniş günü əl ilə vermə qadağası (`document_payment_day`) götürülür; qayda eyni gün həmin şəxsə əl ilə verilmiş canlı etibarnamə varsa yenisini vermir | Dublikat olmasın | Yoxlamasız: eyni gün iki etibarnamə |
| Avtomatik verilmiş sənəddə qaydanın adı `document_issues.issued_rule`-da saxlanır (mətn; qayda silinsə də qalır). "Kim verdi" yaranma hadisəsindən (şəxs və ya sistem) və ödəniş hadisəsindən (kimin dəyişikliyi qaydanı işə saldı) oxunur | Sənəd hadisələri qaydanın kontekstində yazılmır (sənəd özü yeni qaydaların mənbəyidir), ona görə qayda id-si hadisədə yoxdur | Hadisəni qayda ilə işarələmək: sənədə bağlı qaydalar işləməzdi |
| Admin panelində "Dəyişikliklər" (`GET …/changes`, admin): bütün layihələrin qeyd hadisələri — vaxt, kim (və ya Sistem + qayda), qeyd, sahə: köhnə → yeni. Filtrlər: layihə, kim (Sistem daxil), tarix aralığı, qeyd (açar və ya ad), sahə. Filtrlər ünvana yazılır | Bir yer, hamısı; link göndərmək olur | Hər layihədə ayrıca səhifə: istifadəçi bir yer seçdi |

## Nəticələr

- Bu ADR-dən əvvəl avtomatik verilmiş etibarnamələrdə qaydanın adı yoxdur: kartda "Avtomatik" və (varsa) ödənişi
  edən şəxs görünür.
- Mövcud "Audit jurnalı" (texniki, bütün hadisələr) qalır.

## Əlavə (2026-12-20): ekran qaydanın nəticəsini özü görür

Qaydalar dəyişiklikdən bir-iki saniyə sonra serverdə işləyir. Cədvəl, təqvim və kart isə yalnız dəyişiklikdən dərhal
sonra yenilənirdi: "Ödədi" götürüləndə təqvimdə kartın üstündəki xətt qalırdı, status isə artıq dəyişmişdi. İndi hər
dəyişiklikdən (kart, cədvəl xanası, toplu dəyişiklik) 1,5, 4 və 10 saniyə sonra siyahılar və kart yenidən oxunur.

## Əlavə (2026-12-21): ana səhifədə "Son dəyişikliklər"

Admin və sahib ana səhifədə ("Mənim işlərim") sağ sütunda öz workspace-inin son 5 dəyişikliyini görür: kart, sahə
("Ödədi: Bəli → Xeyr"), kim və nə vaxt. "Hamısına bax" linki filtrli "Dəyişikliklər" səhifəsini açır. Üzvlər bu paneli
görmür və sorğu da göndərilmir (`GET /changes` yalnız admin üçündür).

Eyni sütunda "Tələb göstəriciləri · bu ay" paneli də var (ADR-0127 məlumatı): cəmi (gələn, həll, açıq, gecikən) və 5 əməkdaş.
Əvvəlcə gecikəni olanlar, sonra balı ən aşağı olanlar göstərilir. "Ətraflı" linki tam paneli açır. Bu panel də yalnız admin
üçündür.

## Əlavə (2026-12-23): panellər ən çox 3 workspace üçün

Hər panel ayrıca sorğudur. Onlarla workspace-in admini ana səhifəni açanda sorğu limitini (429) doldururdu və digər bölmələr
("Qeydlərim") də açılmırdı. İndi hər iki panel yalnız ilk 3 workspace üçün göstərilir, qalanlarına workspace kartından keçilir.
