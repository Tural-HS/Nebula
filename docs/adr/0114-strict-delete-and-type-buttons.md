# ADR-0114: Ciddi layihədə qırmızı "Sil" və reyestrdə növ düymələri

- Status: Qəbul edilib
- Tarix: 2026-12-13
- Əsas: [ADR-0110](0110-strict-cancel.md), [ADR-0111](0111-outgoing-letter-blank.md)

## Kontekst

İstifadəçi (2026-12-13): etibarnamələrdə qırmızı "Sil" düyməsi olsun; silinənlər yalnız adminin gördüyü gizli
arxivə düşsün; silmək yalnız sənədin yaradıldığı gün mümkün olsun; "Ləğv et" ümumiyyətlə olmasın; silinən nömrə
yenidən verilsin (102 silinsə, yeni sənəd 102 olur). Məktublar reyestrində gedən və daxil olan sənəd üçün ayrıca
düymə olsun.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Ciddi layihədə qırmızı "Sil" düyməsi qeydi layihənin `canceled` kateqoriyalı statusuna keçirir (ADR-0110 qaydası) | İstənilən hər şey artıq var: yalnız ilk gün, geri açılmır, yalnız admin görür, nömrə və reyestr qeydi buraxılır, hər şey auditdə | Həqiqi silmə + ayrıca zibil qutusu: ikinci gizlətmə yolu, sənəd faylları və audit itər |
| Status siyahısı ciddi layihədə `canceled` statusunu göstərmir; "Sil" yalnız server onu təklif edəndə (ilk gün) görünür | Bir əməliyyat, bir düymə | — |
| Prod-da ETB və RST-nin "Ləğv edildi" statusu "Silindi" adlandırılır | Admin gizli qeydləri "Silindi" kimi görür | — |
| Məktub blankı olan layihədə "+ Yeni" əvəzinə hər növ üçün düymə: blankı olan növ → "Yeni gedən sənəd" (blank), digərləri → "Yeni <növ>" (forma həmin növlə açılır) | Gedən və daxil olan sənəd ayrı-ayrı yaradılır | Layihə ayarı ilə düymə siyahısı: indi lazım deyil |

## Nəticələr

- Miqrasiya yoxdur.
- Server qaydaları (ADR-0110) dəyişmir.
