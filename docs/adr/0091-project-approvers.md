# ADR-0091: Layihənin öz təsdiqləyiciləri

- Status: Qəbul edilib
- Tarix: 2026-12-08
- Əsas: [ADR-0026](0026-four-eyes-approvals.md) (dörd göz təsdiqi), [ADR-0034](0034-approval-inbox-reapproval-deadlines.md) (yenidən təsdiq), [ADR-0042](0042-approval-delegation.md) (səlahiyyət ötürmə)

## Kontekst

Təsdiq qaydası workflow-un statusuna bağlıdır: hansı statusa keçid təsdiq istəyir, neçə təsdiq lazımdır, kim
təsdiqləyir. Workflow isə tapşırıq tipi vasitəsilə bir neçə layihədə ortaqdır. Məsələn, "Əsas" workflow-u dörd
layihədə işlənir. Nəticədə təsdiqləyici bütün bu layihələr üçün eyni olur. İstifadəçi hər layihədə təsdiqləyicini
ayrıca seçmək istəyir: SMM postunu bir nəfər, maliyyə tapşırığını başqası təsdiqləsin.

## Qərar

1. **Qayda workflow-da qalır, layihə yalnız "kim"-i dəyişir.** Yeni `project_approvers` cədvəlində hər
   (layihə, status) üçün `approver_roles` və `approver_user_ids` saxlanılır. Təsdiq sayı, yenidən təsdiq və son tarix
   workflow-un qaydasından gəlir.
2. **Sorğu açılanda əvəzləmə tətbiq olunur.** `projectPolicyOf` workflow qaydasını oxuyur. Layihənin öz
   təsdiqləyiciləri varsa, onları qaydanın təsdiqləyicilərinin yerinə qoyur. Sorğu bu nəticəni snapshot kimi saxlayır
   (ADR-0026), ona görə qərar vermə, gələnlər qutusu, səlahiyyət ötürmə və chat kartları əlavə dəyişiklik olmadan
   layihənin təsdiqləyicilərinə uyğun işləyir. Yenidən təsdiq (ADR-0034) eyni funksiyadan istifadə edir.
3. **Yoxlamalar:**
   - status workflow-da təsdiq qaydası olan status olmalıdır;
   - ən azı bir rol və ya şəxs göstərilməlidir, qonaq rolu qəbul olunmur;
   - hər şəxs iş sahəsinin üzvü olmalı (qonaq yox) və layihəni görə bilməlidir (gizli layihədə layihə üzvü və ya admin);
   - rol göstərilməyibsə, şəxslərin sayı workflow-un tələb etdiyi təsdiq sayından az ola bilməz.
4. **Sonradan uyğunsuzluq.** Workflow-un təsdiq sayı sonradan layihədəki şəxslərin sayından çox edilsə, sorğu
   açılmır və `409 project_approvers_too_few` qaytarılır. Səssizcə workflow-un təsdiqləyicilərinə qayıtmırıq:
   bu, layihənin seçimini gizlicə pozardı.
5. **API və hüquqlar:**
   - `GET /projects/{key}/approvers`: layihəni görən hər kəs oxuya bilər;
   - `PUT /projects/{key}/approvers/{statusID}`, `DELETE ...`: yalnız admin.
   - Audit hadisələri: `project.approvers_set`, `project.approvers_cleared`.
6. **UI:** layihə ayarlarında "Təsdiqləyicilər" bölməsi. Hər təsdiq qaydası üçün workflow-un təsdiqləyiciləri,
   şəxslərin (layihəni görən üzvlər) və rolların seçimi, həmçinin "Workflow-dakı kimi et" düyməsi var.

## Nəticələr

- Açıq sorğular dəyişmir. Yeni təsdiqləyicilər yalnız sonra açılan sorğulara aiddir.
- Workflow-lar layihəyə bağlı olmadığı üçün API iş sahəsindəki bütün təsdiq qaydalarını qaytarır. Hər qaydada
  `in_use` bayrağı olur. Bayraq bu hallarda doğrudur: layihədə həmin workflow-un silinməmiş elementi var,
  layihənin standart tipi o workflow-dadır, və ya layihənin bu status üçün öz seçimi var. UI bu qaydaları yuxarıda
  göstərir. Qalanları "Digər workflow-lar" altında yığılı qalır və admin onları əvvəlcədən qura bilər.
  Səbəb: v0.4.50-də REY ayarlarında SMM qaydası görünürdü.
- Workflow-dan təsdiq qaydası silinsə, layihənin seçimi qalır, amma istifadə olunmur. Qayda yenidən qoyulanda
  seçim yenə tətbiq olunur. Status silinsə, seçim də silinir.
- Geri qaytarmaq: miqrasiya 00062, köhnə image cədvəli oxumur (deploy README-dəki cədvələ bax).

## Yeniləmə 2026-12-09: qayda silinəndə layihə seçimi də silinir, qonaqlar siyahını görmür

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Workflow-dan təsdiq qaydası silinəndə həmin statusun bütün layihə seçimləri eyni tranzaksiyada silinir. Hər layihə üçün `project.approvers_cleared` hadisəsi yazılır (`reason: approval_policy.deleted`). Bu, yuxarıdakı "seçim qalır və qayda qayıdanda yenə tətbiq olunur" davranışını əvəz edir | Köhnə seçim admin görmədən geri qayıdırdı. Yeni qayda başqa minimum, başqa məqsəd ilə qoyula bilər, köhnə şəxslər isə səssizcə təsdiqləyici olurdu | Seçimi saxlayıb UI-da göstərmək: qayda olmadan seçim heç nə demir, qayıdış yenə səssiz olardı |
| `GET /projects/{key}/approvers` üçün ən azı `member` rolu lazımdır. Qonaq `403` alır | Siyahı iş sahəsindəki bütün təsdiq qaydalarını və təsdiqləyicilərin id-lərini göstərir. Qonaq təsdiqləyici ola bilmir, siyahıya ehtiyacı yoxdur. UI bölməsi onsuz da yalnız adminlərin layihə ayarlarındadır | — |
