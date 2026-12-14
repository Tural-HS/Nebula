# ADR-0121: Silinənlər arxivi və silinən sənədin nömrəsi

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Əsas: [ADR-0110](0110-strict-cancel.md), [ADR-0116](0116-strict-delete-in-table.md), [ADR-0117](0117-counter-restart-drops-pool.md)

## Kontekst

1. Ciddi layihədə silinən ("Silindi") sənədləri adminlər cədvəldə görürdü (ADR-0110). İstifadəçi (2026-12-14):
   silinənlər gizli arxivə yığılsın, cədvəldə görünməsin.
2. Test sənədləri silinib reyestr 102-dən yenidən başladılandan sonra ilk etibarnamə 103 aldı. Səbəb: silinmiş
   ETB-48-in sənəd nömrəsi "102" `document_issues`-da qalmışdı. Nömrə şablon üzrə unikaldır
   (`document_issues_doc_number_idx`), ona görə reyestr 102-ni keçdi.

## Qərarlar

| Qərar | Səbəb |
|---|---|
| Ciddi layihədə silinən qeydlər heç kimin cədvəlində yoxdur. Admin onları yalnız "Silinənlər arxivi" düyməsi ilə (`category=canceled`) görür | İstifadəçi istəyi; arxiv ayrıca görünüşdür, sənəd açılır, nömrə və audit yerindədir |
| Üzv arxivi aça bilmir (siyahı boşdur), tək qeyd əvvəlki kimi 404 | ADR-0110 dəyişmir |
| Silinən sənəd nömrəsini buraxır (`document.number_released`, `reason: item_deleted`) | Silinmiş sənəd nömrəni heç vaxt istifadə etməyəcək |
| Miqrasiya `00078` əvvəl silinmiş sənədlərin nömrələrini buraxır | ETB-48 kimi köhnə hallar |

## Nəticələr

- Deploy-dan sonra `reg_out_no` sayğacı audit olunan API ilə yenidən 102 qoyulur (hovuzdakı 103 ADR-0117 ilə çıxır).
- Miqrasiya hadisə yazmır: buraxılan nömrələr silinmiş sənədlərindir, `item.deleted` hadisələri artıq var.
