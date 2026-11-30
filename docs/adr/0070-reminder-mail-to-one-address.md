# ADR-0070: Xatırlatma mailləri bir ünvana, bir mail olaraq

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) (bu qərar onun mail hissəsini əvəz edir)

## Kontekst

ADR-0069-da hər xatırlatma bildiriş layihəsini görən hər üzvə ayrıca mail kimi gedirdi: ilk gün 5 xatırlatma
3 nəfərə 15 mail etdi. FinTez istədi ki, mail **həmişə bir mail** olsun və yalnız ortaq **bizeyaz** qutusuna
getsin, şəxsi ünvanlara yox.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihə qaydalarında `remind_email` (bir ünvan; boş = mail yoxdur) | Ortaq qutu; şəxsi ünvanlara mail getmir | Hər üzvə: istənmir |
| Planlayıcının bir dövrünün (gündə adətən bir) bütün xatırlatmaları bir `date_reminder.mail` işi → bir mail: mövzu "⏳ Tarix xatırlatmaları (N)" (bir xatırlatma olanda onun özü), hər sətirdə iş, sahə, tarix, qalan gün və keçid | 5 xatırlatma = 1 mail | Hər xatırlatmaya bir mail: qutunu doldurur |
| İş dövrün ilk xatırlatmasının açarı ilə təkrarlanmır; maili göndərərkən silinmiş işlər atlanır | Təkrar cəhd iki mail göndərmir | — |
| Tətbiqdaxili bildiriş və Mattermost dəyişmir | Onlar ayrı kanallardır | — |

## Nəticələr

- Miqrasiya 00051: `project_rules.remind_email`.
- Ayarlar → layihə qaydaları → Tarix xatırlatmaları: "Mail ünvanı".
- FinTez REY: `remind_email = bizeyaz@fintez.az`.
