# ADR-0155: Telefonda qeydin kartı

- Status: Təklif olunur
- Tarix: 2026-12-30
- Əvəz edir: kartın yalnız **telefon** görünüşünə aid hissələri — [ADR-0035](0035-design-and-theme.md),
  [ADR-0047](0047-ledger-records.md) və [ADR-0050](0050-quick-actions-and-confirmations.md). Planşet və masaüstü dəyişmir

## Kontekst

Kart telefonda masaüstünün bir uzun sütunu idi. Müştəriyə zəng etmək, ödənişi işarələmək və sənədə baxmaq üçün hər dəfə
sürüşdürmək lazım gəlirdi, ayın qalığı isə sahələrin arasında itirdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Aşağıda yapışqan zolaq: "Zəng et", "Sənəd", "Ödədi". Mümkün olmayan əməliyyat görünmür | Gündəlik işlər baş barmağın altındadır | Yuxarıda düymələr: bir əllə çatmır |
| "Ödədi" siyahı kartının (ADR-0153) şərtləri ilə çıxır, soruşur, sonra "Geri al" qalır | Bir qayda, iki yer | — |
| Zəngdən qayıdanda "Zəng necə oldu?" soruşulur, cavab şərhə yazılır (ADR-0050). "Sonra yazaram" bağlayır | Nəticə yadda ikən yazılır | Ayrıca bölməni axtarmaq |
| Hesabat paneli olan layihədə adın altında ayın qalığı, ödənilən hissə və faiz | Kartı açanın ilk sualı budur | Yalnız sahələrin içində |
| Bölmələr: Məlumat, Sənədlər, Şərhlər, Tarixçə. Hamısı səhifədə qalır, yalnız gizlənir | Yarımçıq şərh başqa bölməyə baxanda itmir | Bölməni hər dəfə yenidən qurmaq |
| Məktub və verilmiş sənəd "Sənədlər" bölməsində açılır | Orada iş sənədin özüdür | — |
| Sahələr "ad solda, dəyər sağda" sətirləridir və yerindəcə dəyişir. İş axını addımları və qısa məlumat zolağı telefonda yoxdur | Status yuxarıda seçilir, dəyərlər bir dəfə yazılır | — |
| İzləmək, passiv etmək, bərpa, sübut, geri almaq və silmək "Digər əməliyyatlar" menyusundadır | Başlıq bir sətir qalır | — |

## Nəticələr

- 375 px-də ad, gecikmə, status, qalıq və əməliyyatlar sürüşdürmədən görünür.
- Şərh və tarixçə bir toxunuş uzaqdadır, əvvəllər kartın sonunda idi.
- Testlər Chromium-da işləyir. Əsl iPhone-da klaviatura və alt kənar boşluğu ayrıca yoxlanmalıdır.
