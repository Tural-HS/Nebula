# ADR-0117: Sayğac yenidən başladılanda boşaldılmış nömrələr

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Əsas: [ADR-0107](0107-auto-number-and-document-register.md), [ADR-0108](0108-register-restart.md), [ADR-0110](0110-strict-cancel.md)

## Kontekst

Ciddi layihədə ləğv edilən sənədin nömrəsi hovuza (`field_number_pool`) qayıdır və növbəti sənəd əvvəlcə hovuzdakı
ən kiçik nömrəni alır (ADR-0110). Test sənədlərindən sonra reyestr 102-dən yenidən başladılanda hovuzda 104 qalmışdı:
sayğac 102 olsa da, növbəti sənəd 104 alardı.

## Qərar

Admin avtomatik nömrə sahəsinin `next_number` dəyərini N qoyanda hovuzdan N və ondan böyük nömrələr silinir: sayğac
onları onsuz da sıra ilə verəcək. N-dən kiçik boşaldılmış nömrələr hovuzda qalır və əvvəlki kimi birinci verilir.
Silinən nömrələr `field.updated` hadisəsində `number_pool_dropped` kimi yazılır.

| Alternativ | Niyə yox |
|---|---|
| Hovuzu bütöv təmizləmək | N-dən kiçik boşluqlar itərdi |
| Prod-da SQL ilə silmək | Konfiq dəyişiklikləri yalnız audit olunan API ilə |

## Nəticələr

- Miqrasiya yoxdur. Mövcud yoxlama dəyişmir: N ləğv edilməmiş ən böyük nömrədən böyük olmalıdır.
