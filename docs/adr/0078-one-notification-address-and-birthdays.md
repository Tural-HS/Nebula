# ADR-0078: Bütün bildiriş mailləri bir ünvana; ad günləri Mattermost-a və maile

- Status: Qəbul edilib
- Tarix: 2026-12-01
- Əsas: [ADR-0070](0070-reminder-mail-to-one-address.md), [ADR-0054](0054-date-reminders.md)

## Kontekst

FinTez istəyir ki, Nebula-nın göndərdiyi **bütün** mail bildirişləri yalnız ortaq **bizeyaz** qutusuna getsin,
heç vaxt şəxsi ünvanlara (Elmar, Tural) yox. ADR-0070 yalnız tarix xatırlatmalarını bir ünvana yönəltmişdi;
avtomatlaşdırma (icraçıya bildiriş) və qeyd edilmə mailləri hələ şəxsə gedə bilərdi. Ad günləri (illik tarix
xatırlatması) isə yalnız tətbiqdə görünürdü: nə Mattermost-a, nə maile gedirdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| İş sahəsində `notify_email`: doldurulsa, **göndərmə anında** hər mailin alıcısı bu ünvanla əvəz olunur (bir alıcı) | Bir yer, bütün mənbələr (avtomatlaşdırma, qeyd edilmə, xatırlatma, gələcəkdəkilər) əhatə olunur; növbədəki köhnə işlər də | Hər mənbəni ayrıca dəyişmək: yenisi əlavə olunanda unudular |
| Dəvət mailləri (`account`) istisnadır | Dəvət linki dəvət olunan şəxsə getməlidir | — |
| Ad günləri: Mattermost üçün mesaj şablonu "🎂 Bu gün MAH-31 «…» — Ad günü: 01.12.1980 (46 yaş)"; gündə bir mail "🎂 Bu gün: Ad günü (N)" `notify_email`-ə | Xatırlatmalarla eyni kanallar | Hər ad gününə ayrıca mail: qutunu doldurur |
| `notify_email` boşdursa ad günü maili getmir | Kimə göndəriləcəyi bəlli deyil | — |
| Ayar: Ayarlar → Ümumi → "Bildiriş mailləri yalnız bu ünvana" (admin) | — | — |

## Nəticələr

- Miqrasiya 00055: `workspaces.notify_email`.
- API: `GET/PUT /workspaces/{ws}/notify-email` (admin).
- FinTez: `notify_email = bizeyaz@fintez.az`; MAH/REY/SIG Mattermost webhook-u `item.anniversary`-yə abunə olur.
