# ADR-0090: Üzvlər seçim sahəsinə yeni seçim əlavə edə bilər

- Status: Qəbul edilib
- Tarix: 2026-12-08
- Əsas: [ADR-0002](0002-auth-and-api-conventions.md) (rollar), [ADR-0030](0030-formula-fields.md) (sahə tərifinin dəyişməsinin ardıcıllığı)

## Kontekst

Seçim sahələrinin (`select`, `multi_select`) variantlarını indiyə qədər yalnız admin dəyişə bilirdi, o da
Ayarlar → Sahələr səhifəsindən. SMM-də "Platforma" kimi sahələrin siyahısı tez-tez böyüyür (məs. yeni sosial şəbəkə).
Postu hazırlayan əməkdaş üzvdür, admin deyil. Hər yeni variant üçün admini gözləmək işi dayandırır.

Bütün üzvlərə bütün sahələrdə icazə vermək də olmaz. Filial və sığorta şirkəti kimi siyahılar hesabatlarda və
qaydalarda istifadə olunur. Onlara təsadüfi və ya təkrar variant düşməsi hesabatları pozar.

## Qərar

1. **Sahə üzrə bayraq.** Sahənin `options.member_choices` (bool, susmaya görə `false`) parametri var. Onu yalnız admin
   açıb-bağlaya bilər (`PATCH /fields/{key}`, həmçinin yaradılarkən). Yalnız seçim sahələrində qəbul olunur, başqa
   sahə növündə 422 qaytarır. Dəyişiklik `field.updated` audit hadisəsinə düşür.
2. **Yeni endpoint:** `POST /workspaces/{ws}/fields/{key}/choices`, gövdəsi `{"label": "..."}`.
   - Bayraq açıqdırsa, üzv (member) və ondan yuxarı rollar əlavə edə bilər. Admin bayraqdan asılı olmayaraq əlavə edir.
     Qonaq (guest) və iş sahəsinin üzvü olmayanlar edə bilmir.
   - Eyni ad artıq varsa (böyük-kiçik hərf fərqi nəzərə alınmır, boşluqlar kəsilir), yeni variant yaranmır və mövcud
     variant `200` ilə qaytarılır. Ad təzə variantdırsa, cavab `201` olur. Bu, ikiqat göndərmənin və iki nəfərin eyni
     sözü yazmasının dublikat yaratmasının qarşısını alır.
   - Ad arxivlənmiş varianta uyğun gəlirsə, cavab `409 choice_archived` olur. Arxivlənmiş variantı səssizcə yenidən
     açmırıq: onu admin arxivləyib və bərpanı da admin etməlidir.
   - Cavabda yeni variant və sahənin tam tərifi qaytarılır. Brauzer keşi əlavə sorğu olmadan yenilənir.
   - Hər əlavə `field.choice_added` audit hadisəsi yaradır: kim, hansı sahəyə, hansı ad.
3. **Yalnız əlavə etmək.** Üzv variantı silə, adını və rəngini dəyişə, arxivləyə bilməz. Bunlar admin işi olaraq
   Ayarlar → Sahələr-də qalır.
4. **İnterfeys.** Tapşırıq pəncərəsində icazə olan seçim sahələrinin altında "+ Yeni seçim" düyməsi görünür. Ad yazılıb
   Enter basılanda variant əlavə olunur və həmin tapşırıqda dərhal seçilir. Ayarlar → Sahələr-də hər seçim sahəsinin
   altında "Üzvlər tapşırığı redaktə edərkən yeni seçim əlavə edə bilsin" qutusu var.

## Nəticələr

- Sahələr iş sahəsi səviyyəsindədir. Bayraq açıq olan sahəyə istənilən üzv variant əlavə edə bilər, o cümlədən sahəni
  heç bir layihədə görməyən üzv. Bu, qəsdən sadə saxlanıb: bayraq yalnız siyahısı sərbəst böyüməli olan sahələrdə
  açılmalıdır, risk də audit izi ilə nəzarətdə saxlanılır.
- Admin Ayarlar səhifəsində variant siyahısını saxlayanda bütün siyahını göndərir. Əgər eyni vaxtda üzv yeni variant
  əlavə edibsə, adminin saxlaması "variant silinə bilməz" xətası ilə rədd olunur. Səhifəni yeniləmək kifayətdir,
  heç bir məlumat itmir.
- Cədvəlin daxili hüceyrə redaktorunda (sətir içində seçim) "+ Yeni seçim" hələ yoxdur. Variant tapşırıq
  pəncərəsindən əlavə olunur, sonra cədvəldə də seçilə bilər.
- Geri qaytarmaq: miqrasiya yoxdur. Bayrağı söndürmək kifayətdir, əlavə olunmuş variantlar qalır və admin onları
  arxivləyə bilər.
