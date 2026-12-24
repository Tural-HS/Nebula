# ADR-0080: Reyestr əsas mənbədir — sətir dövr tapşırıqlarını birtərəfli doldurur

- Status: Qəbul edilib
- Tarix: 2026-12-01
- Əsas: [ADR-0077](0077-year-overlay-on-the-row-table.md) (cədvəldə il üst qatı), [ADR-0073](0073-renewal-on-done.md) (dövrlər), [ADR-0079](0079-create-linked-items.md)

## Kontekst

ADR-0077-dən sonra REY cədvəlinin 13 sığorta sütunu SIG-dəki dövr tapşırıqlarından oxunurdu, kartın paneli isə
REY-in öz sahələrinə yazırdı. Yeni müştəri (REY-77) paneldə doldurulanda məlumat cədvəldə görünmürdü ("—"); SIG
kartları əl ilə bağlanmalı idi. FinTez-in qərarı: **lizinq reyestri əsasdır**, hər yer datanı oradan oxuyur; SIG
yalnız illər üzrə tarixçədir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| `periods.sync: true`: cədvəl sətrin öz dəyərlərini göstərir (üst qat yoxdur), `map` istiqaməti tərsinə işləyir — sətir → dövr tapşırığı | Bir mənbə: panel, cədvəl, ixrac, xatırlatma eyni dəyəri görür | İki tərəfli sinxron: toqquşmalar, dövr dəyişikliyi sətri pozardı |
| Sətir yaradılanda/dəyişəndə (`item.created`/`item.updated`, kim etsə də) `periods.sync` işi növbəyə düşür; hər qrup (KASKO, İcbari) üçün **cari** dövr tapşırığı (sətrə bağlı, varisi olmayan, ən yenisi) fərqli dəyərlərlə yenilənir | Hadisə yolu: audit, Aktivlik, webhook-lar adi redaktə kimi; dövr tapşırığı dəyişikliyi sətrə qayıtmır (dövr layihəsində `sync` yoxdur — dövr yoxdur) | Gecəlik toplu sinxron: gün ərzində fərqli dəyərlər |
| Cari dövr yoxdursa və sətirdə həmin qrupun ən azı bir dəyəri varsa — dövr tapşırığı yaradılır (sətrin adı, qrup, dəyərlər) və `relates` ilə bağlanır; dəyər yoxdursa yaradılmır | Boş kartlar yaranmasın (İcbari-si olmayan lizinq) | `create_linked` (ADR-0079): boş kartlar, əl ilə doldurma |
| `periods.end` (dövrün bitmə tarixi, xəritədə olmalıdır): sətirdəki tarix cari dövrünkündən **sonradırsa** — yeni dövr: yeni tapşırıq, `date_renewals`-a zəncir qeydi, köhnə linklər (`linkRenewal`), köhnəsi "done"-a (`closeRenewed`) | Polis yenilənəndə il tarixçəsi özü yığılır; il düymələri zənciri oxuyur | Hər dəyişiklikdə yeni dövr: tarix düzəlişi yeni il yaradardı |
| İki fərqli select sahə arasında (məs. `kasko_status` → `renewal_status`, `mtpl_insurer` → `insurer`) dəyər **etiketlə** köçürülür; uyğun etiket yoxdursa boş | Sahələrin seçim ID-ləri fərqlidir | ID ilə: səhv seçim |
| Sətir üzrə advisory kilid; dövr tapşırığı redaktəni qəbul etmirsə (təsdiq kilidi, məcburi sahə) — atlanır, növbəti sətir dəyişikliyi yenidən cəhd edir | Paralel iki redaktə iki kart yaratmasın; bir kart bütün sinxronu dayandırmasın | — |

## Nəticələr

- Miqrasiya yoxdur (`project_rules.periods` JSON-una `sync`, `end`).
- UI: `sync` ilə il üst qatı söndürülür; "Əsas cədvəl" REY-in öz datasıdır, il düymələri SIG tarixçəsini ayrıca
  cədvəldə göstərir.
- FinTez: REY xatırlatmaları yenidən REY-də (`kasko_end`, `mtpl_end`, 7 gün, status ilə gündəlik), SIG-in
  xatırlatmaları söndürülür; "Yeni lizinq → sığorta kartları" qaydası söndürülür.
- Bilinən məhdudiyyət: köhnə, bağlantısı silinmiş SIG kartları (REY-77-nin SIG-128/129-u, test qalıqları) öz-özünə
  bağlanmır; sinxron yenilərini yaradır.

## Əlavə (2026-12-24): tarix düzəlişi yeni dövr deyil

Sətirdə bitmə tarixi irəli çəkiləndə həmişə yeni dövr yaranırdı. 2-ci ilin bitməsi 31.12-dən 08.01-ə düzəldiləndə köhnə kart bağlandı
və başlanğıcı olmayan artıq "3-cü il" kartı yarandı.

- Bitmə 3 aydan az irəli çəkilibsə, bu, düzəlişdir: cari dövrün kartı yeni tarixi alır. Ən qısa polis 6 aydır.
- 3 ay və daha çox irəlidirsə, və ya sətrin başlanğıcı köhnə bitmədən tez deyilsə, əvvəlki kimi yeni dövr yaranır.
- Bitmə düzəldiləndə dövrün silinmiş varisindən qalan yenilənmə qeydi də silinir: dövr vaxtı çatanda yenidən yenilənə bilir.
