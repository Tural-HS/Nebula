# ADR-0157: Yığılan borc və bağlanmış müqavilənin ödənişləri

- Status: qəbul edilib
- Tarix: 2026-12-31
- Miqrasiya: 00096
- Əsas: [ADR-0055](0055-cycle-due-dates.md) (ödəniş tarixləri), [ADR-0131](0131-active-passive-items.md) (passiv qeydlər),
  [ADR-0148](0148-next-payment-days-in-the-calendar.md) (təqvimdə növbəti ödəniş)

## Kontekst

1. Aylıq dövr ödənilməmiş kartı ilk ödənilməmiş ayında saxlayır, ona görə "Qalıq" yalnız həmin ayındır. İki ay gecikən müştərinin
   borcu bir aylıq görünürdü. İstifadəçi: "1 ay gecikməsi var 600, 2-ci ayda gecikməsi olsa 1200 olur", səbəbi də üstünə gələndə yazılsın.
2. Müqaviləsi bağlanmış müştərinin ödəniş kartı növbəti aylarda təqvimdə görünürdü və ay dəyişəndə yenidən açılacaqdı.
   İstifadəçi: "onlarla işimiz bitib, bağlandığı tarixdən sonra görünməməlidir".

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Borc = ilk ödənilməmiş ayın qalığı + ondan sonra keçmiş hər ödəniş günü üçün aylıq ödəniş (bu gün daxil) | Dövrün öz tarix qaydası ilə hesablanır, qismən ödəniş nəzərə alınır | "Qalıq" sahəsinə yazmaq: dəyər iki mənalı olar, geri alma və hesabatlar pozular |
| Yalnız göstərilir, saxlanmır; cəmlər və hesabat paneli əvvəlki kimi **bu ayın** pulunu sayır | Hesabat aylıqdır, köhnə borc planı şişirdərdi | — |
| Təqvimdə bütün gecikən kart və zolaqlarda eyni rəqəm: bugünkü borc, bir aydan çoxdursa "· 2 ay" | Bir müştərinin hər yerdə bir rəqəmi olsun | Hər gün üçün o günkü borc: eyni müştəridə fərqli rəqəmlər |
| Cədvəldə "Qalıq" xanası gecikən kartda borcu və ay sayını göstərir; redaktə yenə ilk ayın qalığını dəyişir | Sütun əlavə etmədən görünür | Ayrıca sütun: hər görünüşə əlavə olunmalı idi |
| Üstünə gələndə (və klaviatura fokusunda) ay-ay izah və cəm; telefonda ay sayı və cəm kartın özündə yazılır | Telefonda "üstünə gəlmək" yoxdur | Brauzerin `title`-ı: gec çıxır, sətirləri düzülmür |
| Dövrdə iki ayar: müqavilə layihəsi (`end_project_id`) və uyğunluq sahəsi (`end_match`). Kart və müqavilənin həm sahəsi, həm adı eyni olmalıdır; açıq müqavilə varsa, bitmiş sayılmır | Eyni avtomobil sonra başqa müştəriyə verilir: tək NV nömrəsi yeni müştərinin kartını da bağlayardı | Yalnız nömrə ilə |
| Bağlanma günü müqavilənin son status dəyişikliyidir (audit). Ondan sonrakı ödəniş günləri təqvimdə görünmür, borca düşmür | İstifadəçinin qaydası | — |
| Bitmiş müştərinin kartı yeni aya keçirilmir. Ödədiyi ay bağlanıb tarixçəyə yazılandan sonra gündəlik addım onu passiv edir. Günü bağlanmadan sonraya düşən ödənilməmiş kart dərhal passiv olur | Dərhal passiv etmək müştərinin bu ay ödədiyi məbləği ayın hesabatından və snapshot-dan çıxarardı | Silmək: tarixçə itər |
| Bağlanmadan **əvvəlki** ödənilməmiş ay qalır və görünür; ödəniləndə kart passiv olur | Borc səssizcə itməməlidir | — |

## Nəticələr

- Ayar seçilməyibsə, heç nə dəyişmir.
- Müqavilə yenidən açılsa, passiv kart özü qayıtmır: "Arxiv (passiv)" filtrində "Aktiv et" lazımdır.
- Müqavilənin və ödəniş kartının adı fərqli yazılıbsa, kart tapılmır və əvvəlki kimi qalır.
- Qonaqlar dövr ayarlarını oxuya bilmədiyi üçün yığılan borcu görmür.
