# ADR-0096: Təsdiq sorğusu və "dərhal göndər" mailləri birbaşa alıcıya

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Əsas: [ADR-0078](0078-one-notification-address-and-birthdays.md) (bir ünvan), [ADR-0081](0081-one-notification-mail-a-day.md) (gündə bir mail), [ADR-0026](0026-four-eyes-approvals.md) (təsdiqlər)

## Kontekst

ADR-0078/0081-dən sonra iş yerində bildiriş ünvanı varsa, hesab maili xaricində hər mail həmin ünvana (FinTez:
bizeyaz@fintez.az) gündə bir toplu mail kimi gedirdi. Nəticədə:

- Etibarnamə təsdiqə göndəriləndə təsdiqləyici (Elmar) mail almırdı: təsdiq sorğusu üçün ümumiyyətlə mail yox idi,
  yalnız tətbiqdaxili bildiriş.
- SMM-də "yeni tapşırıq → Aydana mail" qaydası Aydana çatmırdı, ertəsi gün bizeyaz@-in toplu mailinə düşürdü.

FinTez: təsdiq gözlənilərkən təsdiqləyiciyə mail mütləq getməlidir; SMM-də tapşırıq yaradılanda icraçıya mail
dərhal getməlidir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Mail işinə `direct` bayrağı: hesab maili kimi bildiriş ünvanını və gündəlik maili keçir, öz alıcılarına dərhal gedir | Bir yerdə (`sendEmail`) bir qayda; qalan hər mail ADR-0081 kimi qalır | Bildiriş ünvanını söndürmək: xatırlatmalar və ad günləri yenə ayrı-ayrı mail olardı |
| Təsdiq sorğusu (`approval.requested`) təsdiqləyicilərə **dərhal** mail göndərir | Təsdiq gözləyir, iş dayanıb; səhərə qalmamalıdır | Yalnız tətbiqdaxili: istifadəçi proqramı açmayanda görmür |
| Alıcılar: həmin sorğu üçün tətbiqdaxili bildiriş alanlar (aktiv üzvlər) | Məzuniyyət, əvəzedici, sorğunu göndərən — hamısı bir dəfə hesablanır (ADR-0042) | Alıcıları ayrıca hesablamaq: iki yerdə fərqlənə bilərdi |
| Avtomatlaşdırmada `send_email` üçün "Dərhal göndər" (`direct: true`) seçimi; başqa əməliyyatda 422 | Hansı mailin dərhal getdiyini admin qayda-qayda seçir | Hər qayda maili dərhal: ADR-0081 ("gündə bir mail") pozulardı |

## Nəticələr

- Miqrasiya yoxdur: bayraq iş payload-unda və qaydanın `actions` JSON-undadır.
- Spam riski artmır: `send_email` alıcıları əvvəlki kimi yalnız iş yerinin üzvləri, `assignee` və `reporter`-dir.
- Təsdiq mailinin dedupe açarı `apr:<event id>`: təkrar işləmədə ikinci mail getmir.
- Təsdiqlənmə, rədd və gecikmə bildirişləri əvvəlki kimidir (tətbiqdaxili və gündəlik mail).
