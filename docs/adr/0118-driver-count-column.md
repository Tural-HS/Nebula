# ADR-0118: REY-də "Sürücülər" sütunu — müştərinin sürücü sayı avtomatik

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Miqrasiya: `00075_formula_card_children.sql` (yalnız trigger)
- Əsas: [ADR-0030](0030-formula-fields.md) (düstur sahələri), [ADR-0089](0089-linked-overdue-risk.md) və
  [ADR-0102](0102-cumulative-link-lateness.md) (törəmə dəyər + DB trigger), [ADR-0097](0097-auto-issue-documents.md)
  və [ADR-0099](0099-driver-documents.md) (sürücülər kartda, etibarnamə), [ADR-0106](0106-document-payment-schedule.md)

## Kontekst

REY ("Maliyyə İcarəsi Reyestri") cədvəlində "Sürücülük vəsiqəsinin son tarixi" (`dl_valid_until`) sütunundan sonra
**"Sürücülər"** sütunu lazımdır. O, müştərinin neçə sürücüsü olduğunu göstərir. Heç kim onu əl ilə yazmır. Sürücü
əlavə olunanda, çıxarılanda və ya geri qaytarılanda dəyər özü dəyişir.

ADR-0099-a görə sürücülər REY qeydinin **alt qeydləridir**. Onların tipi "Yalnız valideyn kartında" bayrağı daşıyır
(`card_only`), ona görə siyahılarda görünmürlər. Kartdakı "Çıxar" sürücünü silmir, onu tipin **ləğv** statusuna
keçirir. Etibarnamə sürücüyə görə buraxılır: hər aktiv sürücünün öz etibarnaməsi var, ləğv olunmuş sürücü yenilənmir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| **Nə sayılır:** qeydin canlı (silinməmiş), statusu **ləğv kateqoriyasında olmayan**, tipi `card_only` olan alt qeydləri | Kartdakı "Sürücülər" blokunda görünən aktiv sürücülər məhz bunlardır. "Çıxar" = ləğv statusu, deməli sayından çıxır; geri qaytarılan yenə sayılır | Etibarnamələri saymaq: sənəd ayda bir yenilənir, ləğv olunub yenidən buraxıla bilər, say sürüşərdi. Sürücü yeganə sabit mənbədir |
| **Müştərinin özü də sayılır** (+1) | İstifadəçinin qərarı (2026-12-14): sütun etibarnamə alan bütün şəxslərin sayıdır, müştəri də sürücüdür (öz vəsiqəsi var). Əlavə sürücüsü olmayan müştəri: **1** | Yalnız əlavə sürücülər: istifadəçi seçmədi |
| Yeni sahə növü yox, **düstur sahəsinin yeni daxili dəyəri** `@card_children`. FinTez-də sahə: `@card_children + 1`, `scale: 0` | Düstur sahəsinin hər şeyi hazırdır (ADR-0030): yalnız oxunan, saxlanılan dəyər; SQL-də sıralama, filtr, cəm, ixrac; görünüşdə adi `field.<key>` sütunu kimi istənilən yerə qoyulur. "+1" qaydası kodda deyil, audit olunan konfiqurasiyadadır | Ayrıca hesablanan sütun (alt tapşırıq sayı kimi): sıralama, filtr, ixrac, görünüş üçün hər yerdə yeni hal. Saxlanılan adi sahə: əl ilə dəyişər və ya sürüşərdi |
| `@card_children` adi, sabit açara bağlı deyil: `card_only` bayrağına baxır | ADR-0099-dakı kimi: açıq bayraq görünür, audit olunur; tipin adı və ya açarı dəyişəndə sakitcə pozulmur | Holder tipinin açarını ("surucu") koda yazmaq |
| Qeydin özü alt qeyddirsə, dəyər **boşdur**; alt qeydi yoxdursa **0** | Sürücünün öz kartında "1" görünməsin. "0 sürücü" ilə "aid deyil" fərqlidir (ADR-0030-un boş qaydası) | Hər yerdə 0 |
| `link` lazım deyil, düstur **volatile deyil** | Alt qeydlər qeydin özünə aiddir, tarixdən asılı deyil | — |
| **Dərhal yeniləmə:** alt qeyd yaradılanda, statusu və ya valideyni dəyişəndə, silinəndə həmin tranzaksiyada valideynin düstur dəyərləri yenidən hesablanır (`refreshFormulaParents`). Valideyn başqa tranzaksiya tərəfindən kilidlidirsə, buraxılır (`SKIP LOCKED`) | Kartda "+ Sürücü əlavə et"-dən sonra cədvəl və kart dərhal düzgün rəqəm göstərir. `SKIP LOCKED` iki eyni vaxtlı əlavədə deadlock-un qarşısını alır | Yalnız fon keçidi: bir dəqiqəyə qədər köhnə rəqəm |
| **Ehtiyat yol — DB trigger** `items_formula_card_children` (miqrasiya 00075): `card_only` alt qeyd yaradılanda, silinəndə, statusu, valideyni və ya tipi dəyişəndə, `@card_children` işlədən düstur varsa, workspace-in yenidən hesablama keçidi başlayır | Alt qeydlər çox yolla dəyişir (qaydalar, toplu redaktə, bağlı silmə, gələcək yollar). ADR-0089-dakı kimi hamısını tutan tək yer; worker bir dəqiqə ərzində işləyir | Hər yazma yolunda Go kodu: bir yol unudular |
| Tipin `card_only` bayrağı dəyişəndə də keçid başlayır (yalnız `@card_children` işlədən düstur varsa) | Bayraq nəyin sayıldığını müəyyən edir | — |
| Keçidin öz yazmaları (`nebula.computed_only`) trigger-i işə salmır | Dövrə yoxdur | — |

### Nümunə

Müştəri, sürücü yoxdur → **1**. "+ Sürücü əlavə et" → **2**. İkinci sürücü → **3**. Birini "Çıxar" → **2**.
Kartda adi alt tapşırıq (məs. "Zəng et") yaratmaq rəqəmi dəyişmir.

### Bilinən məhdudiyyətlər

- Düstur workspace səviyyəsindədir (ADR-0030): `@card_children + 1` hər üst səviyyəli qeyddə (MAH, ETB və s.) də
  saxlanılır, adətən 1. Sahə yalnız bağlandığı tipdə görünür (ADR-0089 ilə eyni qayda).
- İş axını redaktəsi ilə statusun kateqoriyası dəyişsə (məs. "Çıxarılıb" artıq ləğv deyil), keçid başlamır; növbəti
  alt qeyd dəyişikliyi və ya düsturun yadda saxlanması düzəldir.
- Lizinq qeydi silinəndə onun sürücüləri ADR-0021-ə görə üst səviyyəyə keçir; onların dəyəri trigger-in keçidi ilə
  yenilənir.

## Nəticələr

- Miqrasiya 00075: yalnız trigger, cədvəl dəyişmir. Geri qayıdanda trigger silinir; köhnə kod `@card_children`-i
  tanımır, belə düsturu kompilyasiya etmir və dəyərlərini olduğu kimi saxlayır.
- API: dəyişiklik yoxdur, yalnız düsturda yeni daxili dəyər. Düstur redaktorundakı kömək mətni 4 dildə onu izah edir.
- FinTez (deploy-dan sonra, audit olunan API ilə, SQL yox):
  1. `POST /fields`: `{"key": "drivers_count", "name": "Sürücülər", "type": "formula", "options": {"formula":
     {"expression": "@card_children + 1", "scale": 0}}}`.
  2. REY-in lizinq tipinə bağlamaq: `PUT /item-types/<tip>/fields/drivers_count` (`required: false`).
  3. REY-in default görünüşündə `field.drivers_count` sütununu `field.dl_valid_until`-dan dərhal sonra qoymaq
     (görünüşün `PATCH`-i ilə, `config.columns`).
