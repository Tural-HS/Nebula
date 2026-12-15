# ADR-0128: Tələblər üzrə ümumi bal (60/20/20), az məlumat qaydası, fasilələr

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00082
- Əsas: [ADR-0126](0126-tracked-member-requests.md) (izlənən tələblər), [ADR-0127](0127-request-performance-panel.md) (panel)

## Kontekst

ADR-0127 paneli rəqəmləri ayrı-ayrı göstərir. Rəhbərlik bir baxışda müqayisə üçün tək göstərici — "Ümumi bal" istəyir,
amma əsas ölçü son tarixə əməl olaraq qalmalıdır (istifadəçi 2026-12-15 tövsiyəni təsdiqlədi: 60% vaxtında,
20% reaksiya sürəti, 20% keyfiyyət; çəkilər ayardır; 5-dən az həlldə "kifayət qədər məlumat yoxdur"; admin hər
fasilənin müddətini görür).

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| **Ümumi bal** = çəki₁ × vaxtında həll % + çəki₂ × normada reaksiya % + çəki₃ × keyfiyyət %, çəkilər faizlə, cəmi 100 (standart 60/20/20) | Əsas ölçü son tarixdir; reaksiya və keyfiyyət onu tamamlayır | Say əsaslı bal: tapşırığı bölməyi mükafatlandırır (ADR-0126) |
| **Vaxtında həll %** ADR-0127-dəki kimidir: üzrlü gecikmə vaxtında sayılır, gözləmə vaxtı çıxılır | Bir mənbə | — |
| **Normada reaksiya %** = dövrdə gələn tələblərdən ilk reaksiyası (qəbul, ilk cavab və ya həll) növünün **normasında** olanların payı. Norma iş dəqiqəsi ilə, ayardır: təcili 30, adi 120 (5–1440). Cavabsız qalıb norması keçmiş tələb **qaçırılmış** sayılır; hələ norması keçməyən cavabsız tələb ölçülmür | "Sürət" orta dəqiqə ilə deyil, normaya əməllə: bir uzun gecikmə balı sıfırlamır, hər tələb eyni çəkidədir | Orta reaksiya vaxtını bala çevirmək: miqyas ixtiyari olardı; cavabsızları saymamaq: heç açmamaq "yaxşı" görünərdi |
| **Keyfiyyət %** = dövrdə həll edilənlərdən **yenidən açılmayanların** payı | Göndərən həlli qəbul etmirsə iş əslində bitməyib | Göndərənin qiyməti (ulduz): əlavə addım, subyektiv |
| Dövrdə **5-dən az həll** varsa bal yoxdur: "az məlumat", izahında "kifayət qədər məlumat yoxdur…". Vaxtında həll % isə göstərilməyə davam edir (izahda vaxtında/gecikən/üzrlü sayları) | 1–2 tələbdən çıxan bal təsadüfi və ədalətsizdir | Rəqəmləri də gizlətmək: admin nə baş verdiyini görməzdi |
| Reaksiya ölçülməyibsə (məs. dövrdə gələn yoxdur, amma həll var) həmin hissə düşür, qalan çəkilər balı daşıyır | Olmayan məlumat sıfır sayılmamalıdır | Sıfır saymaq: əməkdaşın əleyhinə |
| Çəkilər və normalar — iş yerinin ayarı (`workspaces`, CHECK: hər çəki 0–100, cəmi 100; normalar 5–1440). Panelin altında "Ümumi bal" kartı, yalnız admin (`GET|PUT /workspaces/{ws}/member-requests/score-settings`), dəyişiklik audit olunur (`workspace.request_score_changed`) | Komandaya uyğunlaşdırmaq üçün; audit — kim nə vaxt qaydanı dəyişdi | Kodda sabit: hər dəyişiklik release tələb edərdi |
| Bal **oxunanda hesablanır**, saxlanmır | Ayar dəyişəndə köhnə dövrlər də eyni qayda ilə müqayisə olunur; saxlanmış bal köhnələrdi | Gecəlik snapshot: əlavə cədvəl və job, mənbə ilə uyğunsuzluq riski |
| Admin cədvəldə **"Gözləmə"** sütununu (həll edilənlərin fasilələrinin cəmi iş vaxtı, izahında fasilə sayı) və tələb siyahısında **hər fasilənin** başlanğıcı, sonu və müddətini görür. Əməkdaşın "Göstəricilərim"-ində bu sütun yoxdur, bal və hissələri var | Fasilə saatı dayandırır: sui-istifadə adminə görünməlidir | Fasiləni gizlətmək: "Məlumat gözləyirəm" saatı dayandırmaq üçün yol olardı |
| Excel ixracına sütunlar: fasilə sayı, normada reaksiya %, keyfiyyət %, ümumi bal % | Panel ilə eyni | — |

## Nəticələr

- Miqrasiya 00082: `workspaces`-ə beş sütun (sabit standartla — yalnız metadata) və iki CHECK (bir neçə sətir
  yoxlanır). Geri qaytarma sütunları silir.
- Bal ilk ay sınaqdır; çəkilər və normalar real məlumata baxıb dəyişdirilə bilər — dəyişiklik bütün dövrlərə aid olur.
- Gecikmə səbəbi və üzrlü sayma qaydası dəyişmir (ADR-0126).
