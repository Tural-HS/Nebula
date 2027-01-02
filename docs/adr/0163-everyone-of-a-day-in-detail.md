# ADR-0163: Təqvimdə günün bütün müştəriləri detallı görünür

- Status: qəbul edilib
- Tarix: 2027-01-02
- Miqrasiya: yoxdur
- Əvəz edir: [ADR-0158](0158-calendar-month-fits-the-screen.md) (ay ekrana sığır)
- Əsas: [ADR-0161](0161-calendar-week.md) (detallı həftə), [ADR-0162](0162-closed-months-in-the-month-view.md) (bağlanmış aylar)

## Kontekst

Ay bir ekrana sığsın deyə hər müştəri bir sətir idi, yer çatmayanlar "+N daha" düyməsinin arxasında qalırdı. İstifadəçi: hamısının bir ekrana
sığması vacib deyil, əsas odur ki, detallı olsun və hamısı görünsün.

## Qərar

| Qərar | Səbəb |
|---|---|
| Həftə ən dolu günü qədər uzanır, ay aşağı sürüşür | Heç kim gizlənmir |
| "+N" düymələri və günün ayrıca pəncərəsi yoxdur | Göstəriləcək gizli heç nə qalmır |
| Kartda ad tam, ödəniş vəziyyəti, məbləğ, qalıq, borc və görünüşün sütunları yazılır | Kartı açmadan məlumat görünür |
| Ayda sütunların dəyərləri yan-yana, adsız yazılır (ad üstünə gələndə çıxır), gecikmə zolağı bir sətirdir | İstifadəçi: detallı olsun, amma çox uzun olmasın |
| Ayda tarix, formula və uzun mətn sütunları yazılmır, həftədə yazılır | Ay həddən artıq uzanmır |
| Ödəyən müştərinin kartı cari ayda da yaşıldır | Keçmiş ay və həftə ilə eyni rəng |
| Gələcək ödəniş kartında bəli/xeyr sütunları yoxdur | Onlar bu ayın işarəsidir |
| Həftə adları yuxarıda qalır, cari ay bu günün həftəsindən açılır | Uzun ayda yer itmir |
| Həftə görünüşündə də hamı tam açıqdır | Eyni qayda |
