# ADR-0099: Sürücü əlavə olunanda etibarnamə

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Miqrasiya: yoxdur
- Əsas: [ADR-0097](0097-auto-issue-documents.md) (avtomatik sənəd), [ADR-0098](0098-document-output-name-issued.md)
  (ödəniş günündən başlama)

## Kontekst

İstifadəçinin qərarları (2026-12-09):

- Əlavə sürücülər REY-də idarə olunsun. Avtomobilin kartında **"+ Sürücü əlavə et"** düyməsi olsun, sürücünün
  məlumatları bir dəfə formada doldurulsun.
- Sürücü əlavə olunan kimi etibarnamə yalnız **o sürücü üçün** buraxılsın və avtomatik təsdiqlənsin. Növbəti
  ödənişi gözləmək lazım olmasın.
- Sürücünün etibarnaməsi **müştərininki ilə eyni tarixdə** bitsin.
- Hər ay "Ödədi" → Tamamlandı olanda müştəri və bütün aktiv sürücülər üçün yenilənsin. Bu, artıq var:
  `holders: "all"`.
- Silinmiş və ya deaktiv edilmiş sürücü yenilənməsin.

## Qərar

1. **`issue_document` əməliyyatında `holders: "trigger"`.** Tetikləyici qeyd şablonun şəxs tipində
   (`holder_type_key`, məs. "Sürücü") olan alt qeyddir. Sənəd yalnız onun üçün buraxılır, mənbə qeyd isə onun
   valididir (REY qeydi).
   - Valid şablonun mənbə layihəsində olmalı və üst səviyyəli qeyd olmalıdır.
   - Sürücü ləğv statusunda olmamalıdır.
   - Şərtlər ödənmirsə, heç nə buraxılmır.
   - `match` boş qalmalıdır: mənbə valid qeyddən götürülür.
   - Təsdiq, `approved_by` və təkrarı önləmə (dedupe) `all`-da olduğu kimi işləyir.
2. **Müştəri ilə eyni müddət.** Yeni sürücünün sənədinin başlanğıcı müştərinin hazırkı (bu gün qüvvədə olan)
   sənədinin başlanğıcı olur, ona görə hər iki sənəd eyni gündə bitir. Müştərinin qüvvədə olan sənədi yoxdursa,
   sənəd bu gündən başlayır (+ `valid_months`). `start_on` verilibsə, ondan istifadə olunur.
3. **Ləğv edilmiş sürücü yenilənmir.** `holders: "all"` ləğv kateqoriyalı statusda olan şəxsləri buraxır.
   Silinmiş şəxslər onsuz da buraxılırdı.
4. **"+ Sürücü əlavə et".** Mənbə qeydin "Sənədlər" panelində artıq yalnız ad yazılan sahə yoxdur. Onun yerinə
   düymə alt qeyd formasını açır: tip əvvəlcədən seçilib və tipin **bütün** sahələri bir dəfədə doldurulur. Belə
   olanda `item.created` hadisəsi tam məlumatla gəlir və sənəd boş sahələrlə buraxılmır.

## Nəticələr

- Prod-da yeni qayda lazımdır: "REY: Sürücü əlavə olunanda etibarnamə". O, `item.created` hadisəsində işləyir;
  şərtlər: layihə = REY, tip = Sürücü; əməliyyat: `holders: "trigger"`. Təsdiq Elmarın adına yazılsın deyə qaydanı
  Elmar saxlamalıdır.
- Sürücünün məlumatları sonradan dəyişsə, etibarnamə özü dəyişmir. Etibarnamə yaranan anda sürücünün məlumatları
  ona köçürülür. Yeni məlumatlar növbəti aylıq yeniləmədə gələcək.
