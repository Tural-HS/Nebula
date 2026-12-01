# ADR-0079: Yeni tapşırığa başqa layihədə əlaqəli tapşırıq yaratmaq (`create_linked`)

- Status: Qəbul edilib
- Tarix: 2026-12-01
- Əsas: [ADR-0056](0056-copy-fields-action.md) (sahələri köçür), [ADR-0073](0073-renewal-on-done.md) (dövrlər), [ADR-0028](0028-item-links-and-watchers.md) (linklər)

## Kontekst

FinTez-də lizinq reyestrinə (REY) yeni müştəri əlavə olunanda aylıq hesabat kartı (MAH) `copy_fields` + `create`
ilə avtomatik yaranır. Sığorta polisləri isə ayrı layihədədir (SIG, hər il bir kart), və REY-in il düymələri,
xatırlatmalar, "Görüldü → növbəti il" yalnız REY kartına **"əlaqəlidir"** linki ilə bağlı SIG kartları ilə işləyir.
Yeni müştəri üçün KASKO və İcbari kartlarını əl ilə yaratmaq və bağlamaq lazım idi; unudulsa, polis heç bir
xatırlatma almırdı.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Yeni avtomatlaşdırma əməliyyatı `create_linked`: `project` (hədəf), `key` + `value` (yeni kartın sabit sahəsi, məs. növ = KASKO), `fields` (mənbədən köçürülən sahələr, 0–30) | Ümumi həll: istənilən "yeni X üçün Y kartı" (polis, müqavilə, yoxlama); hər növ üçün ayrıca əməliyyat | `copy_fields`-ə link əlavə etmək: uyğunlaşdırma sahəsi ilə axtarış burada mənasızdır, iki növ eyni NV ilə toqquşardı |
| Yalnız **"Tapşırıq yaradıldı"** tətiyi ilə (qayda saxlananda yoxlanılır) | İstifadəçi SIG kartını qəsdən silsə, hər redaktədə yenidən yaranmamalıdır | `item.updated` ilə də: silinən kart geri qayıdardı |
| Yeni kart mənbənin adı ilə, hədəf layihədə ən çox işlədilən tiplə yaranır; sistem adından; link mənbəyə `relates`, yeni kart linkin `source`-u (əl ilə polisdən lizinqə bağlamaq kimi) | `copy_fields create` ilə eyni qayda; il düymələri və dövr zənciri bu linki oxuyur | — |
| Təkrar yox: mənbənin həmin layihədə sabit dəyəri eyni olan canlı əlaqəli kartı varsa heç nə edilmir; `(mənbə, layihə, sahə, dəyər)` üzrə advisory kilid, mənbə `FOR UPDATE` | Yenidən cəhd edilən iş ikinci kart yaratmasın; mənbə bu vaxt silinə bilməsin | Unikal indeks: dəyər JSON sahəsindədir, yenilənmiş (köhnə) dövr kartı da eyni dəyəri daşıyır |
| Hədəf tip sabit sahəni işlətmirsə, dəyər artıq etibarsızdırsa, mənbədə 100 link varsa — logda xəbərdarlıq, iş uğurlu bitir | Yenidən cəhd eyni nəticə verər | — |
| Yeni kartın `item.created` hadisəsi avtomatlaşdırma mənşəlidir, qaydaları yenidən işə salmır | Zəncirvari yaratma (A → B → A) mümkün deyil | — |

## Nəticələr

- Miqrasiya yoxdur: əməliyyat `automation_rules.actions` JSON-unda saxlanılır.
- UI: Ayarlar → Avtomatlaşdırma → əməliyyat "Əlaqəli tapşırıq yarat": hədəf layihə, sabit sahə, dəyər, köçürülən
  sahələr.
- FinTez: "Yeni lizinq → sığorta kartları" qaydası, tətik "Tapşırıq yaradıldı", şərt `project = REY`, iki
  əməliyyat → SIG (`policy_kind` = KASKO və İcbari). Polis nömrəsi və tarixləri əl ilə doldurulur; tarix boş olduqca
  xatırlatma getmir.
