# ADR-0087: Təqvim kartında rəngli etiketlər və layihənin yeni iş növü

- Status: Qəbul edilib
- Tarix: 2026-12-07
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md), [ADR-0072](0072-renewal-date-colours-and-choice-chips.md), [ADR-0084](0084-plan-cells-and-date-field-calendar.md)

## Kontekst

FinTez SMM layihəsində postlar təqvimdə planlanır. Təqvim kartı yalnız başlığı göstərirdi: formatı
(Reels, Story) və platformanı görmək üçün hər kartı açmaq lazım idi, ay "çox sadə" görünürdü. Yeni iş
yaradanda növ layihədə ən çox olan növdən götürülür; boş SMM layihəsində bu "Tapşırıq" idi, "Post" yox.
Cədvəldəki "Siqnal" sütun adı da istifadəçiyə aydın deyildi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Təqvim kartı görünüşün sütunlarındakı seçim (select, multi-select) sahələrini rəngli etiket kimi göstərir; gün xanasında ən çox 2 etiket, qalanı "+n" | Ay bir baxışda oxunur; seçim rəngləri (ADR-0072) artıq var | Bütün sahələri göstərmək: xana dolar |
| Hansı sahələrin göstəriləcəyi "Kartda göstər" seçicisi ilə görünüşün sütunlarında saxlanır | Saxlanmış görünüş bunu yadda saxlayır, yeni sxem yoxdur | Ayrı `card_fields` konfiqi: eyni məlumat iki yerdə |
| Kartın sol kənarı birinci rəngli etiketin rəngindədir (gecikmə rəngi üstündür); başlıqdan əvvəl status nöqtəsi | Format rəngi təqvimi ritmli göstərir; status bir baxışda | Bütün kartı rəngləmək: mətn oxunmaz olur |
| Ekran oxuyucu üçün kartın adı: açar, başlıq, status və etiketlər | Rəng tək məna daşımır | — |
| Layihənin `default_type_id` ayarı (admin, yalnız arxivlənməmiş növ); yeni sətir və "Yeni iş" dialoqu onu istifadə edir, boşdursa köhnə qayda | Boş layihədə də düzgün növ | Növü görünüşdən təxmin etmək: gizli qayda |
| "Siqnal" sütunu "Diqqət" adlanır (en Attention, ru Внимание, tr Dikkat) | Təsdiq, bloklanma, gecikmə — diqqət tələb edənlərdir | — |

## Nəticələr

- Miqrasiya `00058_project_default_type.sql`: `projects.default_type_id` (NULL, növ silinəndə NULL olur).
- API: `PATCH /projects/{key}` `{default_type_id}`; layihə cavabında `default_type_id`.
- Veb: `lib/cardChips.ts`, `CardFieldsPicker`, layihə ayarlarında "Yeni işin növü".
- Arxivlənmiş növ default qalarsa, veb onu görmür və köhnə qaydaya qayıdır.
