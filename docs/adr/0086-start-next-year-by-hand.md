# ADR-0086: Növbəti ili cədvəldən əl ilə başlatmaq

- Status: Qəbul edilib
- Tarix: 2026-12-05
- Əsas: [ADR-0077](0077-year-overlay-on-the-row-table.md), [ADR-0080](0080-row-feeds-period-items.md)

## Kontekst

Lizinq Reyestrində (REY) il sütunları xəritədəki sığorta xanalarını həmin ilin dövr qeydindən (SIG) göstərir.
Qrupun (KASKO, İcbari) o il üçün qeydi yoxdursa, xana redaktə olunmayan "—" idi. Yeni ili başlatmağın yeganə
yolu 1-ci ildə daha gec bitmə tarixi yazmaq idi (ADR-0080), amma bunu heç kim bilmirdi. FinTez: "2-ci il
xanalarına yazmaq olmur, əl ilə daxil etmək mümkün olmalıdır".

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Qrupun ən yeni ilindən **sonrakı** ildə boş xana redaktə olunur; ora yazılan dəyər həmin ili başladır | İstifadəçi ili gördüyü yerdə doldurur | Əvvəlcə bitmə tarixi tələb etmək: gizli qayda, istifadəçi bilmir |
| Yeni il: cari dövr qeydi olduğu kimi qalır (əvvəlki ilin tarixçəsi), yenisi onun varisi olur (zəncir, bağlantılar, köhnəsi "done") | Mövcud yeniləmə mexanizmi (`createPeriod`) eyni qalır | Cari qeydi dəyişmək: 1-ci ilin məlumatı itər |
| Sətrin həmin qrupa aid sahələri yeni ilin dəyərləri olur: yazılan dəyər, qalanları boş | Sətir əsas mənbədir (ADR-0080) və həmişə ən yeni ili göstərir; dəyər köçürmək (məs. şirkət) 2-ci ildə 1-ci ilin dəyərini göstərərdi | Dəyərləri köçürmək: status kimi sahələr səhv olar |
| Sətir dəyişikliyi və yeni dövr qeydi bir tranzaksiyada (`POST …/items/{n}/next-period`, üzv rolu, versiya yoxlaması, sətir üzrə kilid) | Sonrakı sinxron yeni qeydi cari görür və heç nə dəyişmir; 1-ci il boşalmır | İki ayrı sorğu: arada sinxron 1-ci ili boşaldardı |
| Qrupun heç bir qeydi yoxdursa — 1-ci il sətrin öz dəyəridir; 2-ci və sonrakı illər "əvvəlki ili doldurun" ipucu ilə bağlıdır. Ən yeni ildən iki il sonrası da bağlıdır | İl boşluqsuz gedir | — |

## Nəticələr

- `StartNextPeriod` (store), `groupValues`/`currentPeriod` sinxronla paylaşılır.
- Veb: `NextPeriodValue` xanası (ipucu: "Bu il üçün qeyd yoxdur. Yazsanız, bu il başlayır").
- Miqrasiya yoxdur.
