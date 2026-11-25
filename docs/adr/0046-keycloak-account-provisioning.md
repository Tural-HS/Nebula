# ADR-0046: Dəvətdə Keycloak hesabının yaradılması

- Status: Qəbul edilib
- Tarix: 2026-11-25
- Əsas: [ADR-0002](0002-auth-and-api-conventions.md) (rollar), [ADR-0016](0016-invitations.md) (dəvətlər),
  [ADR-0018](0018-production-hardening.md) (`*_FILE` sirləri, admin API yalnız SSH tuneli ilə),
  [ADR-0025](0025-ui-languages.md) (4 dil), [ADR-0032](0032-intake-forms.md) (özünüqeydiyyat bağlıdır),
  [ADR-0038](0038-workspace-smtp-settings.md) (rate limit, təmizlənmiş xətalar)

## Kontekst

Kimlik Keycloak-dadır (realm `nebula`). Özünüqeydiyyat qəsdən bağlıdır (`registrationAllowed: false`): açılsa, "hesabı
olan hər kəs" auditoriyalı qəbul formaları (ADR-0032) ictimai olardı. Nəticədə yeni işçi üçün indi admin **əl ilə**,
SSH tuneli ilə admin konsoluna girib Keycloak istifadəçisi yaradır; yalnız sonra Nebula dəvəti (ADR-0016) və ya
`POST /workspaces/{ws}/members` işləyir. Bu, workspace sahibini server operatorundan asılı edir və pilot müştəridə ən çox
gecikən addımdır.

Hədəf: workspace sahibi/admini email ilə dəvət edəndə və həmin şəxsin Keycloak hesabı yoxdursa, Nebula hesabı yaradır,
Keycloak isə ona parol təyini linki göndərir (`execute-actions-email`: `UPDATE_PASSWORD`, `CONFIGURE_TOTP`; ünvanın təsdiqi üçün həm də `VERIFY_EMAIL`, aşağıda).
Özünüqeydiyyat bağlı qalır.

**İlkin şərt:** productionda `nebula` realm-ın SMTP-si hələ qurulmayıb. Keycloak məktubu öz SMTP-si ilə göndərir
(Nebula-nın `NEBULA_SMTP_*` və ya ADR-0038 ayarları ilə yox). SMTP olmadan link getmir — bu hal aşağıda ayrıca həll olunur.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| **Ayrıca confidential client** `nebula-provisioner` (realm `nebula`): yalnız `serviceAccountsEnabled`, standart/implicit/direct grant və device/CIBA söndürülüb, redirect URI yoxdur, `fullScopeAllowed: false` + yalnız bu iki rol üçün scope mapping, default client scope-lar yalnız `basic` (token-də `sub`) və `kc-admin-api` (Keycloak 26.8 admin API token-in `aud`-ında realm-ın admin URL-ini tələb edir; onsuz `401`). Service account-a **yalnız** `realm-management` client-inin `manage-users` və `view-users` rolları verilir, başqa heç nə (realm rolu, `default-roles-nebula` daxil olmaqla, yoxdur) | Ən az imtiyaz: Nebula yalnız istifadəçi axtarır, yaradır və action email göndərir. Ayrıca client — sirr yalnız bu işə aiddir, `nebula-web` public qalır və rotasiya müstəqildir | `master` realm-da admin: bütün instance üzərində hakimiyyət. `nebula-web`-ə service account: public client sirr saxlaya bilməz. `manage-realm`/`realm-admin`: SMTP, client-lər, IdP-lər də dəyişərdi |
| Sirr **`NEBULA_KEYCLOAK_PROVISIONER_SECRET_FILE`** ilə (Docker secret `nebula_keycloak_provisioner_secret`), heç vaxt env/compose/repo-da deyil. Realm şablonunda sirr yoxdur — Keycloak import zamanı özü yaradır; operator onu konsol/`kcadm` ilə oxuyub fayla yazır. Dev realm-da açıq dev sirri (`*-dev-only`, alice/bob parolları kimi) | ADR-0018: sirlər fayldır, `docker inspect` və `/proc/<pid>/environ`-da görünmür | Env dəyişəni: sızma yolları çoxdur |
| **Funksiya açıq-aşkar yandırılır**: `NEBULA_KEYCLOAK_ADMIN_URL` boşdursa (standart) söndürülüb, UI "hesab yarat" seçimini göstərmir, API `409 account_provisioning_disabled` qaytarır. URL varsa sirr məcburidir (startda yoxlanır). Sirr faylı compose-da həmişə mövcuddur (`gen-secrets.sh` boş yaradır, `preflight.sh` URL varsa boş faylı rədd edir) — mövcud qurulumlar yenilənəndə deploy pozulmur | Operator runbook-u (SMTP + client + sirr) bitirmədən yarımçıq vəziyyət olmur | Həmişə açıq: SMTP-siz serverdə hər dəvət xətaya düşərdi |
| **Realm `NEBULA_OIDC_ISSUER`-dən götürülür** (`…/realms/<realm>`), ayrıca ayar yoxdur; `master` startda rədd edilir. Bütün sorğular `NEBULA_KEYCLOAK_ADMIN_URL` + `/admin/realms/<realm>/…` və `/realms/<realm>/protocol/openid-connect/token`-ə gedir. **`master` realm-a heç bir sorğu getmir, master-də heç nə dəyişmir** | İstifadəçi Nebula-ya daxil olduğu realm-da yaranmalıdır; uyğunsuzluq səssiz "hesab yaranıb, amma giriş alınmır" olardı | Ayrıca `NEBULA_KEYCLOAK_REALM`: səhv konfiqurasiya imkanı |
| Ünvan **daxili**: productionda `http://keycloak:8080` (compose şəbəkəsi). Caddy `/admin`-i ictimai bağlayır (ADR-0018), ona görə admin API yalnız daxili şəbəkədən əlçatandır — sirr sızsa belə internetdən istifadə oluna bilməz. Productionda `http`-yə yalnız **tək hissəli host adı** (compose servis adı) üçün icazə var, digər hallarda `https` | Ehtiyat qat: sirr + şəbəkə | Admin API-ni ictimai açmaq: brute force/sirr sızmasına açıq |
| Bütün çıxış sorğuları **`internal/safehttp`** client-i ilə: redirect izlənmir, env proxy yoxdur, 10 s vaxt limiti, cavab gövdəsi 1 MiB ilə məhdud. Ünvan operator konfiqurasiyasıdır (private IP gözlənilir), ona görə `AllowPrivate`; amma URL-lər yalnız konfiqurasiyadan qurulur — Keycloak cavabındakı `Location` heç vaxt sorğulanmır, ondan yalnız UUID formatlı istifadəçi ID-si götürülür, path seqmentləri escape olunur | Cavab Nebula-nı başqa hosta yönəldə bilmir (SSRF); asılı qalan Keycloak sorğunu bloklamır | Standart `http.Client`: redirect izləyir, proxy env-ni oxuyur |
| Service account tokeni (`client_credentials`) yaddaşda, bitməsinə 30 s qalana qədər saxlanılır; `401` gəlsə bir dəfə yenilənir. Token və sirr heç vaxt loglanmır | Hər dəvətdə token sorğusu lazım deyil | — |
| **Kim**: yalnız **admin və sahib** (`requireRole(admin)`, mövcud dəvət qaydaları: öz rolundan yüksək rol yox, `owner` yalnız sahibdən). Qonaq/üzv `403`. Rate limit: **workspace başına 10 hesab əməliyyatı / saat** (replika başına, yaddaşda, `429` + `Retry-After`) — həm dəvət zamanı, həm təkrar cəhddə; üstəlik ADR-0016-nın gündə 100 dəvət limiti | Oğurlanmış admin sessiyası Keycloak-da kütləvi hesab yarada və ya başqalarının poçt qutusunu doldura bilməsin | DB-də limit: bir VPS üçün artıqdır |
| API: `POST …/invitations {email, role, create_account: true}`. **Əvvəl dəvət** (tranzaksiya + outbox, ADR-0016) yazılır, **sonra** Keycloak çağırılır. Keycloak uğursuz olsa dəvət qalır, cavab `201` + `account: {status, code, message}`. Təkrar cəhd: `POST …/invitations/{id}/account`. Hesab statusu dəvət sətrində saxlanılır (`account_status`, `account_user_id`, `account_error`; miqrasiya 00039) və siyahıda görünür | Dəvət yazılmadan Keycloak-da istifadəçi yaranmamalıdır (məs. `already_invited` xətasında yetim hesab + məktub). Keycloak xarici sistemdir, tranzaksiyaya daxil ola bilməz — ona görə nəticə saxlanılır və təkrarlanır | Əvvəl Keycloak: DB xətasında yetim hesab. Job növbəsi: admin nəticəni dərhal görmür və SMTP xətasını anlamır |
| **İdempotentlik**: email ilə dəqiq axtarış (`exact=true`). İstifadəçi **varsa** — yalnız dəvət gedir, Keycloak-da **heç nə dəyişmir** (parol, required actions, enabled, atributlar; email göndərilmir), status `existing`. Yalnız Nebula-nın **özünün yaratdığı** (ID dəvətdə saxlanıb) və hələ **parolu olmayan** istifadəçiyə təkrar cəhddə action email yenidən göndərilir | Mövcud hesaba "parolu yenilə" məktubu göndərmək hesab ələ keçirmə/sosial mühəndislik aləti olardı; özgə hesabı dəyişmək olmaz | Mövcuda da email: admin istənilən istifadəçinin parolunu sıfırlatdıra bilərdi |
| Yeni istifadəçi: `username = email`, `email`, `enabled: true`, `emailVerified: false`, `requiredActions: [UPDATE_PASSWORD, CONFIGURE_TOTP]`; heç bir rol, qrup, atribut, parol, ad yoxdur. Sonra `PUT …/users/{id}/execute-actions-email?client_id=nebula-web&lifespan=259200`, gövdə `["VERIFY_EMAIL","UPDATE_PASSWORD","CONFIGURE_TOTP"]`. **`VERIFY_EMAIL` linkdə məcburidir**: Keycloak 26.8.2-də (yoxlanılıb) yalnız `UPDATE_PASSWORD`/`CONFIGURE_TOTP` ilə link keçildikdən sonra da `emailVerified=false` qalır və ADR-0016-nın qəbul şərti (`email_verified`) ödənmir; `VERIFY_EMAIL` ilə Keycloak linkdən keçəni poçt qutusunun sahibi sayıb ünvanı təsdiqləyir. `VERIFY_EMAIL` hesabın öz required action-larına yazılmır (linksiz onsuz da heç kim daxil ola bilmir, girişdə doğrulama məktubu isə yenə SMTP tələb edərdi). Ad/soyad Nebula tərəfindən qoyulmur: realm-ın user profile-ı onları tələb edir, Keycloak ilk girişdə şəxsdən **öz adını** soruşur (Nebula-dakı ad oradan gəlir) | Required actions istifadəçidə də var: başqa yolla gəlsə də parol və OTP qurmadan daxil ola bilmir. `client_id=nebula-web` → işdən sonra "Tətbiqə qayıt" linki Nebula-ya aparır (redirect URI əlavə etmək lazım deyil) | `emailVerified: true` yaradılışda: email-ə nəzarət sübut olunmadan "təsdiqlənib" yazılardı; adı admin yazsa: səhv yazılış şəxsin profilində qalardı; ilkin parolu Nebula-nın yaratması: parol iki sistemdən keçərdi |
| Link müddəti **72 saat** (realm-ın admin action standartı 12 saatdır) | Həftə sonu göndərilən dəvət bazar ertəsi də işləsin; dəvətin 7 günündən qısadır. Vaxtı keçsə admin "Hesab məktubunu yenidən göndər" basır | 7 gün: uzunömürlü parol linki daha böyük riskdir |
| Eyni prosesdə hesab əməliyyatları **mutex** ilə ardıcıldır | İki admin eyni anda təkrar basanda iki istifadəçi yaranmasın; həcm kiçikdir | Paylanmış kilid: bir VPS üçün artıqdır |
| **SMTP qurulmayıbsa**: Nebula realm SMTP-sini oxuya bilmir (`view-realm` rolu qəsdən verilmir), ona görə xətanı `execute-actions-email` cavabından tanıyır. İstifadəçi yaranıb qalır (parolsuz, heç kim daxil ola bilmir — zərərsizdir), status `email_failed`, kod `idp_email_failed`, mesaj: *"Hesab yaradıldı, amma Keycloak parol məktubunu göndərə bilmədi. Realm SMTP-sini qurun (Realm settings → Email → Test connection), sonra «Hesab məktubunu yenidən göndər» basın."* UI həmin dəvətin yanında düyməni göstərir | Admin nə baş verdiyini və necə düzəldəcəyini görür; bərpa bir klikdir, yetim/ikinci hesab yaranmır. Runbook SMTP-ni funksiyanı yandırmazdan **əvvəl** qurmağı tələb edir | Uğursuzluqda istifadəçini silmək: `manage-users` ilə mümkündür, amma Nebula-nın Keycloak-da silmə yolu olmasın; təkrar cəhd onsuz da işləyir |
| Digər xətalar təmizlənir: Keycloak əlçatan deyil → `idp_unavailable`, `401/403` (səhv sirr və ya rol çatışmır) → `idp_unauthorized` (operatora "sirr/rolları yoxlayın"), `409` username toqquşması → `idp_conflict` (hesab dəyişdirilmir). Keycloak-ın xam cavabı, URL və IP-lər admin-ə və event-ə getmir; server loguna yalnız status kodu | ADR-0038 ilə eyni prinsip | — |
| **Audit**: `invitation.account_provisioned` hadisəsi (hər cəhd üçün bir): `email`, `outcome` (`existing`, `email_sent`, `email_failed`, `failed`), `created` (bu cəhd hesab yaratdımı), xəta halında `code`. Token, sirr, link, Keycloak cavabı **heç vaxt** | Kim kimə hesab yaratdı görünür; webhook-lara gedən hadisədə sir yoxdur (test bütün `events`-i yoxlayır). Keycloak tərəfində admin events (`adminEventsEnabled`, prod şablonunda açıqdır) eyni əməliyyatı service account adı ilə yazır | — |
| UI: Ayarlar → Üzvlər → dəvət formasında **"Hesabı yoxdursa, giriş hesabı yarat"** seçimi (funksiya açıq olanda görünür, standart seçilib); gözləyən dəvətlərdə hesab statusu nişanı və uğursuzluqda "Hesab məktubunu yenidən göndər". 4 dil | ADR-0025 | — |

## Axın

```
admin ──POST /invitations {create_account:true}──► Nebula
  Nebula: dəvət + outbox məktubu (tranzaksiya)  ─► commit
  Nebula ──client_credentials──► Keycloak /realms/nebula/…/token
  Nebula ──GET /admin/realms/nebula/users?email=…&exact=true──►
     ├─ var       → status existing (heç nə dəyişmir)
     └─ yoxdur    → POST /users  → ID dəvətə yazılır
                    → PUT /users/{id}/execute-actions-email
                         ├─ 204 → email_sent
                         └─ xəta → email_failed (SMTP) → admin düzəldir → POST …/account
yeni işçi: Keycloak məktubu → email təsdiqi + OTP + parol → Nebula dəvət linki → giriş (parol + OTP) → ad/soyad → "Qəbul et"
```

## Nəticələr

- Yoxlama: unit (saxta Keycloak), inteqrasiya (qonaq/üzv/admin, idempotentlik, SMTP-siz, limit, audit), real Keycloak 26.8.2 ilə
  `go test ./internal/kcadmin -run Live` (`NEBULA_TEST_KEYCLOAK_URL`) və brauzerdə tam axın (`e2e/invite-account.spec.ts`). Prod
  şablonu ilə (ictimai `KC_HOSTNAME`, ayrıca `KC_HOSTNAME_ADMIN`, daxili `http`) admin API və SMTP-siz `500 → idp_email_failed` də yoxlanılıb.

- Yeni işçi iki məktub alır: Keycloak-dan parol/OTP linki və Nebula-dan dəvət linki (ADR-0016). Hər ikisi lazımdır; dəvət
  hələ də yalnız təsdiqlənmiş email ilə qəbul olunur.
- `nebula-provisioner` sirri praktiki olaraq **`nebula` realm-ın istifadəçi admini** deməkdir: `manage-users` ilə istənilən
  realm istifadəçisinin parolu sıfırlana bilər. Qoruma: sirr yalnız faylda, admin API yalnız daxili şəbəkədən, Keycloak admin
  events açıq, rotasiya runbook-da. Nebula kodu yalnız axtarış, yaratma və action email çağırır.
- `master` realm-a toxunulmur; Nebula-nın master-də client-i və ya istifadəçisi yoxdur.
- Mövcud production realm şablondan yenidən import olunmur — client və SMTP runbook ilə (§3) əl ilə əlavə edilir.
- Rate limit və mutex replika başınadır (bir VPS-də kifayətdir).

## Açıq suallar

- Keycloak Fine-Grained Admin Permissions v2 ilə service account-u yalnız müəyyən qrupdakı istifadəçilərlə məhdudlaşdırmaq
  (`manage-users`-in bütün realm-a şamil olmasını aradan qaldırır).
- Nebula-da Keycloak məktubu yerinə öz məktubunu göndərmək (bir məktub): action token-i Nebula yarada bilmir, ona görə
  Keycloak-ın ExtensionPoint-i və ya tək məktub şablonu lazımdır.
- SSO/xarici IdP (Google/Microsoft) olan müştərilər üçün hesab yaratmaq əvəzinə IdP linki göndərmək.
