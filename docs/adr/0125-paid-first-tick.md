# ADR-0125: "Ödədi"nin ilk işarəsi ödəniş günüdür

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Miqrasiya: 00080
- Əsas: [ADR-0120](0120-late-grace-and-risk-project.md) (güzəşt, "Ödədi" dövrü bitirir),
  [ADR-0102](0102-cumulative-link-lateness.md) (kumulyativ risk), [ADR-0055](0055-cycle-due-dates.md) (dövrün "ödənib" sahəsi)

## Kontekst

ADR-0120-də belə yazılıb: "Ödədi" geri alınsa, kart yenidən gecikmiş sayılır (eyni dövr, böyük rəqəm qalır).
Yəni işarə sonradan söndürülüb yenidən yandırılanda gecikmə **ikinci işarənin günü** ilə yazılır.

Real hal (2026-12-14): müştərinin son tarixi 03.12 idi, "Ödədi" 04.12-də qoyuldu (1 gün, güzəşt daxilində, risk
0). 09.12-də funksiyalar sınanarkən işarə bir neçə dəfə söndürülüb yandırıldı. Gecikmə 6 gün yazıldı və REY-də
risk "orta" (6) oldu, halbuki müştəri gecikməmişdi. İstifadəçi: "adamın gecikməsi yoxdur".

Səhv işarəni gizlətməmək məqsədi düzgündür, amma söndür-yandır kliki (sınaq, səhv klik, filtr yoxlaması) daha
tez-tez olur və müştəriyə haqsız risk yazır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Dövrün (kart + son tarix) **ilk "Ödədi" işarəsinin günü** ödəniş günüdür. İşarə sonra söndürülüb yenidən yandırılsa, gecikmə ilk günə görə yazılır | Pul bir dəfə ödənir; ilk işarə onun qeydidir. Söndür-yandır riski dəyişmir | İkinci işarənin günü (ADR-0120): yuxarıdakı haqsız risk. Söndürməni "eyni gün"lə məhdudlaşdırmaq: 09.12 halı (5 gün sonra) yenə səhv olardı |
| İlk işarə yeni cədvəldə saxlanır: `item_paid_marks (item_id, due_date, paid_on)`. Vaxtında (son tarixdən əvvəl) işarə də yazılır | Vaxtında ödəyib sonra söndür-yandır edilən kart da gecikmiş sayılmasın | Hər dəfə audit hadisələrindən hesablamaq: trigger-də bahalı |
| İşarə **söndürülü olduğu müddətdə** kart ödənməmiş sayılır: gecikirsə, risk o an gecikməni göstərir (əvvəlki kimi) | Söndürülmüş işarə "hələ ödəməyib" deməkdir. Yenidən yandırılanda ilk gün qayıdır | Söndürməni nəzərə almamaq: həqiqətən ödənməyən kart gizlənərdi |
| Yeni son tarix (dövrün növbəti ayı, əl ilə dəyişiklik) işarəsiz başlayır | Hər ay öz ödənişidir | — |
| Risk: həqiqətən ödəməyib, amma səhvən "Ödədi" qoyulub, sonra düzəldilib, xeyli sonra ödəyibsə, gecikmə ilk (səhv) işarəyə görə az görünə bilər | İstifadəçi bu riski qəbul etdi ("Fix rule + correct"); belə halda audit jurnalında hər dəyişiklik görünür | — |
| Keçmiş: miqrasiya ilk işarələri audit hadisələrindən qurur (hadisənin snapshot-undakı son tarix üzrə), sonra `item_late_periods`-u ADR-0120 kimi yenidən qurur, hər işarənin günü ilk işarənin günü ilə. Bütün workspace-lərdə düsturlar yenidən hesablanır | MAH-56 kimi hallar özü düzəlir: 6 → 1 gün, güzəşt daxilində, risk 0. Prod-da yoxlanılıb: bu qaydadan təsirlənən yeganə qeyd budur | Tək qeydi əl ilə düzəltmək: qayda qalardı, təkrarlanardı |

## Nəticələr

- Yazan yer yenə `items_late_period` trigger-idir (ADR-0102/0120); yalnız funksiyası dəyişir, trigger özü yox.
- ADR-0120-nin "böyük rəqəm qalır" qaydası **eyni dövrdə təkrar işarə üçün** bu ADR ilə əvəz olunur; "done"
  ilə bitən dövrlər üçün dəyişmir.
- Geri qaytarma: Down miqrasiyası ADR-0120 funksiyasını qaytarır, yenidən qurulmuş qeydlər qalır.
