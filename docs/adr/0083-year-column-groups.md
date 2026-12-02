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
| Ən azı 2 il göstərilir; hələ yenilənməmiş sığortada 2-ci il boşdur ("—") | İstifadəçi sütunların yerini əvvəlcədən görür | Yalnız mövcud illər: 2-ci il ilk yenilənməyə qədər görünmür |
| Hər ilin qrupu düymə ilə açılıb bağlanır (`?hideyears=1,2`, URL-də) | Sadə, paylaşıla bilən, görünüş kimi saxlanmır | Görünüşdə saxlamaq: server dəyişikliyi lazımdır |
| Sinxron sətirdə ən yeni il sətirin öz dəyəridir (sətirdə redaktə), köhnə illər sığorta tarixçəsindən | ADR-0080 ilə eyni mənbə qaydası | — |
| Surət sütunda filtr menyusu və cəm yoxdur | Filtr və cəm sətirin öz dəyəri üzrədir, ilin dəyəri üzrə deyil | — |

## Nəticələr

- `ItemTable`-ın `alias` parametri: surət sütun üçün əsas sütun (xana, redaktə, en) və başlıq.
- "İl" seçimi (v0.4.30–v0.4.31) və `?year=` xəritəli layihədə yoxdur; xəritəsiz layihələrdə il düymələri qalır.
