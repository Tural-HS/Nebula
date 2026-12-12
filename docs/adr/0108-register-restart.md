# ADR-0108: Reyestr sayğacının yenidən başladılması

- Status: Qəbul edilib
- Tarix: 2026-12-12
- Əsas: [ADR-0101](0101-document-numbers.md), [ADR-0107](0107-auto-number-and-document-register.md)

## Kontekst

ADR-0107-də avtomatik nömrəli sahənin sayğacını yalnız indiyə qədər verilmiş ən böyük nömrədən yuxarı qoymaq olurdu:
nömrə heç vaxt təkrarlanmırdı. Bu nömrəyə ləğv edilmiş və silinmiş qeydlərin nömrələri də daxil idi.

Biznes indi verilmiş bütün etibarnamələri ləğv edib onları yenidən verir. Elmar sənədləri əl ilə yenidən verəcək.
Yeni sənədlər ETL-102 = G№ 102-dən başlamalıdır. Bunun üçün iki şey lazımdır:

1. Sayğacı ləğv edilmiş qeydlərin tutduğu nömrəyə qaytarmaq. ADR-0107-nin yoxlaması bunu rədd edirdi.
2. Sənəd nömrəsi şablon üzrə unikaldır (`document_issues (template_id, doc_number)`, ADR-0101). Ləğv edilmiş sənədin
   nömrəsi (məs. ETL-129) yenidən verilə bilmir. Sayğac həmin nömrəyə çatanda sənəd verilməzdi. Tranzaksiya geri
   qayıdardı, sayğac da yerində qalardı. Beləliklə, sonrakı hər cəhd eyni xəta ilə dayanardı.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Sayğac yoxlaması **ləğv edilmiş** (status kateqoriyası `canceled`) qeydlərin nömrəsini saymır. Silinmiş qeydlər əvvəlki kimi sayılır. Canlı qeydin nömrəsindən aşağı qoymaq yenə də olmur | Kütləvi ləğvdən sonra reyestr yenidən başlaya bilir. Canlı qeydlərdə dublikat olmur | Yoxlamanı tam götürmək: canlı dublikat. Ləğv edilmiş qeydlərin nömrəsini silmək və ya dəyişmək: tarixçəni pozur, nömrə yalnız serverindir (ADR-0107) |
| Reyestrdə nömrə ləğv edilmiş qeyd ilə canlı qeyd arasında **təkrarlana bilər** (məs. G№ 102 iki dəfə: biri "Ləğv edildi", biri canlı). Bu qəbul edilmiş riskdir | Biznesin qərarı (2026-12-12): yeni sənədlər 102-dən başlasın. Ləğv edilmiş qeyd öz statusu, tarixi və sənədə linki ilə ayırd olunur | Yeni sənədləri növbəti boş nömrədən başlatmaq (ETL-131): dublikatsızdır, amma biznes 102-ni seçdi |
| Ləğv edilmiş qeydi yenidən açmaq dublikatı canlı edə bilər. Bunu bloklamırıq | Nadir haldır, status dəyişikliyi auditdədir | Status dəyişikliyində yoxlama: hər yeniləməyə sorğu əlavə edir |
| Reyestrdən sənəd verilərkən `<prefix><№>` artıq bu şablonun sənədinə məxsusdursa (ləğv edilmiş olsa belə), reyestr sayğacı **növbəti nömrəyə keçir**, boş nömrə tapılana qədər. Ötürülən nömrələr qeydin `item.created` hadisəsində `skipped_numbers` kimi yazılır. 1000-dən çox nömrə ardıcıl tutulubsa, sənəd 422 ilə verilmir | Sənəd nömrəsi reyestr nömrəsi ilə eyni qalır (ETL-N = G№ N). Verilmə dayanmır. Ötürülən nömrə auditdə görünür | Sənəd nömrəsini reyestr nömrəsindən ayırmaq: ADR-0107-nin "bir sıra" tələbini pozur. Unikal indeksi götürmək: sənəd nömrəsi ikiləşir |
| Əl ilə yazılan məktub nömrəni ötürmür: onun sənədi yoxdur, nömrəsi ləğv edilmiş qeydinki ilə üst-üstə düşə bilər | Məktubun sənəd nömrəsi yoxdur, unikal indeksə toxunmur | — |

## Nəticələr

- Prod-da addımlar: 1) ETB-dəki ləğv edilməmiş etibarnamələr və onların reyestr qeydləri audit olunan store ilə
  "Ləğv edildi" statusuna keçir. 2) Sonra admin `reg_out_no` sayğacını 102-yə qoyur (`PATCH /fields/reg_out_no`,
  `field.updated` auditdə). Ardıcıllıq vacibdir: canlı qeydlər qaldıqca 102 rədd edilir.
- Bugünkü vəziyyətə görə ETL-102…128 boşdur. ETL-129 və ETL-130 ləğv edilmiş sənədlərdədir, ona görə ötürüləcək:
  ETL-128-dən sonra növbəti sənəd ETL-131 = G№ 131 olacaq. Bu müddətdə əl ilə yazılan məktub G№ 129 və ya 130 ala bilər.
- Reyestr cədvəlində dublikatları ayırmaq üçün status sütununa baxmaq lazımdır.
