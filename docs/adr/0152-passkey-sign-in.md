# ADR-0152: Face ID / barmaq izi ilə giriş (passkey)

- Status: Qəbul edilib
- Tarix: 2026-12-29
- Əsas: [ADR-0002](0002-auth-and-api-conventions.md), [ADR-0036](0036-keycloak-login-theme.md), [ADR-0151](0151-installable-app-and-push.md) (telefona quraşdırılan tətbiq)

## Kontekst

Keycloak sessiyası 30 dəqiqə hərəkətsizlikdən sonra bitir. Telefonda bu, demək olar hər açılışda parol və kod yazmaq deməkdir. Sessiyanı
uzatmaq asandır, amma itmiş telefonda müştəri məlumatı açıq qalar.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Keycloak-ın öz passkey dəstəyi (26.4-dən rəsmi). Nebula-da yeni giriş kodu və yeni sirr yoxdur | Biometriya cihazdan çıxmır, server yalnız açıq açarı görür. Passkey yalnız öz domenimizdə işləyir, saxta sayta verilə bilməz | Uzun sessiya / "məni xatırla": itmiş telefon riski. Tətbiqin öz PIN-i: yeni təhlükəsizlik kodu |
| Passkey parol **və** kodu əvəz edir | Cihazın özü (birinci amil) + üz, barmaq və ya cihazın PIN-i (ikinci amil). Yoxlama məcburidir (`userVerification: required`) | Passkey + kod: rahatlıq itir, müdafiə demək olar artmır |
| Parol + kod qalır, heç kim məcbur edilmir | Cihaz itəndə ehtiyat yol | Məcburi passkey |
| Cihazı istifadəçi özü əlavə edir: hesab menyusu → Keycloak səhifəsi (`kc_action`). Son giriş 5 dəqiqədən köhnədirsə, Keycloak yenidən parol və kod soruşur | Açıq qalmış kompüterdə başqası öz telefonunu əlavə edə bilməsin | Nebula-nın öz qeydiyyat ekranı |
| Düymə yalnız cihaz bacaranda görünür | Boş səhifəyə aparmasın | — |
| Sessiya müddəti **dəyişmir** (30 dəqiqə / 10 saat) | Giriş indi bir toxunuşdur | — |
| Mövcud realm üçün skript: əvvəlcə giriş axınının kodu həqiqətən ötürdüyünü yoxlayır, yalnız sonra yandırır. `--status`, `--off` var | Realm şablonu mövcud realm-a təsir etmir | Konsolda əl ilə: təkrarlanmır |
| Passkey əlavə etmə və silmə hadisələri Keycloak-da yazılır | Audit | — |
| Ekranda "passkey" yox, "Face ID və ya barmaq izi" yazılır, 4 dildə | Keycloak-ın hazır azərbaycanca mətni onu səhvən "Şifrə" adlandırır | — |

## Nəticələr

- iPhone və Android passkey-i iCloud Keychain / Google Password Manager ilə sahibinin digər cihazlarına köçürür. Yəni giriş həmin
  Apple və ya Google hesabının təhlükəsizliyindən də asılıdır. Bu qəbul edilir; yalnız bir cihaza bağlı açar üçün fiziki açar lazım olardı.
- **Parolu dəyişmək passkey-i silmir.** Telefon itəndə və ya hesab şübhəlidirsə, admin onu Keycloak-da ayrıca silir (deploy README, §3).
- Passkey-in domeni giriş ünvanıdır (`NEBULA_AUTH_HOST`). Bu ünvan dəyişsə, hamı cihazını yenidən əlavə edir.
- Əlavə etmə səhifəsindəki "Digər cihazlardan çıxış et" seçilibsə, digər cihazlarda yenidən giriş lazımdır.
- Yoxlama: `e2e/passkey.spec.ts` real Keycloak-da parol + kod → cihazı əlavə et → yalnız passkey ilə giriş → silinmiş passkey-in rədd
  edilməsi. Skriptin funksiyaları CI-da eyni Keycloak-da işləyir (`scripts/passkeys-ci.sh`).
- **Real iPhone və Android-də hələ yoxlanılmayıb.** Apple və Keycloak sənədləri ana ekrandan açılan tətbiqdə passkey haqqında açıq heç nə
  yazmır, ona görə bu, komandaya elan etməzdən əvvəl bir iPhone-da sınanmalıdır.

## Mənbələr

- Keycloak 26.8.4: [Server Administration, Passkeys](https://www.keycloak.org/docs/latest/server_admin/),
  [26.4 passkey dəstəyi](https://www.keycloak.org/2025/09/passkeys-support-26-4)
- [passkeys.dev: cihaz dəstəyi](https://passkeys.dev/device-support/)
