# ADR-0081: Bütün bildirişlər gündə bir mail

- Status: Qəbul edilib
- Tarix: 2026-12-02
- Əsas: [ADR-0078](0078-one-notification-address-and-birthdays.md) (bir ünvan), [ADR-0070](0070-reminder-mail-to-one-address.md), [ADR-0059](0059-chat-status-changes-and-digest-minute.md) (səhər xülasəsinin vaxtı)

## Kontekst

ADR-0078-dən sonra bütün bildiriş mailləri bir ünvana (bizeyaz@fintez.az) gedirdi, amma ayrı-ayrı: səhər tarix
xatırlatmaları, ad günləri, gün ərzində hər təyinat üçün bir mail. FinTez: "bütün bildirişlər həmişə bir mail
içində gəlməlidir".

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| İş yerində bildiriş ünvanı varsa, hesab maili (dəvət) xaricində hər mail göndərilmir, `mail_digest`-ə yazılır | Bir yer, bir qayda: mail haradan gəlirsə gəlsin (xatırlatma, ad günü, avtomatlaşdırma, təyinat, qeyd) | Hər mənbəni ayrıca birləşdirmək: yeni mənbə yenə ayrıca mail olardı |
| Gündə **bir** birləşmiş mail: səhər xülasəsi vaxtından 15 dəqiqə sonra (FinTez: 09:45), mövzu "📬 Nebula — 02.12.2026: N bildiriş", hər hissə öz başlığı ilə, ayırıcı ilə | Həmin günün xatırlatmaları və ad günləri hamısı içində olur | Saatda bir: "bir mail" deyil |
| `workspaces.mail_digest_on` + sətir kilidi (`SKIP LOCKED`) + dedupe açarı `md:<ws>:<gün>` | Bir neçə replika və hər dəqiqəlik tick — gündə yalnız bir mail | — |
| Göndərildikdən sonra gələn bildirişlər ertəsi günün mailinə düşür | "Gündə bir mail" sözün əsl mənasında | Gecikmə: təcili təyinat səhərə qalır — Mattermost və tətbiqdaxili bildirişlər dərhal qalır |
| Bir maildə ən çox 500 hissə, artığı ertəsi günə | Mail ölçüsü | — |

## Nəticələr

- Miqrasiya 00056: `mail_digest`, `workspaces.mail_digest_on`.
- Mattermost, tətbiqdaxili bildirişlər və webhook-lar dəyişmir — dərhal gedir.
- Bilinən məhdudiyyət: bildiriş ünvanı silinəndə saxlanmış, hələ göndərilməmiş hissələr göndərilmir (ünvan yenidən
  qoyulanda növbəti maildə gedir).

## Əlavə (v0.4.35)

Gündəlik son tarix xülasəsi (`workspace.overdue_digest`, 09:30) əvvəl yalnız webhook-lara (Mattermost) gedirdi.
Bildiriş ünvanı varsa, xülasə həm də mail kimi (`overdue_digest.mail` işi) saxlanır və 09:45-dəki birləşmiş mailə
düşür.

## Əlavə (v0.4.58)

Təsdiq sorğusu mailləri və "Dərhal göndər" seçilmiş qayda mailləri gündəlik maili keçir, alıcıya dərhal gedir:
[ADR-0096](0096-direct-mail.md).
