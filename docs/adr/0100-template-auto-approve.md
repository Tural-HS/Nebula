# ADR-0100: Şablon səviyyəsində avtomatik təsdiq

- Status: Qəbul edilib
- Tarix: 2026-12-10
- Miqrasiya: `00068_document_template_auto_approve.sql`
- Əsas: [ADR-0092](0092-document-templates.md) (sənəd şablonları, imza təsdiqin arxasında durur),
  [ADR-0097](0097-auto-issue-documents.md) (qayda ilə avtomatik təsdiq)

## Kontekst

ADR-0097-də avtomatik təsdiqi qayda (`issue_document` + `approve`) verir. Əl ilə ("Etibarnamə yarat") və ya
"Növbəti dövr üçün yenilə" ilə buraxılan sənəd isə "Hazırlanır"-da qalır və Elmarın təsdiqini gözləyir. İstifadəçi
qərarı (2026-12-10): etibarnamələr **hazır, təsdiqlənmiş formada** çıxsın, təsdiq gözləməsin.

Təsdiqi tam ləğv etmək (imzalı status üçün təsdiq siyasətini silmək) seçilmədi: o zaman direktorun imzası ilə çıxan
sənədin arxasında heç bir məsuliyyət qeydi qalmır və layihəyə yaza bilən hər kəs imzalı sənəd çıxara bilər.

## Qərar

1. Şablona `auto_approve` ayarı əlavə olunur (default `false`). Yalnız imzalı statusu olan şablonda açıla bilər.
2. Ayarı açan admin `auto_approved_by` kimi yazılır; klient başqasının adını verə bilməz (naməlum sahə → 400).
   Ayar açıq qaldıqca şablonun başqa redaktələri adminı dəyişmir; söndürüləndə silinir.
3. Bu şablondan buraxılan **hər** sənəd — əl ilə, yeniləmə ilə, ya da `approve`-suz qayda ilə — buraxıldığı
   tranzaksiyada həmin adminin adına təsdiq sorğusu açıb dərhal təsdiqlənir (ADR-0097-dəki eyni yol). Audit:
   `approval.applied` hadisəsində `auto.template_id`.
4. Admin artıq admin deyilsə, imzalı statusun təsdiq siyasəti silinibsə və ya keçid yoxdursa, sənəd əvvəlki kimi
   insan təsdiqini gözləyir.

## Nəticələr

- Etibarnamə yaradılan kimi "Təsdiqləndi"-dədir; imzalı DOCX/PDF dərhal yüklənir.
- Məsuliyyət izi qalır: hər sənəddə kimin adına təsdiqləndiyi görünür, ayarı söndürmək bir PATCH-dir.
- Ayarı FinTez-də Elmar özü açmalıdır ki, təsdiq onun adına yazılsın.
