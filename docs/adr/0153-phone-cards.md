# ADR-0153: Telefonda siyahı kartlarla göstərilir

- Status: Qəbul edilib
- Tarix: 2026-12-29
- Əvəz edir: [ADR-0019](0019-mobile-web-ui.md)-un "Kart siyahısına keçmək: fərdi sahə sütunları və cəm itir" rəddi. Cədvəl
  telefonda qalır, sadəcə ilk görünüş deyil. Masaüstü dəyişmir

## Kontekst

Telefonda cədvəl yana sürüşür: 375 px-də ad və bir-iki sütun görünür. Ödəniş yığan işçiyə isə bir baxışda üç şey lazımdır:
kim gecikir, nə qədər ödəyib, nə qədər qalıb. Sonra ya zəng edir, ya da "Ödədi" işarələyir. İstifadəçi nümunələrdən kiçik
kart, təciliyyətə görə qruplar və "Gecə göyü" rəngini seçdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Hesabat paneli olan layihədə (ADR-0066) kartlar qruplaşır: Gecikənlər, Bu həftə, Sonra, Ödəyənlər, Bağlanmış. Hər qrupda say və qalıq | Kimdən başlamaq lazım olduğu sıralamadan görünür. Layihə adı kodda yoxdur | Status üzrə qrup: "Görüləcək" bu günü də, gələn ayı da eyni göstərir |
| Faiz = (aylıq ödəniş − Qalıq) / aylıq ödəniş. "Ödədi" işarəlidirsə 100 | "Qalıq" bu ayın ödənilməmiş hissəsidir, müqavilənin borcu deyil | Müqavilənin ümumi faizi: ümumi məbləğ sahəsi yoxdur |
| Borc qalırsa faiz ən çox 99 göstərilir | 100% yalnız tam ödənilmiş deməkdir | Adi yuvarlaqlaşdırma |
| "Ödədi" işarələnməyib, amma Qalıq boşdursa, bütün məbləğ qalıq sayılır | Ayı hələ açılmamış müştəridir | Ödənilmiş saymaq: borc gizlənər |
| Kart bütövlüklə gecikmə rəngini alır (ADR-0057 zolaqları) | Təqvimlə eyni dil | Yalnız kənar xətt |
| Kart sola sürüşəndə "Zəng et" və "Ödədi" açılır. Brauzerin öz scroll-u (`scroll-snap`) ilə | Yuxarı-aşağı sürüşmə pozulmur, klaviatura və ekran oxuyucusu düymələrə çatır, yeni asılılıq yoxdur | JS jest kitabxanası |
| "Ödədi" əvvəlcə soruşur, sonra 1 dəqiqə "Geri al" qalır (ADR-0135) | Səhv toxunuş etibarnamə verə bilər | Dərhal yazmaq |
| İlk dəfə bir sətirlik izah çıxır. Hər iki əməliyyat kartın özündə də var | Sürüşdürmə görünməyən əməliyyatdır | — |
| Qalan layihələrdə qruplaşmayan kart: ad, status və ən çox 4 sahə. Sahələri admin layihənin qaydalarında seçir (`card_fields`), seçim yoxdursa görünüşün ilk dolu sütunları çıxır | Hər layihənin vacib sahəsi fərqlidir, mənasız boş sətir olmur | Kodda layihəyə görə siyahı |
| "Kartlar / Cədvəl" seçimi brauzerdə saxlanır | Ekrana və adama bağlıdır, görünüşə yox (ADR-0048 sıxlıq kimi) | Paylaşılan görünüşdə saxlamaq: birinin seçimi hamıya keçər |
| Telefonda heç nə seçilməyibsə rəng "Gecə göyü"dir (`midnight`), vurğu rəngi mavi. "Sistem" də artıq yazılır | İstifadəçinin seçdiyi görünüş. Öz seçimi olan heç kimdə dəyişmir | Yalnız siyahını tündləşdirmək: iki rəng bir ekranda |

## Nəticələr

- Qrupların sayı və cəmi düz olsun deyə ödəniş siyahısı 500 qeydə qədər sona kimi oxunur, ondan sonra səhifə-səhifə.
- Əvvəl "Sistem" seçmiş adamda yaddaşda heç nə yoxdur, ona görə telefonda "Gecə göyü" görəcək. Bir dəfə yenidən seçməsi
  kifayətdir.
- Ödəniş kartlarında yuxarıdakı sayğac zolağı göstərilmir: qrupların öz sayı var, eyni filtrlər "Filtrlər"dədir. Yer kartlara qalır.
- Telefonda aylıq hesabatın proqnozu və bölgüsü yalnız "Cədvəl" görünüşündədir.
- Yarımçıq ödənişin faizi "Qalıq"ın yenilənməsindən asılıdır.
