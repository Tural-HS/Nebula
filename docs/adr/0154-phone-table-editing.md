# ADR-0154: Telefonda cədvəldə redaktə və toplu seçim

- Status: Təklif olunur
- Tarix: 2026-12-30
- Əvəz edir: [ADR-0019](0019-mobile-web-ui.md)-un "toxunma ekranında sətir bir toxunuş hədəfidir, seçim və xana redaktəsi
  yoxdur" qərarı, [ADR-0047](0047-ledger-records.md)-nin adın altındakı üçüncü sətri və
  [ADR-0123](0123-strict-bulk-delete.md)-ün "telefonda silmək olmur" nəticəsi. Masaüstü dəyişmir

## Kontekst

İşçi vebdə gördüyü hər işi telefonda da eyni rahatlıqla görməlidir. İndiyə qədər telefonda xananı dəyişmək üçün kartı açmaq
lazım idi, bir neçə qeydi birdən dəyişmək və ciddi layihədə (ADR-0110) silmək isə ümumiyyətlə mümkün deyildi. Cədvəldə
390 px-lik ekranda ad və bir sütun, beş sətir görünürdü.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Xanaya toxunanda redaktor aşağıdan açılan vərəqdə çıxır. Ada toxunmaq kartı açır | Ensiz sütundakı kiçik sahə barmaqla rahat deyil, klaviatura da onu örtür | Xananın öz içində redaktə (masaüstü kimi) |
| Seçim (status, icraçı, hə/yox) bir toxunuşla saxlanır. Yazılan dəyər "Yadda saxla" və ya "Saxla və növbəti" ilə | "Növbəti" eyni sütunda aşağı düşür: ayın qalıqlarını ard-arda yazmaq olur | Vərəq bağlananda saxlamaq: təsadüfi bağlama yazmış olar |
| "Ödədi" də vərəqdə Hə/Yox soruşur, sonra "Geri al" qalır (ADR-0135) | Sürüşdürəndə təsadüfi toxunuş etibarnamə verə bilər | Dərhal dəyişmək |
| Telefon, link və e-mail olan xana əvvəlki kimi zəng edir / açır. Dəyər kartda dəyişir | Bir toxunuşla zəng daha tez-tez lazımdır | Hər xanada vərəq |
| "Seç" düyməsi və ya basılı saxlamaq seçim rejimini açır, kartlarda da, cədvəldə də. Aşağıda Status, İcraçı, Son tarix, Sahə, Digər | Düymə görünür, basılı saxlamaq isə tezdir. Rejimdə toxunuşun bir mənası var | Hər sətirdə daimi qutu: yer tutur, səhv toxunuş olur |
| Toplu əməliyyatlar, hüquqlar, təsdiq sualları və "Geri qaytar" masaüstünün `BulkBar`-ıdır | Bir qayda, iki görünüş | Ayrıca mobil əməliyyatlar |
| Tətbiq olunan filtrlər axtarışın altında görünür, bir toxunuşla silinir | Yalnız say görünəndə siyahının niyə qısa olduğu bilinmirdi | — |
| Adın altındakı üçüncü sətir (telefon, məbləğlər) çıxarılır. Telefon sütunu addan dərhal sonra gəlir, "Tip" sona keçir | Yanındakı sütunları təkrarlayırdı, sətirlərin üçdə birini aparırdı. Zəng etmək yenə yana sürüşdürmədən mümkündür | Sütunları telefon üçün ayrıca seçmək: ikinci ayar |
| Aylıq hesabat paneli telefonda bir sətirlə başlayır, seçim telefonda ayrıca saxlanır | Açıq panel ekranın yarısını tuturdu | — |

## Nəticələr

- 390 × 844 px-də 5 əvəzinə 10 sətir, ad + 2 sütun görünür.
- Sətirdə əvvəllər istənilən yerə toxunmaq kartı açırdı. İndi kart ada və ya redaktə olunmayan xanaya toxunanda açılır.
- Klaviaturanın vərəqi örtməməsi iPhone-da əsl cihazda yoxlanmalıdır: testlər Chromium-da işləyir.
- İllik cədvəl (ADR-0083) və lövhə bu qərara daxil deyil.
