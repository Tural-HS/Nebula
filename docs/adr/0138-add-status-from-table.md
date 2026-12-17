# ADR-0138: Admin cədvəldən yeni status əlavə edir

- Status: Qəbul edilib
- Tarix: 2026-12-17
- Miqrasiya: yoxdur
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md) (cədvəldə redaktə), [ADR-0090](0090-member-added-choices.md) (cədvəldən
  yeni seçim)

## Kontekst

İstifadəçi istəyi (2026-12-17): SMM-də statusları özümüz, cədvəlin içindən əlavə edə bilməliyik. İndiyə qədər status
yalnız Ayarlar → İş axınları-nda əlavə olunurdu. SMM-in iş axını ("SMM post") keçidləri məhdudlaşdırır (məs. Plan →
Tamamlandı birbaşa olmur), ona görə orada əlavə olunan yeni status keçid əlavə edilmədən heç bir tapşırığa verilə
bilmirdi.

İstifadəçi qərarları: əlavəni **yalnız admin** edir; qrup (Görüləcək / İcrada / Hazır / Ləğv edilib) seçilir,
default "İcrada"; yeni statusa keçid **sərbəstdir**.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Cədvəlin status xanasında admin üçün "+ Yeni status": ad və qrup soruşulur, status əlavə olunur və həmin tapşırıqda dərhal seçilir | Ayarlara getmədən, işin içində | Üzvlərə də icazə: istifadəçi yalnız admini seçdi |
| Mövcud endpoint `POST /workflows/{id}/statuses` (admin) yeni `open: true` bayrağı alır | Yeni icazə və yeni yol lazım deyil; audit (`status.created`, `transition.created`) eynidir | Ayrı endpoint: eyni məntiq iki yerdə |
| `open` ilə: iş axını keçidləri məhdudlaşdırırsa, "istənilən statusdan → yeni" və "yeni → hər digər status" keçidləri yaranır, adı hədəf statusun adıdır. Məhdudlaşdırmırsa, keçid yaranmır | Yeni status dərhal işləyir, köhnə statuslar arasındakı qaydalar dəyişmir | Keçidsiz əlavə: status seçilə bilməzdi |
| `open` ilə "Görüləcək"/"İcrada" qrupundakı status ilk bağlı statusdan ("Hazır"/"Ləğv edilib") əvvələ qoyulur | Cədvəldə və lövhədə bağlı statuslar sonda qalır | Həmişə sona: "Ləğv edildi"-dən sonra görünərdi |
| Statusun adını dəyişmək, silmək, sırasını və keçidlərini dəyişmək Ayarlarda qalır | Cədvəldən yalnız əlavə | — |

## Nəticələr

- İş axını bütün layihələrin eyni tipli tapşırıqlarında ortaqdır: yeni status həmin iş axınından istifadə edən hər
  layihədə görünür ("SMM post" yalnız SMM-dədir; "Əsas" iş axını bir çox layihədədir).
- Bayraqsız əlavə (Ayarlar səhifəsi) əvvəlki kimidir: sona əlavə olunur, keçid yaratmır.
