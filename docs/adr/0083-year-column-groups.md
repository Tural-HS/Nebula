# ADR-0083: Bir cədvəldə illərin sütun qrupları

- Status: Qəbul edilib
- Tarix: 2026-12-02
- Əsas: [ADR-0077](0077-year-overlay-on-the-row-table.md), [ADR-0080](0080-row-feeds-period-items.md)

## Kontekst

Sütun xəritəsi olan layihədə (FinTez REY) illər əvvəlcə ayrıca düymələrlə ("Əsas cədvəl / 1-ci il / 2-ci il"),
sonra cədvəlin üstündəki "İl" seçimi ilə açılırdı. Bir anda yalnız bir il görünürdü. İstək: 1-ci və 2-ci il
**eyni anda**, bir cədvəldə görünsün, hər il lazım olanda açılıb bağlansın.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Xəritəli sütunlar hər il üçün yan-yana təkrarlanır: 1-ci il sütunun özüdür, sonrakılar `y2:field.x` surətləri; başlıq "Ad · 2-ci il" | Bir cədvəl, eyni sıralama, eyni sətir; sütun seçimi və görünüş dəyişmir | İl seçimi: illəri müqayisə etmək olmur; ayrıca cədvəl: iki yerə baxmaq lazımdır |
| Ən azı 3 il göstərilir (boş illər "—"); son ilin zolağındakı "+ İl" bir il əlavə edir (ən çox 10, brauzerdə layihə üzrə yadda saxlanır) | İstifadəçi sütunların yerini əvvəlcədən görür, lazım olanda artırır | Yalnız mövcud illər: gələcək illər ilk yenilənməyə qədər görünmür; serverdə saxlamaq: hər kəs üçün eyni say, server dəyişikliyi |
| Başlıqların üstündə il zolağı ("▾ 1-ci il"): aç/bağla oradadır; bağlı il dar "▸ 2" zolağı kimi qalır (`?hideyears=1,2`, URL-də) | İl bir dəfə yazılır, sütun adları qısa qalır; bağlı il itmir | Cədvəlin üstündə ayrıca düymələr (v0.4.32): il ilə sütun arasında əlaqə görünmür, başlıqlar uzanır |
| Cüt illər açıq bənövşəyi fonla, hər ilin ilk sütunu sol xətt ilə ayrılır | İllər bir baxışda seçilir | Yalnız rəng: ilin adı görünmür |
| Sinxron sətirdə ən yeni il sətirin öz dəyəridir (sətirdə redaktə), köhnə illər sığorta tarixçəsindən | ADR-0080 ilə eyni mənbə qaydası | — |
| Surət sütunda filtr menyusu və cəm yoxdur | Filtr və cəm sətirin öz dəyəri üzrədir, ilin dəyəri üzrə deyil | — |

## Nəticələr

- `ItemTable`-ın `alias` parametri: surət sütun üçün əsas sütun (xana, redaktə, en), qısa başlıq, tam ad
  (ekran oxuyucu üçün "Ad · 2-ci il"), qrup (il zolağı, rəng) və aç/bağla.
- "İl" seçimi (v0.4.30–v0.4.31) və `?year=` xəritəli layihədə yoxdur; xəritəsiz layihələrdə il düymələri qalır.

## Əlavə (2026-12-28): filtr bütün illərə baxır

Xəritəli sütunda filtr indi sətri **istənilən ilinə** görə tapır: ya sətrin öz dəyəri, ya da həmin qrupun (KASKO,
İcbari) bağlı dövr qeydlərindən biri uyğun gəlməlidir. Əvvəl yalnız sətrin öz dəyərinə, yəni ən yeni ilə baxırdı və
1-ci il sütununda "PAŞA" görünən, 2-ci ili başqa şirkətdə olan müştəri "PAŞA" filtrində çıxmırdı.

- Eyni qrupun bir neçə filtri **eyni ildə** ödənməlidir (şirkət və bitmə tarixi).
- İki seçim sahəsinin seçimləri ada görə uyğunlaşdırılır (sinxronda olduğu kimi, ADR-0080).
- Dövrlərin layihəsini görməyən istifadəçi üçün filtr yalnız sətrin öz dəyərinə baxır.
- "Boşdur" da eyni qayda ilə işləyir: hər hansı ilin xanası boşdursa, sətir çıxır.
- Sıralama və cəm sətrin öz dəyəri üzrə qalır; menyu 1-ci il sütunundadır və bütün illərə aiddir.
