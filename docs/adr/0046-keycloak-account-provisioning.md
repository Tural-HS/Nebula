# ADR-0046: Dəvətdə Keycloak hesabının yaradılması

- Status: Qəbul edilib
- Tarix: 2026-11-25 (yeniləmə: 2026-12-08 — fine-grained admin permissions v2, aşağıda)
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
| **Funksiya açıq-aşkar yandırılır**: `NEBULA_KEYCLOAK_ADMIN_URL` boşdursa (standart) söndürülüb, UI "hesab yarat" seçimini göstərmir, API `409 account_provisioning_disabled` qaytarır. **Üstəlik workspace üzrə opt-in**: `NEBULA_KEYCLOAK_PROVISION_WORKSPACES` (vergüllə ayrılmış slug-lar; boş — hər yerdə söndürülüb). Slug formatı startda yoxlanır, URL-siz siyahı startı dayandırır; mövcud olmayan slug startda `WARN` ilə loglanır. Siyahıda olmayan workspace-də vəziyyət URL boş olduğu kimidir (`409`, seçim görünmür, Keycloak-a sorğu yoxdur). Slug-lar dəyişməzdir, ona görə yoxlama sorğu zamanı slug ilə aparılır URL varsa sirr məcburidir (startda yoxlanır). Sirr faylı compose-da həmişə mövcuddur (`gen-secrets.sh` boş yaradır, `preflight.sh` URL varsa boş faylı rədd edir) — mövcud qurulumlar yenilənəndə deploy pozulmur | Operator runbook-u (SMTP + client + sirr) bitirmədən yarımçıq vəziyyət olmur. **Workspace-i hər daxil olmuş istifadəçi yarada bilir** (`POST /workspaces` rol tələb etmir) və onun sahibi olur: opt-in olmadan istənilən istifadəçi realm-da hesab yarada bilərdi (review M1) | Həmişə açıq: SMTP-siz serverdə hər dəvət xətaya düşərdi. Workspace yaratmağı rol ilə bağlamaq: pilotun "özün yarat" axınını pozur. Workspace ID-ləri ilə siyahı: operator üçün əlverişsiz, slug onsuz da dəyişmir |
| **Realm `NEBULA_OIDC_ISSUER`-dən götürülür** (`…/realms/<realm>`), ayrıca ayar yoxdur; `master` startda rədd edilir. Bütün sorğular `NEBULA_KEYCLOAK_ADMIN_URL` + `/admin/realms/<realm>/…` və `/realms/<realm>/protocol/openid-connect/token`-ə gedir. **`master` realm-a heç bir sorğu getmir, master-də heç nə dəyişmir** | İstifadəçi Nebula-ya daxil olduğu realm-da yaranmalıdır; uyğunsuzluq səssiz "hesab yaranıb, amma giriş alınmır" olardı | Ayrıca `NEBULA_KEYCLOAK_REALM`: səhv konfiqurasiya imkanı |
| Ünvan **daxili**: productionda `http://keycloak:8080` (compose şəbəkəsi). Caddy `/admin`-i ictimai bağlayır (ADR-0018), ona görə admin API yalnız daxili şəbəkədən əlçatandır — sirr sızsa belə internetdən istifadə oluna bilməz. Productionda `http`-yə yalnız **tək hissəli host adı** (compose servis adı) üçün icazə var, digər hallarda `https` | Ehtiyat qat: sirr + şəbəkə | Admin API-ni ictimai açmaq: brute force/sirr sızmasına açıq |
| Bütün çıxış sorğuları **`internal/safehttp`** client-i ilə: redirect izlənmir, env proxy yoxdur, 10 s vaxt limiti, cavab gövdəsi 1 MiB ilə məhdud. Ünvan operator konfiqurasiyasıdır (private IP gözlənilir), ona görə `AllowPrivate`; amma URL-lər yalnız konfiqurasiyadan qurulur — Keycloak cavabındakı `Location` heç vaxt sorğulanmır, ondan yalnız UUID formatlı istifadəçi ID-si götürülür, path seqmentləri escape olunur | Cavab Nebula-nı başqa hosta yönəldə bilmir (SSRF); asılı qalan Keycloak sorğunu bloklamır | Standart `http.Client`: redirect izləyir, proxy env-ni oxuyur |
| Service account tokeni (`client_credentials`) yaddaşda, bitməsinə 30 s qalana qədər saxlanılır; `401` gəlsə bir dəfə yenilənir. Token və sirr heç vaxt loglanmır | Hər dəvətdə token sorğusu lazım deyil | — |
| **Kim**: yalnız **admin və sahib** (`requireRole(admin)`, mövcud dəvət qaydaları: öz rolundan yüksək rol yox, `owner` yalnız sahibdən). Qonaq/üzv `403`. Rate limit üç qatdır (replika başına, yaddaşda, `429` + `Retry-After`), hamısı birlikdə: **workspace başına 10 / saat**, **istifadəçi (actor) başına 10 / saat** bütün workspace-lər üzrə və **qlobal 30 / saat** — həm dəvət zamanı, həm təkrar cəhddə; üstəlik ADR-0016-nın gündə 100 dəvət limiti. Biri rədd edərsə digərlərindən götürülən token qaytarılır. Token dəvət yoxlanmadan **əvvəl götürülür, dəvət rədd edilsə qaytarılır** (403 rol qaydası, 422 email, 409 təkrar dəvət) — ona görə `429` yetim dəvət qoymur, səhv sorğular isə limiti yemir; təkrar cəhddə dəvət əvvəl tapılır (404 token yemir) | Oğurlanmış admin sessiyası və ya bir neçə workspace-in admini olan bir şəxs Keycloak-da kütləvi hesab yarada və ya başqalarının poçt qutusunu doldura bilməsin; qlobal limit bütün opt-in workspace-lərin cəmini məhdudlaşdırır | DB-də limit: bir VPS üçün artıqdır. Yalnız workspace açarı: bir şəxs çox workspace yaradıb limiti çoxalda bilərdi |
| API: `POST …/invitations {email, role, create_account: true}`. **Əvvəl dəvət** (tranzaksiya + outbox, ADR-0016) yazılır, **sonra** Keycloak çağırılır. Keycloak uğursuz olsa dəvət qalır, cavab `201` + `account: {status, code, message}`. Təkrar cəhd: `POST …/invitations/{id}/account`. Hesab statusu dəvət sətrində saxlanılır (`account_status`, `account_user_id`, `account_error`; miqrasiya 00059) və siyahıda görünür | Dəvət yazılmadan Keycloak-da istifadəçi yaranmamalıdır (məs. `already_invited` xətasında yetim hesab + məktub). Keycloak xarici sistemdir, tranzaksiyaya daxil ola bilməz — ona görə nəticə saxlanılır və təkrarlanır | Əvvəl Keycloak: DB xətasında yetim hesab. Job növbəsi: admin nəticəni dərhal görmür və SMTP xətasını anlamır |
| **İdempotentlik**: email ilə dəqiq axtarış (`exact=true`, tam təmsil — atributlar üçün). İstifadəçi **varsa** və Nebula-nın deyilsə — yalnız dəvət gedir, Keycloak-da **heç nə dəyişmir** (parol, required actions, enabled, atributlar; email göndərilmir). Nebula-nın hesabı: ID dəvətdə saxlanıb **və ya** hesabda `nebula_provisioned=true` atributu var. Belə hesab **aktivdirsə və heç bir credential-ı yoxdursa** (parol, OTP, passkey) action email yenidən göndərilir və ID dəvətə yazılır; credential varsa və ya operator hesabı söndürübsə toxunulmur. **Atributu olmayan hesaba heç vaxt toxunulmur** | Mövcud hesaba "parolu yenilə" məktubu göndərmək hesab ələ keçirmə/sosial mühəndislik aləti olardı; özgə hesabı dəyişmək olmaz. **Atribut (review M2)**: `POST /users` uğurlu olub, amma ID-nin qeydi alınmasa (DB xətası) və ya kontekst 201 oxunmadan bitsə, yalnız ID-yə baxan təkrar cəhd hesabı "mövcud" sayardı — link getməzdi, şəxs heç vaxt daxil ola bilməzdi (parol yoxdur, `resetPasswordAllowed: false`). Atribut yaradılışla **eyni sorğuda** yazılır, ona görə itə bilməz. Dəvət ləğv edilib yenidən göndəriləndə də (yeni dəvətdə ID yoxdur) hesab tanınır | Mövcuda da email: admin istənilən istifadəçinin parolunu sıfırlatdıra bilərdi. Uğursuz qeyddə hesabı silmək: Nebula-nın silmə yolu olmasın. Yalnız ID: yuxarıdakı itmiş hesab |
| Yeni istifadəçi: `username = email`, `email`, `enabled: true`, `emailVerified: false`, `requiredActions: [UPDATE_PASSWORD, CONFIGURE_TOTP]`, atribut **yalnız** `nebula_provisioned: ["true"]`; heç bir rol, qrup, parol, ad yoxdur. Atribut realm-ın **user profile**-ında elan olunmalıdır (view/edit yalnız **admin**, validator `^true$`; şablonlarda var, mövcud realm üçün runbook §3 addım 6): Keycloak 26.8.2-də (yoxlanılıb) elan olunmamış atributu admin API **səssizcə atır**. İstifadəçi onu görə və dəyişə bilmir. Sonra `PUT …/users/{id}/execute-actions-email?client_id=nebula-web&lifespan=259200`, gövdə `["VERIFY_EMAIL","UPDATE_PASSWORD","CONFIGURE_TOTP"]`. **`VERIFY_EMAIL` linkdə məcburidir**: Keycloak 26.8.2-də (yoxlanılıb) yalnız `UPDATE_PASSWORD`/`CONFIGURE_TOTP` ilə link keçildikdən sonra da `emailVerified=false` qalır və ADR-0016-nın qəbul şərti (`email_verified`) ödənmir; `VERIFY_EMAIL` ilə Keycloak linkdən keçəni poçt qutusunun sahibi sayıb ünvanı təsdiqləyir. `VERIFY_EMAIL` hesabın öz required action-larına yazılmır (linksiz onsuz da heç kim daxil ola bilmir, girişdə doğrulama məktubu isə yenə SMTP tələb edərdi). Ad/soyad Nebula tərəfindən qoyulmur: realm-ın user profile-ı onları tələb edir, Keycloak ilk girişdə şəxsdən **öz adını** soruşur (Nebula-dakı ad oradan gəlir) | Required actions istifadəçidə də var: başqa yolla gəlsə də parol və OTP qurmadan daxil ola bilmir. `client_id=nebula-web` → işdən sonra "Tətbiqə qayıt" linki Nebula-ya aparır (redirect URI əlavə etmək lazım deyil) | `emailVerified: true` yaradılışda: email-ə nəzarət sübut olunmadan "təsdiqlənib" yazılardı; adı admin yazsa: səhv yazılış şəxsin profilində qalardı; ilkin parolu Nebula-nın yaratması: parol iki sistemdən keçərdi |
| Link müddəti **72 saat** (realm-ın admin action standartı 12 saatdır) | Həftə sonu göndərilən dəvət bazar ertəsi də işləsin; dəvətin 7 günündən qısadır. Vaxtı keçsə admin "Hesab məktubunu yenidən göndər" basır | 7 gün: uzunömürlü parol linki daha böyük riskdir |
| Eyni prosesdə **eyni email** üçün hesab əməliyyatları ardıcıldır: email üzrə kilid (kiçik hərflə), gözləmə kontekstə tabedir — müddət bitəndə `idp_unavailable` | İki admin eyni anda təkrar basanda iki istifadəçi yaranmasın; asılı qalmış Keycloak sorğusu digər ünvanları və ya müddəti bitmiş sorğuları növbədə saxlamasın (review L1). Başqa replika və ya konsol eyni anda yaratsa, Keycloak `409` verir və nəticə "mövcud" olur | Proses üzrə tək mutex (əvvəlki): 4 ardıcıl sorğu müddətində hamını bloklayır, kontekstə baxmır. Paylanmış kilid: bir VPS üçün artıqdır |
| **SMTP qurulmayıbsa**: Nebula realm SMTP-sini oxuya bilmir (`view-realm` rolu qəsdən verilmir), ona görə xətanı `execute-actions-email` cavabından tanıyır. İstifadəçi yaranıb qalır (parolsuz, heç kim daxil ola bilmir — zərərsizdir), status `email_failed`, kod `idp_email_failed`, mesaj: *"Hesab yaradıldı, amma Keycloak parol məktubunu göndərə bilmədi. Realm SMTP-sini qurun (Realm settings → Email → Test connection), sonra «Hesab məktubunu yenidən göndər» basın."* UI həmin dəvətin yanında düyməni göstərir | Admin nə baş verdiyini və necə düzəldəcəyini görür; bərpa bir klikdir, yetim/ikinci hesab yaranmır. Runbook SMTP-ni funksiyanı yandırmazdan **əvvəl** qurmağı tələb edir | Uğursuzluqda istifadəçini silmək: `manage-users` ilə mümkündür, amma Nebula-nın Keycloak-da silmə yolu olmasın; təkrar cəhd onsuz da işləyir |
| Digər xətalar təmizlənir: Keycloak əlçatan deyil → `idp_unavailable`, `401/403` (səhv sirr və ya rol çatışmır) → `idp_unauthorized` (operatora "sirr/rolları yoxlayın"), `409` username toqquşması → `idp_conflict` (hesab dəyişdirilmir). Keycloak-ın xam cavabı, URL və IP-lər admin-ə və event-ə getmir; server loguna yalnız status kodu | ADR-0038 ilə eyni prinsip | — |
| **Vahid status (review M1)**: admin-ə, dəvət siyahısına və audit-ə hesabın əvvəldən olub-olmadığı **görünmür**: hər iki hal `account_ensured`-dir (miqrasiya 00060 köhnə `existing`/`email_sent` sətirlərini çevirir). Qalan statuslar: `email_failed` (Nebula-nın hesabı var, link getmədi), `failed` (hesab yaranmadı). Dəqiq nəticə (`existing`/`email_sent`, `created`) yalnız **operator logunda** (`keycloak account attempt`, email-siz, workspace və dəvət ID ilə) və Keycloak admin events-dədir. **Audit**: `invitation.account_provisioned` hadisəsi (hər cəhd üçün bir): `email`, `outcome` (vahid status), xəta halında `code`. Token, sirr, link, Keycloak cavabı **heç vaxt** | Workspace audit log-u həmin workspace-in adminlərinə görünür və webhook-lara gedir: `existing` orada qalsaydı, sahibi olduğu workspace-də istənilən ünvanı yoxlayan şəxs üçün oracle olardı. Kim kimə hesab təmin etdi görünür; webhook-lara gedən hadisədə sir yoxdur (test bütün `events`-i yoxlayır). Keycloak tərəfində admin events (`adminEventsEnabled`, prod şablonunda açıqdır) eyni əməliyyatı service account adı ilə yazır | — |
| UI: Ayarlar → Üzvlər → dəvət formasında **"Hesabı yoxdursa, giriş hesabı yarat"** seçimi (funksiya açıq olanda görünür, standart seçilib); gözləyən dəvətlərdə hesab statusu nişanı və uğursuzluqda "Hesab məktubunu yenidən göndər". 4 dil | ADR-0025 | — |

## Axın

```
admin ──POST /invitations {create_account:true}──► Nebula
  Nebula: dəvət + outbox məktubu (tranzaksiya)  ─► commit
  Nebula ──client_credentials──► Keycloak /realms/nebula/…/token
  Nebula ──GET /admin/realms/nebula/users?email=…&exact=true──►
     ├─ var, Nebula-nın deyil / credential var → heç nə dəyişmir        ┐
     ├─ var, nebula_provisioned, credential yox → ID yazılır → email ┤ admin-ə: account_ensured
     └─ yoxdur    → POST /users (+nebula_provisioned) → ID dəvətə yazılır ┘
                    → PUT /users/{id}/execute-actions-email
                         ├─ 204 → email_sent
                         └─ xəta → email_failed (SMTP) → admin düzəldir → POST …/account
yeni işçi: Keycloak məktubu → email təsdiqi + OTP + parol → Nebula dəvət linki → giriş (parol + OTP) → ad/soyad → "Qəbul et"
```

## Nəticələr

- Yoxlama: unit (saxta Keycloak: atribut, uğursuz qeyd və 201-dən əvvəl timeout sonrası təkrar, email kilidi və onun
  konteksti, eyni anda 8 cəhd → bir hesab), inteqrasiya (qonaq/üzv/admin, opt-in olmayan workspace, workspace-lər arası
  giriş, vahid status və audit, timeout sonrası təkrar, ləğvdən sonra yenidən dəvət, SMTP-siz, üç limit və token qaytarılması),
  real Keycloak 26.8.2 ilə (yeni user profile ilə realm importu, atributla tanınma daxil)
  `go test ./internal/kcadmin -run Live` (`NEBULA_TEST_KEYCLOAK_URL`) və brauzerdə tam axın (`e2e/invite-account.spec.ts`). Prod
  şablonu ilə (ictimai `KC_HOSTNAME`, ayrıca `KC_HOSTNAME_ADMIN`, daxili `http`) admin API və SMTP-siz `500 → idp_email_failed` də yoxlanılıb.

- Yeni işçi iki məktub alır: Keycloak-dan parol/OTP linki və Nebula-dan dəvət linki (ADR-0016). Hər ikisi lazımdır; dəvət
  hələ də yalnız təsdiqlənmiş email ilə qəbul olunur.
- `nebula-provisioner` sirri realm-dakı bütün istifadəçiləri **görür** (`view-users`), amma 2026-12-08-dən yalnız
  `nebula-provisioned` qrupunun üzvlərini **idarə edir** (aşağıdakı yeniləmə). Qoruma: sirr yalnız faylda, admin API yalnız
  daxili şəbəkədən, Keycloak admin events açıq, rotasiya runbook-da. Nebula kodu yalnız axtarış, yaratma və action email çağırır.
- `master` realm-a toxunulmur; Nebula-nın master-də client-i və ya istifadəçisi yoxdur.
- Mövcud production realm şablondan yenidən import olunmur — client və SMTP runbook ilə (§3) əl ilə əlavə edilir.
- Rate limit-lər və email kilidi replika başınadır (bir VPS-də kifayətdir).
- **Dəvətin ləğvi Keycloak hesabını silmir** (review L3). Nebula-nın silmə yolu qəsdən yoxdur. Parolsuz hesab zərərsizdir
  (heç kim daxil ola bilmir); 72 saatlıq link isə ləğvdən sonra da işləyir — şəxs parol qura bilər, amma Nebula dəvəti
  olmadan workspace-ə düşmür. Hesabı tamamilə götürmək lazımdırsa operator onu admin konsolda silir və ya söndürür.
  Eyni ünvana yenidən dəvətdə Nebula atributdan hesabı tanıyır və (hələ credential yoxdursa) linki yenidən göndərir.
- **`manage-users` bütün realm-a şamil olurdu** (review L4) — 2026-12-08 yeniləməsi ilə həll olunub: rol götürülüb,
  idarəetmə hüququ yalnız `nebula-provisioned` qrupu üzrədir. Dev realm (`deploy/keycloak`) sadəlik üçün hələ də rol
  əsaslıdır (`manage-users`); production-da `scripts/keycloak-provisioner.sh` minimal hüququ qurur.
- Qalıq oracle-lar (qəbul edilib, limitlə məhdud): SMTP qırıq olanda yeni hesab `email_failed`, mövcud isə `account_ensured`
  alır (admin SMTP xətasını görməlidir); `idp_conflict` başqa hesabın həmin username-i tutduğunu göstərir; cavab müddəti
  yaratmada bir neçə sorğu uzundur. Hamısı yalnız opt-in workspace-in adminlərinə və saatda 10 cəhdə qədər açıqdır.
- Siyahıda olub mövcud olmayan slug-ı istənilən istifadəçi workspace kimi yarada bilər, silinmiş workspace-in slug-ı da
  yenidən boşalır: operator yalnız mövcud workspace-ləri yazır və silinəndə slug-ı çıxarır (runbook; startda `WARN`).

## Açıq suallar

- FGAP v2 icazəsini realm şablonunun özünə (import) daxil etmək — indi skriptlə qurulur; `admin-permissions` client-inin
  authz ayarlarının importu Keycloak versiyaları arasında sabit olmayana qədər skript daha etibarlıdır.
- `view-users` də realm-ın hamısına şamil olur (email ilə axtarış üçün lazımdır): sirr sızsa istifadəçi siyahısı (ad, email)
  oxuna bilər, dəyişdirilə bilməz.
- Rate limit və kilidi bir neçə replika üçün paylaşılan (DB/Redis) etmək — yalnız Nebula bir neçə replikada işləyəndə.
- Dəvəti ləğv edəndə Nebula-nın yaratdığı, hələ credential-ı olmayan hesabı söndürmək (silmə yox): linkin ləğvdən sonra
  işləməsini bağlayar, amma Nebula-ya hesabı dəyişmə yolu açar.
- Nebula-da Keycloak məktubu yerinə öz məktubunu göndərmək (bir məktub): action token-i Nebula yarada bilmir, ona görə
  Keycloak-ın ExtensionPoint-i və ya tək məktub şablonu lazımdır.
- SSO/xarici IdP (Google/Microsoft) olan müştərilər üçün hesab yaratmaq əvəzinə IdP linki göndərmək.

## Yeniləmə 2026-12-08: fine-grained admin permissions v2

**Qərar:** `nebula-provisioner`-dən `manage-users` götürülür. Service account-da yalnız `view-users` qalır; idarəetmə
Keycloak FGAP v2 (`adminPermissionsEnabled`) ilə **`nebula-provisioned` qrupuna** bağlanır: `Groups` resurs tipində həmin
qrup üçün `view-members`, `manage-members`, `manage-membership` scope-ları, siyasət — yalnız bu client. Nebula hesabı
yaradılış sorğusunun özündə (`"groups": ["/nebula-provisioned"]`) qrupa salır.

**Yoxlanıb** (Keycloak 26.8.2, ayrıca test realm-da, real HTTP çağırışları):

| Əməliyyat | Nəticə |
|---|---|
| Email ilə axtarış (istənilən hesab) | 200 |
| Hesab yaratma qrupla (atribut + required actions ilə, Nebula-nın sorğusu) | 201 |
| Hesab yaratma qrupsuz | 403 |
| Qrup üzvünə `execute-actions-email` | icazə var (SMTP-siz realm-da 500 — icazə yoxlamasından keçir) |
| Qrupdan kənar hesaba: `execute-actions-email`, `reset-password`, söndürmə, qrupa salma | 403 |

`manage-membership` olmadan qrupla yaratma da 403 verir; qrupdan kənar hesabı qrupa salmaq isə onunla da 403-dür
(istifadəçi tərəfində `manage-group-membership` lazımdır, verilmir) — yəni client başqasını öz qrupuna çəkib ələ keçirə bilmir.

**Nəticələr:**
- Sirr sızsa: realm istifadəçi siyahısı oxuna bilər; yalnız Nebula-nın yaratdığı hesablara parol linki göndərilə bilər.
  Adminlər və əl ilə yaradılmış digər hesablar toxunulmazdır.
- Qrup realm-da olmalıdır, yoxsa hesab yaratma uğursuz olur (`idp_error`). Şablonlarda var; mövcud realm üçün skript yaradır.
- Bu dəyişiklikdən əvvəl yaradılmış Nebula hesabları qrupa skriptlə salınır (atribut `nebula_provisioned=true` ilə tapılır).
- Quraşdırma artıq əl ilə konsolda deyil: `deploy/production/scripts/keycloak-provisioner.sh` (müvəqqəti master service
  account, sonda silinir; idempotent; `--rotate` sirri yeniləyir).

