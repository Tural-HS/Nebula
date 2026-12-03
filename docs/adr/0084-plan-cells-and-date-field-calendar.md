# ADR-0084: Cədvəldə çoxlu seçim və uzun mətn xanaları; tarix sahəsinə görə təqvim

- Status: Qəbul edilib
- Tarix: 2026-12-03
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md)

## Kontekst

FinTez SMM layihəsi həftəlik brif və post planı üçündür. İki problem çıxdı:

1. "Mövzular", "Postların formatı" (çoxlu seçim) və "Əlavə qeyd" (uzun mətn) cədvəldə redaktə olunmurdu.
   Onları yalnız sətiri açıb doldurmaq olurdu, istifadəçi isə "heç nə yaza bilmirəm" dedi.
2. Təqvim tapşırıqları yalnız son tarixə görə göstərirdi. Postlara son tarix qoyulsa, onlar gündəlik
   "Son tarixlər" xülasəsinə (Mattermost və bildiriş maili) düşür. SMM üçün isə hələ heç bir bildiriş
   istənmir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Çoxlu seçim xanası kiçik dialoq açır: hər seçim bir checkbox, "Yadda saxla" / "Ləğv et" | Native `<dialog>` üst qatdadır, sətir onu kəsmir; checkbox klaviatura və ekran oxuyucu ilə işləyir; telefonda da rahatdır | Xananın altında açılan siyahı: virtual sətirlər onu kəsir; hər klikdə yadda saxlamaq: hər seçim ayrıca dəyişiklik və tarixçə qeydi olur |
| Uzun mətn xanası eyni dialoqda mətn sahəsi açır | Bir neçə sətirlik qeyd xananın enində yazılmır | Xanada adi input: sətir keçidi itir |
| Dialoq daxilindəki klik və Escape sətirə çatmır | Sətirin kliki tapşırığı açır; dialoq bağlananda tapşırıq açılmamalıdır | — |
| Saxlanmış təqvim görünüşündə `config.date_field`: tarix sahəsinin açarı (yalnız `calendar` üçün, sahə mövcud, arxivdə deyil və `date` tiplidir); URL-də `?date=` | Plan tarixi (məs. "Paylaşım tarixi") son tarix olmadan təqvimdə görünür, ona görə xülasəyə və gecikmə rənglərinə düşmür | Layihəni xülasədən çıxarmaq: təqvimdə yenə son tarix lazım olur, "son tarix" mənası pozulur; serverdə sahəyə görə tarix aralığı: indi lazım deyil (aşağıya baxın) |
| Sahəyə görə təqvim layihənin tapşırıqlarını səhifə-səhifə yükləyir (eyni 1000 limiti) və onları sahənin gününə qoyur; sürükləmək sahəni dəyişir; gecikmə zolaqları yoxdur | Server aralığı yalnız son tarix üçündür; plan layihələri kiçikdir | Server tərəfində `field.<k>` aralıq filtri: ayrıca API dəyişikliyi, böyük layihə olanda edilə bilər |

## Nəticələr

- `InlineKind`-ə `multi_select` və `long_text` əlavə olundu; `InlineCell`-də `CellDialog`, `MultiEditor`, `LongTextEditor`.
- `ui.tsx`-də ümumi `Textarea`.
- `ViewConfig.DateField` (`date_field`) serverdə yoxlanır; veb tərəfdə `PageState.date`, təqvimin alətlər
  panelində "Təqvim tarixi" seçimi (tarix sahəsi varsa görünür).
- 1000-dən çox tapşırığı olan layihədə sahəyə görə təqvim yalnız ilk 1000-i göstərir (xəbərdarlıq çıxır).
