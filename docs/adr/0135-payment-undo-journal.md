# ADR-0135: Səhvən işarələnmiş "Ödədi"nin geri alınması (ödəniş jurnalı)

- Status: Qəbul edilib
- Tarix: 2026-12-16
- Əsas: [ADR-0055](0055-cycle-due-dates.md), [ADR-0097](0097-auto-issue-documents.md), [ADR-0102](0102-cumulative-link-lateness.md), [ADR-0110](0110-strict-cancel.md), [ADR-0120](0120-late-grace-and-risk-project.md), [ADR-0121](0121-removed-archive-and-deleted-numbers.md), [ADR-0125](0125-paid-first-tick.md), [ADR-0132](0132-deleted-archive-everywhere.md)

## Kontekst

1. Aylıq ödənişlər layihəsində (MAH) "Ödədi" tiki bir neçə şeyi birdən edir: qaydalar statusu dəyişir, "Qalıq"ı
   silir, müştərini risk layihəsindən (RSK) silir (`delete_linked`), etibarnamə verir (`issue_document`, nömrə
   sayğacından nömrə götürür); trigger isə gecikmə dövrünü bağlayır (`item_late_periods`, ADR-0102/0125), açıq
   gecikmə işarəsini silir və ödəniş gününü yazır (`item_paid_marks`). Gecikmiş kart üçün ~30 saniyə sonra aylıq
   dövr kartı növbəti aya keçirir ("roll", ADR-0055).
2. Tiki götürmək bunların heç birini geri qaytarmır: yalnız "Qalıq bərpa" qaydası işləyir. 2026-12-16-da admin
   MAH-52-də "Ödədi"ni səhvən iki dəfə işarələdi: kart dekabra keçdi, iki saxta gecikmə qeydi yazıldı, müştəri
   RSK-dan silinib yenidən əlavə olundu, dörd etibarnamə verildi (sonra əl ilə silindi).
3. Mövcud "Geri qaytar" (ADR-0050) yalnız sahəni əvvəlki dəyərə yazırdı, yəni eyni problemi yaradırdı.
4. İstifadəçi qərarı: tikdən dərhal sonra "Geri al" düyməli bildiriş və kartda adminə "Son ödənişi geri al"
   (yalnız ödəniş günü, ADR-0110-dakı "yalnız yaradıldığı gün ləğv" qaydası kimi).

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihənin dövr "paid" sahəsinin (ADR-0055) "doğru deyil → doğru" dəyişməsi **ödənişdir**; `item_payments`-ə tikin `item.updated` hadisəsinin id-si ilə yazılır | Hər ödənişin dəqiq açarı olur; hər yol (kart, cədvəl, toplu dəyişiklik, idxal) eyni yerdən keçir (`updateItemTx`) | Ayrıca "ödəniş" endpoint-i: digər yollar jurnalsız qalardı |
| Tikdən əvvəlki gecikmə tarixçəsi (`late_before`: dövr qeydi, açıq gecikmə və gecikmə-xəbərdarlıq işarələri, ödəniş günü) eyni tranzaksiyada saxlanır | Trigger onları dəyişir; geri almada dəqiq köhnə vəziyyət lazımdır | Fərqdən (diff) təxmin etmək: tapşırıq bunu qadağan edir, səhv nəticə verər |
| Ödənişin törətdiyi hər şey `item_payment_effects`-ə **onu edən kod tərəfindən, eyni tranzaksiyada** yazılır: qaydaların və dövrün kart dəyişiklikləri (`item_update`, from/to ilə), `delete_linked`-in sildiyi qeydlər (`linked_deleted`, əlaqəsi ilə), `issue_document`-in verdiyi sənədlər (`document_issued`) | Sonrakı işlər ayrı job-larda gedir; hər biri öz yazdığını bilir | Hadisə jurnalından sonradan yığmaq: zəncir və səbəb itir |
| Ödəniş kontekstlə (`WithPayment`) və bu kontekstdə yazılan hər hadisənin payload-ında (`payment_event`) ötürülür; qaydalar həmin hadisədə işləyəndə yenə eyni ödəniş üçün işləyir (məs. etibarnamə təsdiqi → MAH-da `poa`) | Zəncir nə qədər uzun olsa da hamısı bir ödənişə bağlı qalır | Yalnız birbaşa qaydaları izləmək: zəncirin ortası jurnaldan kənarda qalardı |
| Aylıq dövrün ödənilmiş kartı sıfırlaması (roll və ya bağlanış) həmin kartın cari son tarixli, geri alınmamış son ödənişinə aid edilir | 30 saniyəlik roll ödənişin nəticəsidir | Roll-u ayrıca saymaq: geri almada kart dekabrda qalardı |
| **Geri alma** bir tranzaksiyadır: sənədlər ləğv olunur (ciddi layihədə "ləğv" statusu, digərində silinmə — hər ikisi nömrəni buraxır, ADR-0110/0121) və `auto_key` boşaldılır; silinmiş risk qeydi arxivdən bərpa olunur (ADR-0132) və əlaqəsi qaytarılır; gecikmə tarixçəsi `late_before`-dan qaytarılır, roll-un gətirdiyi tarixin işarələri silinir; sonra hər kartın toxunulmuş açarları ödənişdən **əvvəlki** dəyərə qaytarılır; formula yenidən hesablanır; `item.payment_reverted` yazılır | "Bir audit olunmuş əməliyyat" tələbi; ya hamısı, ya heç nə | Addım-addım geri alma: yarımçıq qalmış vəziyyət MAH-52-dəki kimi qarışıqlıq yaradır |
| Kartın açarları ödənişin **ilk** dəyişikliyindən əvvəlki dəyərə qayıdır; ödənişdən sonra həmin açarı əl ilə dəyişən olubsa, o dəyişiklik də geri gedir | Geri alma "ödənişdən əvvəlki vəziyyət" deməkdir; eyni gün, qısa müddətdə olur | Sonrakı əl dəyişikliyini saxlamaq: hansı dəyərin "doğru" olduğunu təxmin etmək lazım gələrdi |
| Risk qeydi bərpa olunmur, əgər kartda həmin layihədən artıq **başqa canlı** qeyd varsa (`replaced`); əl ilə bərpa edilmiş / ləğv edilmiş / silinmiş sənəd keçilir və cavabda səbəbi ilə göstərilir | Dublikat yaranmasın; adminin əl ilə etdiyi pozulmasın | Hər halda bərpa: eyni müştəri RSK-da iki dəfə |
| Sənəd təsdiq gözləyirsə (və ya başqa konflikt) həmin sənəd keçilir (`approval_pending` və s.), qalan geri alma davam edir | Bir sənəd bütün geri almanı bloklamasın | Hamısını dayandırmaq: admin heç nə edə bilməzdi |
| Geri almanın yazdığı hadisələr `payment_revert` ilə işarələnir və **heç bir qayda işləmir** ("Qalıq bərpa" daxil); webhook və bildirişlər adi dəyişiklik kimi gedir | Geri alma qaydaların etdiyini özü qaytarır; qayda ikinci dəfə dəyişsə, dəyər səhv olar (məs. Qalıq = aylıq məbləğ, köhnə qalıq yox) | Qaydaları işə salmaq: geri alma ilə qaydalar bir-birini pozardı |
| Yarış: geri alma ödəniş sətrini `FOR UPDATE`, effekt yazan hər tranzaksiya `FOR SHARE` kilidləyir; geri alınmış ödəniş üçün gec gələn job heç nə etmir (`ErrPaymentReverted`, job-un əvvəlində də yoxlanır). Kilid sırası: kart → ödəniş → digər qeydlər | Toast 1 saniyədə basılsa da, qaydalar sonra işləsə də nəticə düzgündür | Kilidsiz: qayda geri almadan sonra RSK-nı yenə silərdi |
| Kim, nə vaxt: tiki edən şəxs öz ödənişini **1 dəqiqə** ərzində ("Geri al" bildirişi 60 saniyə görünür; serverdə son saniyədə göndərilən klik üçün +10 saniyə ehtiyat). Dövrün keçidi tikdən ~30 saniyə sonra baş verir, yəni bu dəqiqənin içindədir və geri alma onu da qaytarır; **admin** kartın son (geri alınmamış) ödənişini **ödəniş günü** (iş sahəsinin saat qurşağı) geri ala bilər; köhnə ödəniş yalnız ondan sonrakılar geri alınandan sonra (`payment_not_last`) | ADR-0110 ilə uyğun; adi istifadəçi başqasının ödənişini geri ala bilməz | Vaxt limitsiz: köhnə ödənişlər qeyri-müəyyən şəkildə dəyişərdi |
| Təkrar geri alma 200 qaytarır (`already_reverted: true`), ikinci hadisə yazılmır; "geri almanın geri alınması" yoxdur | İdempotentlik; tələbdə lazım deyil | — |
| API: `POST …/items/{n}/payments/{event}/undo` (üzv: öz ödənişi; admin: gün ərzində), `GET …/items/{n}/payments/last` və `POST …/items/{n}/payments/last/revert` (admin). `PATCH` cavabında `payment.event_id` | Bildiriş dəqiq həmin ödənişi geri alır; kart "son ödənişi" | — |
| Jurnaldan əvvəlki (köhnə) səhv ödənişlər üçün dar `CorrectLateHistory` funksiyası: siyahı ilə verilmiş dövr qeydlərini, ödəniş/gecikmə/gecikmə-xəbərdarlıq işarələrini silir, açıq gecikmə işarəsini qaytarır, istənərsə ləğv/silinmiş avtomatik sənədlərin `auto_key`-ini boşaldır (canlı sənəd varsa hamısını rədd edir), `item.late_history_corrected` yazır, formulanı yenidən hesablatdırır. Yalnız operator alətindən | MAH-52 jurnal yaranmamışdan əvvəl baş verib; SQL ilə yazmaq qadağandır | Jurnalı hadisələrdən geriyə yığmaq: "diff-dən təxmin" olardı |

## Nəticələr

- Miqrasiya `00091_item_payments`: iki yeni cədvəl, mövcud cədvəllərə toxunmur.
- Gecikmiş kartın ödənişindən sonra planlayıcı yeni dövr üçün RSK qeydi yaradıbsa (roll-dan sonra kart yenə gecikir),
  geri alma köhnə qeydi bərpa etmir (`replaced`), yeni qeyd qalır — müştəri RSK-da bir dəfə olur.
- Qaydanın göndərdiyi e-poçt geri çağırıla bilməz; geri alma bunu etmir.
- Hər tik indi bir əlavə sorğu (`period_cycles.paid_field`) edir, yalnız sahə dəyişəndə; ödəniş jurnalı yalnız
  "paid" sahəsi olan layihələrdə yazılır.
- Cədvəldəki bəli/xeyr düyməsi "Ödədi" tikindən sonra köhnə "Geri qaytar"ın yerinə "Ödəniş qeydə alındı — Geri al"
  göstərir; kartda admin menyusunda "Son ödənişi geri al" (telefonda da).
