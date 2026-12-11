# ADR-0105: Təqvim kartında "bəli/xeyr" sahəsi yaşıl nişan kimi və işarələnmə tarixi

- Status: Qəbul edilib
- Tarix: 2026-12-11
- Miqrasiya: yoxdur
- Əsas: [ADR-0087](0087-calendar-card-chips-and-default-type.md) (təqvim kartında etiketlər), [ADR-0014](0014-saved-views-and-table-totals.md) (görünüşlər),
  [ADR-0098](0098-document-output-name-issued.md) və [ADR-0104](0104-manual-issue-payment-day.md) (sahənin işarələndiyi gün audit hadisələrindən)

## Kontekst

Aylıq ödənişlər layihəsində (MAH) bəzi müştərilər son tarixdən **əvvəl** ödəyir. Qeydin statusu yalnız iki sahə
işarələnəndə "Tamamlandı" olur, ona görə ödəniş edilmiş qeyd təqvimdə boz qalır və ödənilməmiş kimi görünür.
Kartda ödənişin edildiyini və nə vaxt edildiyini görmək üçün qeydi açmaq lazım idi.

İstifadəçi istəyi: "Ödədi" (`paid`) işarələnəndə kartda yaşıl "Ödədi" nişanı, üzərinə gələndə isə ödəniş tarixi
və son tarixə nisbətən neçə gün tez/gec olduğu (məs. "Ödədi: 7 dek 2026 · 7 gün tez").

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Sahə ayarı `options.card_badge` (yalnız "bəli/xeyr" sahələri; başqa növdə 422). Admin sahə ayarlarında "Kartda yaşıl nişan kimi göstər" | Hər "bəli/xeyr" sahəsi nişan olsa, Portal, Etibarnamə, WhatsApp kimi sahələr kartı doldurar; seçim sahə üzrədir | Bütün "bəli/xeyr" sahələri: kart səs-küylü olur |
| Nişan görünüşün "Kartda göstər" siyahısında seçilir (sütunlarda saxlanır, ADR-0087 kimi) | Hər görünüş özü qərar verir, yeni sxem yoxdur | Ayar işarəli sahəni hər yerdə avtomatik göstərmək: görünüşdən asılı olmayan gizli qayda |
| İşarələnmə günü **audit hadisələrindən** hesablanır: `item.updated` (`fields.<key>` → `true`) və ya `item.created` (sahə `true`), ən son gün, iş sahəsinin saat qurşağında. Siyahı cavabında `ticked_on` (`{açar: YYYY-MM-DD}`), yalnız hazırda `true` olan sahələr üçün | Tarix sahənin özündən ayrıla bilməz, köhnə qeydlər üçün doldurma (backfill) lazım deyil; ADR-0098/0104 ilə eyni qayda | Ayrıca saxlanan "ödəniş tarixi" sahəsi: əl ilə dəyişə, sahə ilə uyğunsuz qala bilər, köhnə qeydlər boş qalır |
| `ticked_on` yalnız siyahı cavabında (`GET …/items`), səhifə üçün bir sorğu ilə (`events_entity_idx`, səhifə ≤ 200); tək qeyd və ixrac doldurmur | Təqvim və cədvəl siyahıdan oxuyur; ixracda lazım deyil | Hər qeyd cavabında: lazımsız sorğu |
| Nişanlar kartda **birinci** gəlir (gün xanasında 2 etiket limiti daxilində görünsün), bərk yaşıl (cədvəldəki ✓ rəngi). Kartın sol kənar rəngini nişan vermir | Ödəniş ən vacib siqnaldır; format rəngi (ADR-0087) dəyişmir | Seçim etiketlərindən sonra: "+n" arxasında gizlənə bilər |
| Üzərinə gələndə: "<sahə>: <tarix> · N gün tez / vaxtında / N gün gec" (son tarix yoxdursa yalnız tarix); ekran oxuyucu üçün eyni mətn. Cədvəldə ✓ üzərində də eyni mətn | Rəng tək məna daşımır; cədvəldə də tarix görünür | — |

## Nəticələr

- API: `options.card_badge` sahə yaratma/yeniləmədə; dəyişiklik `field.updated` audit hadisəsinə düşür.
  Siyahı cavabında `ticked_on`.
- Veb: `lib/cardChips.ts` (`tickedTitle`, nişanlar birinci), `CalendarView`, `ItemTable`/`InlineCell` ✓ ipucu,
  sahə ayarlarında yeni seçim, "Kartda göstər" seçicisində nişan sahələri.
- Audit hadisəsi olmayan dəyər (məs. birbaşa idxal) tarixsiz qalır: nişan görünür, ipucu olmur.
- "Ödədi" səhvən işarələnib geri götürülsə nişan itir; yenidən işarələnəndə son gün götürülür.
- Kartdakı qeyd yeni işarələnəndə tarix siyahı yenidən yüklənəndə görünür.
- MAH-da aktivləşdirmək üçün: admin "Ödədi" sahəsində seçimi açır, təqvim görünüşündə "Kartda göstər"-də "Ödədi"
  seçilir.
