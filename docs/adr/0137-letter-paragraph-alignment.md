# ADR-0137: Məktub mətnində abzasın düzlənməsi (sola, mərkəzə, sağa, hər iki tərəfə)

- Status: Qəbul edilib
- Tarix: 2026-12-16
- Əsas: [ADR-0111](0111-outgoing-letter-blank.md), [ADR-0115](0115-letter-on-the-sheet.md)

## Kontekst

1. Gedən məktubun mətni elementin `description`-ında kiçik Markdown alt çoxluğu kimi saxlanır (ADR-0111) və
   blankın üzərində redaktə olunur (ADR-0115). Hər abzas blankdakı `{{body}}` abzasının parametrlərini, o cümlədən
   düzlənməsini (adətən "hər iki tərəfə") götürür.
2. İstifadəçi tələbi: məktub yazılanda seçilmiş sözü, cümləni və ya bütün mətni mərkəzə, sola və ya sağa düzləmək
   (məs. "Hörmətli cənab" sağda, başlıq mərkəzdə).
3. Markdown-da düzlənmə yoxdur. Mətn həm redaktorda (TypeScript parser), həm DOCX/PDF-də (Go `ParseMarkdown`)
   eyni nəticəni verməlidir; artıq saxlanmış məktublar dəyişməməlidir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Düzlənmə **abzasın** xüsusiyyətidir (Word-dəki kimi): seçim bir sözü və ya cümləni əhatə etsə də, toxunduğu bütün abzaslar düzlənir | Word və LibreOffice-də `jc` abzasa aiddir; bir sətrin yarısını mərkəzə qoymaq mümkün deyil | Söz səviyyəsində düzlənmə: DOCX-də mənası yoxdur |
| Markdown-da blokun əvvəlində işarə: `{align=center} mətn`, siyahıda `- {align=right} bənd`, boş abzas `{align=right}\`. Dəyərlər `left`, `center`, `right`, `justify` | Mətn yenə `description`-da qalır, miqrasiya lazım deyil; işarə oxunaqlıdır; Pandoc/kramdown atribut sintaksisinə yaxındır | HTML (`<p align>`): redaktor HTML saxlamır/parse etmir (ADR-0115 təhlükəsizlik qaydası). Ayrıca JSON sahəsi: mətnlə sinxron saxlamaq çətin, iki mənbə olardı |
| İşarəsiz blok əvvəlki kimi blankın `{{body}}` abzasının düzlənməsini götürür (`Align = ""`) | Köhnə məktublar eyni çap olunur (geriyə uyğunluq) | Hər bloka məcburi dəyər yazmaq: köhnə məktublar dəyişərdi |
| İşarədən sonrakı mətn həmişə adi mətndir (siyahı və ya başlıq kimi oxunmur); işarə yeni abzas başladır | Sadə və hər iki parserdə eyni qayda | — |
| `{` qaçış simvolları sırasına əlavə olunur (`\{`); redaktor sətrin əvvəlindəki `{`-ı qaçırır | İstifadəçi sətrin əvvəlində hərfi `{align=…}` yazsa, düzlənməyə çevrilməsin | Qaçışsız: belə mətn itərdi. Köhnə mətndə `\{` yazılmış ola bilərdi (indi `{` göstərilir) — redaktor heç vaxt belə yazmayıb |
| DOCX: abzasın `w:pPr`-ındakı `w:jc` dəyişdirilir və ya sxem sırasına uyğun yerə (`ind`-dən sonra, `textDirection`/`rPr`/`sectPr`-dan əvvəl) əlavə olunur; `justify` → `both`, `left`/`right` (`start`/`end` yox — LibreOffice hər ikisini oxuyur). `pPrChange` içinə toxunulmur | PDF Gotenberg (LibreOffice) ilə DOCX-dən çıxır, ayrıca iş lazım deyil | — |
| Redaktor: alətlər panelində 4 düymə (sola, mərkəzə, sağa, hər iki tərəfə) `aria-pressed` ilə; aktiv vəziyyət seçimin başladığı abzasın düzlənməsidir, işarəsiz abzasda blankın düzlənməsi | Word-dəki kimi tanış davranış | — |
| Düzlənmə DOM-a `execCommand("justify…")` ilə yox, abzas elementinə CSSOM ilə (`el.style.textAlign`) yazılır; geri oxunanda CSS irsiliyi kimi ən yaxın düzlənmiş valideyn götürülür, `align` atributu da oxunur | CSP inline style atributuna icazə vermir; `execCommand` brauzerlər arasında fərqli işarələmə yaradır (div sarğısı, `align` atributu) | `execCommand`: Chrome/Firefox fərqli DOM, siyahı elementlərində proqnozlaşdırılmaz |
| Kök səviyyədə "boş" mətn (abzassız) düzlənəndə əvvəlcə `<p>`-yə bükülür, seçim bərpa olunur | Hər mətn parçasının düzlənməni daşıyan elementi olsun | — |

## Nəticələr

- Miqrasiya yoxdur; API dəyişmir (`description` yenə Markdown sətridir).
- Ortaq test halları (`web/src/lib/letter-markdown-cases.json`) Go və TS parserlərini eyni nəticəyə bağlayır, düzlənmə
  halları əlavə olundu.
- Düzlənmə düyməsi brauzerin "geri al" (Ctrl+Z) yığınına düşmür (DOM birbaşa dəyişir); yenidən başqa düymə basmaq
  kifayətdir.
- Mövcud Markdown-da hərfi `\{` yazılıbsa, indi `{` kimi göstərilir (praktikada yoxdur).
- `{align=…}` başqa yerdə adi Markdown kimi göstərilsə, hərfi mətn kimi görünər; məktublarda `description` sahəsi
  gizlidir (ADR-0115).
