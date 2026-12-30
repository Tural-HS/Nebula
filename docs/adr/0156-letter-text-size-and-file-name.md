# ADR-0156: Məktubda yazının ölçüsü, faylın adı və blankın sıxlığı

- Status: Təklif olunub
- Tarix: 2026-12-30
- Əsas: [ADR-0111](0111-outgoing-letter-blank.md), [ADR-0113](0113-signed-letters.md), [ADR-0115](0115-letter-on-the-sheet.md),
  [ADR-0137](0137-letter-paragraph-alignment.md)

## Kontekst

1. Uzun məktubda möhür ikinci səhifəyə düşürdü. Bir az qısa məktubda isə möhür yuxarı itələnib imzanın altına girirdi:
   blankda möhür son sətrə bağlanmışdı, amma onun üçün yer ayrılmamışdı.
2. İstifadəçi tələbi: məktubda yazını böyüdüb kiçiltmək; loqonu yuxarı qaldırıb boşluqları azaltmaq.
3. İstifadəçi tələbi: PDF və DOCX faylının adı müştərinin adı, soyadı, ata adı və məktubun nömrəsi olsun. Əvvəl ad
   "blankın adı + qeydin açarı" idi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Ölçü abzasındır və düzlənmə işarəsinə yazılır: `{size=14}`, `{align=center size=14}`; 8–36 pt, tam ədəd | Mətn `description`-da qalır, miqrasiya yoxdur; Go və TypeScript eyni nümunələrlə yoxlanılır | Sözün ölçüsü: Markdown-a yeni sətirdaxili sintaksis lazımdır, məktub üçün ehtiyac yoxdur |
| `A−` / `A+` mətn seçilibsə seçilmiş abzasları, seçilməyibsə bütün məktubu 1 pt dəyişir; fərqli ölçülər arasındakı fərq qalır | Əsas məqsəd məktubu səhifəyə sığdırmaqdır: bir düymə kifayətdir | Seçimsiz yalnız cari abzas: hər dəfə hamısını seçmək lazım olardı |
| Ölçü blankın ölçüsünə qayıdanda işarə silinir | Blank dəyişəndə məktub onun ölçüsünü götürür | Həmişə yazmaq: artıq işarə |
| Boş abzasın da ölçüsü var (abzas işarəsinin `rPr`-i) | Kiçildəndə boş sətirlər də yığılır | Yalnız mətn: boşluqlar böyük qalardı |
| Blankın `output_name`-i boşdursa məktubun adı `{{title}} № {{doc_number}}` olur | PDF və DOCX eyni addır, ayar tələb etmir; `output_name` yenə üstündür | Yalnız canlı ayarı dəyişmək: yeni blankda yenə köhnə ad çıxardı |
| Möhür blankda həll olunur: imza bloku `keepNext` ilə birlikdə qalır, möhürün sətri möhür hündürlüyündədir, şəkillər mətni itələmir | Səhifə blokdan əvvəl bölünür, blokun içində yox | Serverin blankı dəyişməsi: imzalı sənədin quruluşu blankın sahibinindir |

## Nəticələr

- Müsbət: məktub daha gec ikinci səhifəyə keçir; keçəndə imza və möhür birlikdə keçir.
- Mənfi: çox uzun məktubda imza bloku yenə ikinci səhifədə ola bilər; redaktor bunu göstərir və `A−` təklif edir.
- Mənfi: köhnə versiyaya qayıdanda `{size=…}` mətn kimi görünər.
- Əvvəl yüklənmiş faylların adı dəyişmir. Yeni blank ayrıca yüklənir (Ayarlar → Sənəd şablonları).
