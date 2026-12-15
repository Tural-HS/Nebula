# ADR-0129: Layihənin maili yalnız öz ünvanına

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00084
- Əsas: [ADR-0070](0070-reminder-mail-to-one-address.md) (layihənin xatırlatma ünvanı),
  [ADR-0078](0078-one-notification-address-and-birthdays.md) (iş sahəsinin bir bildiriş ünvanı),
  [ADR-0081](0081-one-notification-mail-a-day.md) (gündə bir toplu mail), [ADR-0096](0096-direct-mail.md) (birbaşa mail)

## Kontekst

MD FinTez-in daxili ödəniş reyestridir (aylıq ödənişlər). 2026-12-14-də ona son tarixdən 2 iş günü əvvəl
xatırlatma qoşuldu (ADR-0124) və `remind_email` = Elmar Aydınovun ünvanı yazıldı. İstifadəçinin istəyi: MD
bildirişləri **yalnız** Elmar Aydınova getsin, ortaq `bizeyaz@` qutusuna yox.

Kodda isə belə idi:

1. Xatırlatma maili `remind_email`-ə növbəyə qoyulurdu, amma birbaşa deyildi. ADR-0078/0081 qaydasına görə hər
   adi mail iş sahəsinin bildiriş ünvanına (`workspaces.notify_email` = bizeyaz@) yönəlir və gündəlik toplu maildə
   gedir. Yəni layihənin xatırlatma ünvanı praktikada heç vaxt mail almırdı.
2. Gündəlik gecikmə/son tarix digesti bütün layihələrin qeydlərini, MD daxil, bildiriş ünvanına göndərirdi.
3. Qayda (`send_email`) mailləri və şərhdə qeyd edilmə (mention) mailləri də toplu maildə bizeyaz@-a gedirdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihənin **xatırlatma maili** (ADR-0070) həmişə birbaşa (ADR-0096) `remind_email`-ə gedir, bütün layihələr üçün | Admin ünvanı məhz layihə üçün yazıb; onu bizeyaz@-a yönəltmək ADR-0070-in mənasını itirirdi | Yalnız `mail_only` layihələrdə birbaşa: ünvan yazılıb, amma ora mail getmir — çaşdırıcıdır |
| Layihə qaydasına yeni ayar: **"Mail yalnız bu ünvana getsin"** (`project_rules.mail_only`, default söndürülü). MD-də yandırılır | Hansı layihənin bizeyaz@-dan çıxacağı açıq və audit olunan qərardır (`project_rules.updated`) | Kodda MD-yə xüsusi qayda: başqa layihədə təkrar lazım olsa kod dəyişməli olardı |
| `mail_only` layihənin **bütün maili** — qayda mailləri, qeyd edilmələr, gecikmə digestinin sətirləri, ad günü kimi illik tarixlər — yalnız `remind_email`-ə, dərhal gedir; bildiriş ünvanına və gündəlik toplu maile düşmür | İstifadəçinin sözü: "md ödənişləri bizeyaz mailinə getməsin". Bir sadə qayda: layihənin maili onun öz ünvanına | Qayda maillərini öz alıcılarına (məs. icraçıya) göndərmək: MD-də istək "yalnız Elmar"dır; qayda adminin seçdiyi ünvana birbaşa getsin istənsə, qaydada `direct` (ADR-0096) artıq var |
| Gecikmə digesti: iş sahəsinin digestindən `mail_only` layihələrin sətirləri çıxarılır (cəmlər də), həmin sətirlər layihənin **öz gündəlik digesti** kimi (mövzu `MD · 📋 Son tarixlər: …`) onun ünvanına gedir | Digest hadisəsi bir dəfə yaranır; Mattermost və webhook-lar eyni qalır, yalnız mail bölünür | Layihə üçün ayrı digest hadisəsi: chat və webhook-larda təkrar yaranardı |
| `mail_only` yandırılıb, amma ünvan boşdursa, layihə üçün **heç bir mail getmir** (UI bunu xəbərdar edir) | "bizeyaz@-a getməsin" pozulmasın; boş ünvan "mail istəmirəm" deməkdir | Bildiriş ünvanına qayıtmaq: istifadəçinin istədiyinin tam əksi |
| Tətbiqdaxili bildirişlər, Mattermost və webhook-lar **dəyişmir** | İstək yalnız mail haqdadır | — |
| Birbaşa mail (təsdiq sorğusu, `direct` qayda, üzv tələbi) və hesab maili (dəvət) dəyişmir | Onlar artıq öz alıcılarına gedir, bizeyaz@-a yox | — |
| Yönləndirmə göndərmə anında (`email.send` işində, maildəki `project_id` ilə) qərarlaşır | Ayar növbədəki mail göndərilənə qədər dəyişsə, son ayar tətbiq olunur | Növbəyə qoyanda qərar: ayar dəyişəndən sonra köhnə yönləndirmə qalardı |

## Nəticələr

- `EmailJob`-a `project_id` əlavə olunur (qayda və mention mailləri üçün). Köhnə, `project_id`-siz növbə işləri
  əvvəlki kimi bildiriş ünvanına gedir.
- Gecikmə digestinin mail işi artıq bildiriş ünvanı olmasa da yaranır, əgər ünvanı olan `mail_only` layihə varsa.
- `mail_only` olmayan layihələrdə yeganə dəyişiklik xatırlatma mailinin birbaşa getməsidir. Yeniləmədən əvvəl
  prod-da `remind_email`-i olan layihələr yoxlanılır.
- Geri qaytarma: Down miqrasiyası sütunu silir; layihənin maili yenidən bildiriş ünvanına gedir. Əvvəlki image
  sütunu oxumur.
