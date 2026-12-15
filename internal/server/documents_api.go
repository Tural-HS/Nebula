package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/blobstore"
	"github.com/Tural-HS/Nebula/internal/doctemplate"
	"github.com/Tural-HS/Nebula/internal/pdfconv"
	"github.com/Tural-HS/Nebula/internal/ratelimit"
	"github.com/Tural-HS/Nebula/internal/store"
)

// Document templates and issued documents (ADR-0092).

const docxContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"

// documentTemplateRoutes: workspace admins manage templates.
func (a *api) documentTemplateRoutes(r chi.Router) {
	admin := r.With(requireRole(store.RoleAdmin))
	admin.Get("/document-templates", a.listDocumentTemplates)
	admin.Post("/document-templates", a.createDocumentTemplate)
	admin.Patch("/document-templates/{templateID}", a.updateDocumentTemplate)
	admin.Put("/document-templates/{templateID}/file", a.replaceDocumentTemplateFile)
	admin.Get("/document-templates/{templateID}/file", a.downloadDocumentTemplate)
	admin.Post("/document-templates/{templateID}/archive", a.archiveDocumentTemplate(true))
	admin.Post("/document-templates/{templateID}/restore", a.archiveDocumentTemplate(false))
}

// documentRoutes: an item's documents panel, issuing, rendering, renewal.
func (a *api) documentRoutes(r chi.Router) {
	member := r.With(requireRole(store.RoleMember))
	r.Get("/items/{number}/documents", a.documentInfo)
	r.Get("/document-holders", a.documentHolders)
	member.Post("/items/{number}/documents", a.issueDocument)
	member.Post("/items/{number}/documents/render", a.renderDocument)
	member.Get("/items/{number}/documents/preview", a.previewDocument)
	member.Get("/items/{number}/letter/sheet", a.letterSheet)
	member.Post("/items/{number}/documents/renew", a.renewDocument)
	// Letters (ADR-0111).
	r.Get("/letter-blanks", a.letterBlanks)
	member.Post("/letters", a.createLetter)
}

// letterBlanks lists the project's letterheads, for its "create" button.
func (a *api) letterBlanks(w http.ResponseWriter, r *http.Request) {
	blanks, err := a.store.LetterBlanks(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blanks": blanks, "pdf_enabled": a.pdf != nil})
}

// createLetter creates an empty letter from the project's letterhead: an
// item with the next register number. Its text is written in its
// description and exported through the documents routes.
func (a *api) createLetter(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TemplateID uuid.UUID `json:"template_id"`
		Title      string    `json:"title"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	ws, proj := workspaceFrom(r), projectFrom(r)
	item, err := a.store.CreateLetter(r.Context(), store.CreateLetterParams{
		WorkspaceID: ws.ID, ProjectID: proj.ID, ActorID: principal(r).UserID, TemplateID: body.TemplateID, Title: body.Title,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/workspaces/%s/projects/%s/items/%d", ws.Slug, proj.Key, item.Number))
	writeJSON(w, http.StatusCreated, item)
}

func isDocumentTransfer(r *http.Request) bool {
	p := r.URL.Path
	switch r.Method {
	case http.MethodPost:
		return strings.HasSuffix(p, "/document-templates")
	case http.MethodPut, http.MethodGet, http.MethodHead:
		return strings.Contains(p, "/document-templates/") && strings.HasSuffix(p, "/file")
	}
	return false
}

func templateIDParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "templateID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
		return uuid.Nil, false
	}
	return id, true
}

func (a *api) listDocumentTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListDocumentTemplates(r.Context(), workspaceFrom(r).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": nonNil(list)})
}

// templateUpload reads a multipart body with a "file" part (the .docx) and,
// when wantConfig, a "config" part (JSON settings).
type templateUpload struct {
	name   string
	body   []byte
	parsed *doctemplate.Template
	config *store.DocumentTemplateInput
}

func (a *api) readTemplateUpload(w http.ResponseWriter, r *http.Request, wantConfig bool) (*templateUpload, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send the template as multipart/form-data")
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, doctemplate.MaxTemplateBytes+multipartOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid multipart body")
		return nil, false
	}
	up := &templateUpload{}
	for parts := 0; ; parts++ {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || parts >= 3 {
			a.uploadError(w, err, doctemplate.MaxTemplateBytes)
			return nil, false
		}
		switch {
		case part.FormName() == "config" && wantConfig && up.config == nil:
			var in store.DocumentTemplateInput
			dec := json.NewDecoder(io.LimitReader(part, 64<<10))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "bad_request", "config must be a JSON object of template settings")
				return nil, false
			}
			up.config = &in
		case part.FormName() == "file" && up.body == nil:
			body, err := io.ReadAll(io.LimitReader(part, doctemplate.MaxTemplateBytes+1))
			if err != nil {
				a.uploadError(w, err, doctemplate.MaxTemplateBytes)
				return nil, false
			}
			if len(body) > doctemplate.MaxTemplateBytes {
				writeError(w, http.StatusRequestEntityTooLarge, "file_too_large",
					fmt.Sprintf("the template exceeds %d MiB", doctemplate.MaxTemplateBytes>>20))
				return nil, false
			}
			up.body, up.name = body, attachmentFileName(part.FileName())
		default:
			writeError(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("unexpected form field %q", part.FormName()))
			return nil, false
		}
	}
	if up.body == nil || (wantConfig && up.config == nil) {
		writeError(w, http.StatusBadRequest, "bad_request", "send the file (and config) fields")
		return nil, false
	}
	if !strings.HasSuffix(strings.ToLower(up.name), ".docx") {
		a.fail(w, r, &store.ValidationError{Field: "file", Message: "must be a Word document (.docx)"})
		return nil, false
	}
	if up.parsed, err = doctemplate.Parse(up.body); err != nil {
		var te *doctemplate.Error
		if errors.As(err, &te) {
			a.fail(w, r, &store.ValidationError{Field: "file", Message: te.Message})
			return nil, false
		}
		a.fail(w, r, err)
		return nil, false
	}
	return up, true
}

// storeBlob writes bytes the server made (a template, a rendered document)
// to the blob store under a reserved key.
func (a *api) storeBlob(ctx context.Context, body []byte) (key string, sum []byte, err error) {
	key = blobstore.NewKey()
	if err := a.store.ReserveBlobKey(ctx, key); err != nil {
		return "", nil, err
	}
	f, err := a.attach.Blobs.CreateTemp()
	if err != nil {
		_ = a.store.CancelBlobKey(context.WithoutCancel(ctx), key)
		return "", nil, err
	}
	h := sha256.Sum256(body)
	if _, err := f.Write(body); err != nil {
		blobstore.Discard(f)
		_ = a.store.CancelBlobKey(context.WithoutCancel(ctx), key)
		return "", nil, err
	}
	if err := a.attach.Blobs.Commit(ctx, key, f, int64(len(body)), h[:]); err != nil {
		_ = a.store.ReleaseBlobKey(context.WithoutCancel(ctx), key)
		return "", nil, fmt.Errorf("store blob (%s): %w", a.attach.Blobs.Name(), err)
	}
	return key, h[:], nil
}

// dropBlob removes a blob no row took; the worker purges it if this fails.
func (a *api) dropBlob(ctx context.Context, key string) {
	cleanup := context.WithoutCancel(ctx)
	_ = a.attach.Blobs.Delete(cleanup, key)
	_ = a.store.ReleaseBlobKey(cleanup, key)
}

func (a *api) storeTemplate(ctx context.Context, up *templateUpload) (store.DocumentTemplateFile, error) {
	key, sum, err := a.storeBlob(ctx, up.body)
	if err != nil {
		return store.DocumentTemplateFile{}, err
	}
	return store.DocumentTemplateFile{Name: up.name, StorageKey: key, Size: int64(len(up.body)), SHA256: sum,
		Placeholders: up.parsed.Placeholders(), Signatures: up.parsed.Signatures()}, nil
}

func (a *api) createDocumentTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) {
		return
	}
	ctx, cancel := a.transferContext(w, r)
	defer cancel()
	up, ok := a.readTemplateUpload(w, r, true)
	if !ok {
		return
	}
	f, err := a.storeTemplate(ctx, up)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.store.CreateDocumentTemplate(ctx, workspaceFrom(r).ID, principal(r).UserID, *up.config, f)
	if err != nil {
		a.dropBlob(ctx, f.StorageKey)
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *api) replaceDocumentTemplateFile(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) {
		return
	}
	id, ok := templateIDParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := a.transferContext(w, r)
	defer cancel()
	up, ok := a.readTemplateUpload(w, r, false)
	if !ok {
		return
	}
	f, err := a.storeTemplate(ctx, up)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.store.ReplaceDocumentTemplateFile(ctx, workspaceFrom(r).ID, principal(r).UserID, id, f)
	if err != nil {
		a.dropBlob(ctx, f.StorageKey)
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *api) updateDocumentTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := templateIDParam(w, r)
	if !ok {
		return
	}
	var in store.DocumentTemplateInput
	if !a.decode(w, r, &in) {
		return
	}
	t, err := a.store.UpdateDocumentTemplate(r.Context(), workspaceFrom(r).ID, principal(r).UserID, id, in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *api) archiveDocumentTemplate(archived bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := templateIDParam(w, r)
		if !ok {
			return
		}
		t, err := a.store.SetDocumentTemplateArchived(r.Context(), workspaceFrom(r).ID, principal(r).UserID, id, archived)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
	}
}

// downloadDocumentTemplate serves the stored .docx to admins: it holds the
// signature images, so it is never offered to members.
func (a *api) downloadDocumentTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) {
		return
	}
	id, ok := templateIDParam(w, r)
	if !ok {
		return
	}
	ctx, cancel := a.transferContext(w, r)
	defer cancel()
	t, err := a.store.GetDocumentTemplate(ctx, workspaceFrom(r).ID, id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	body, err := a.readBlob(ctx, t.StorageKey())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// The file carries the signature images: every copy taken is audited,
	// before it is served (no record, no file).
	if err := a.store.RecordDocumentTemplateDownload(ctx, workspaceFrom(r).ID, principal(r).UserID, t); err != nil {
		a.fail(w, r, err)
		return
	}
	writeDownload(w, r, t.FileName, t.SHA256, body)
}

func writeDownload(w http.ResponseWriter, r *http.Request, name, etag string, body []byte) {
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", contentDisposition("attachment", name))
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "private, no-store")
	h.Set("ETag", `"`+etag+`"`)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		// A download, never a page: octet-stream, attachment, nosniff, sandbox CSP.
		_, _ = io.Copy(w, bytes.NewReader(body))
	}
}

func (a *api) readBlob(ctx context.Context, key string) ([]byte, error) {
	rc, err := a.attach.Blobs.Open(ctx, key)
	if errors.Is(err, blobstore.ErrNotFound) {
		return nil, fmt.Errorf("template blob %s missing: %w", key[:8], err)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, doctemplate.MaxTemplateBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > doctemplate.MaxTemplateBytes {
		return nil, errors.New("template blob larger than the template limit")
	}
	return body, nil
}

// ---------------------------------------------------------------------------
// Items
// ---------------------------------------------------------------------------

func (a *api) documentInfo(w http.ResponseWriter, r *http.Request) {
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	info, err := a.store.DocumentInfo(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n, viewer(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	info.PDFEnabled = a.pdf != nil
	writeJSON(w, http.StatusOK, info)
}

// documentHolders: the holder types (drivers) a new item of the project can
// be created with, so the create form asks for them (ADR-0099).
func (a *api) documentHolders(w http.ResponseWriter, r *http.Request) {
	types, err := a.store.DocumentHolderTypes(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, viewer(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"holder_types": types})
}

// newPreviewLimiter: a preview converts a document (about a second of
// LibreOffice); 30 a minute per person, bursts of 20 while paging records.
func newPreviewLimiter() *ratelimit.Limiter { return ratelimit.New(0.5, 20) }

func (a *api) documentRateLimited(w http.ResponseWriter, r *http.Request) bool {
	if ok, wait := a.uploadLimiter.Allow(principal(r).UserID.String()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()+0.999))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many documents; try again shortly")
		return true
	}
	return false
}

// issuedResponse is an issued (or renewed) document item and its draft.
type issuedResponse struct {
	Item       store.Item        `json:"item"`
	Draft      *store.Attachment `json:"draft"`
	DraftError *renderError      `json:"draft_error"`
}

type renderError struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Missing []string `json:"missing,omitempty"`
}

// status: a converter outage is the server's (503), the rest the person's.
func (e *renderError) status() int {
	if e.Code == "pdf_unavailable" {
		return http.StatusServiceUnavailable
	}
	return http.StatusUnprocessableEntity
}

func (a *api) issueDocument(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) || a.documentRateLimited(w, r) {
		return
	}
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	var body struct {
		TemplateID uuid.UUID `json:"template_id"`
		Holder     *int64    `json:"holder"`
		// End: the last day chosen in the issue dialog (ADR-0134).
		End *string `json:"end"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	var end *time.Time
	if body.End != nil && *body.End != "" {
		d, err := time.Parse(time.DateOnly, *body.End)
		if err != nil {
			a.fail(w, r, &store.ValidationError{Field: "end", Message: "must be a date (YYYY-MM-DD)"})
			return
		}
		end = &d
	}
	item, err := a.store.IssueDocument(r.Context(), store.IssueDocumentParams{
		WorkspaceID: workspaceFrom(r).ID, SourceProjectID: projectFrom(r).ID, Number: n,
		TemplateID: body.TemplateID, Holder: body.Holder, End: end, Actor: viewer(r),
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, a.withDraft(r, item))
}

func (a *api) renewDocument(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) || a.documentRateLimited(w, r) {
		return
	}
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	item, err := a.store.RenewDocument(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n, viewer(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, a.withDraft(r, item))
}

// withDraft renders the draft of a new document item. The item exists
// either way; a draft that cannot be made (a value is missing) is reported
// so the person fills it in and makes the draft again.
func (a *api) withDraft(r *http.Request, item store.Item) issuedResponse {
	resp := issuedResponse{Item: item}
	att, rerr, err := a.render(r.Context(), workspaceFrom(r).ID, item.ProjectID, item.Number, principal(r).UserID, false, formatDocx)
	switch {
	case rerr != nil:
		resp.DraftError = rerr
	case err != nil:
		a.logger.ErrorContext(r.Context(), "document draft failed", "item", item.Key, "error", err)
		resp.DraftError = &renderError{Code: "internal", Message: "the draft could not be made"}
	default:
		resp.Draft = &att
	}
	return resp
}

// Rendered document formats: the filled .docx, or its PDF (ADR-0095).
const (
	formatDocx = "docx"
	formatPDF  = "pdf"
)

func (a *api) renderDocument(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) || a.documentRateLimited(w, r) {
		return
	}
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	var body struct {
		Signed bool   `json:"signed"`
		Format string `json:"format"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	format := cmp.Or(body.Format, formatDocx)
	if format != formatDocx && format != formatPDF {
		a.fail(w, r, &store.ValidationError{Field: "format", Message: "must be docx or pdf"})
		return
	}
	if format == formatPDF && a.pdf == nil {
		writeError(w, http.StatusConflict, "pdf_disabled", "PDF export is not set up on this server")
		return
	}
	att, rerr, err := a.render(r.Context(), workspaceFrom(r).ID, projectFrom(r).ID, n, principal(r).UserID, body.Signed, format)
	if rerr != nil {
		writeJSON(w, rerr.status(), map[string]any{"error": rerr})
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, att)
}

// fillDocument fills the item's template. rerr is a template problem the
// person can fix (missing values); err is anything else, including
// refusals (409 signing_not_allowed) for fail.
func (a *api) fillDocument(ctx context.Context, wsID, projectID uuid.UUID, number int64, signed bool) (store.RenderJob, []byte, *renderError, error) {
	job, err := a.store.PrepareRender(ctx, wsID, projectID, number, signed)
	if err != nil {
		return job, nil, nil, err
	}
	raw, err := a.readBlob(ctx, job.Template.StorageKey())
	if err != nil {
		return job, nil, nil, err
	}
	tpl, err := doctemplate.Parse(raw)
	if err != nil {
		return job, nil, nil, fmt.Errorf("stored template %s: %w", job.Template.ID, err)
	}
	var out []byte
	if job.Letter {
		out, err = tpl.RenderLetter(job.Value, job.Body, job.Signed)
	} else {
		out, err = tpl.Render(job.Value, signed)
	}
	var missing *doctemplate.MissingError
	if errors.As(err, &missing) {
		return job, nil, &renderError{Code: "missing_values", Missing: missing.Names,
			Message: "fill in these values first: " + strings.Join(missing.Names, ", ")}, nil
	}
	return job, out, nil, err
}

// toPDF converts a filled document. A converter failure is a renderError
// (503 for the caller), never the converter's own message.
func (a *api) toPDF(ctx context.Context, docx []byte) ([]byte, *renderError, error) {
	pdf, err := a.pdf.Convert(ctx, docx)
	if errors.Is(err, pdfconv.ErrUnavailable) {
		a.logger.WarnContext(ctx, "pdf conversion failed", "error", err)
		return nil, &renderError{Code: "pdf_unavailable", Message: "the PDF could not be made right now; try again or download the .docx"}, nil
	}
	return pdf, nil, err
}

// render fills the item's template, in the given format, and attaches the
// result.
func (a *api) render(ctx context.Context, wsID, projectID uuid.UUID, number int64, actor uuid.UUID, signed bool, format string) (store.Attachment, *renderError, error) {
	job, out, rerr, err := a.fillDocument(ctx, wsID, projectID, number, signed)
	if rerr != nil || err != nil {
		return store.Attachment{}, rerr, err
	}
	name, contentType := job.FileName(), docxContentType
	if format == formatPDF {
		if out, rerr, err = a.toPDF(ctx, out); rerr != nil || err != nil {
			return store.Attachment{}, rerr, err
		}
		name, contentType = strings.TrimSuffix(name, ".docx")+".pdf", "application/pdf"
	}
	key, sum, err := a.storeBlob(ctx, out)
	if err != nil {
		return store.Attachment{}, nil, err
	}
	att, err := a.store.AttachRendered(ctx, store.AttachRenderedParams{Job: job, Attachment: store.CreateAttachmentParams{
		WorkspaceID: wsID, ProjectID: projectID, Number: number, ActorID: actor,
		Filename: name, ContentType: contentType, Size: int64(len(out)), SHA256: sum, StorageKey: key,
		Limits: store.AttachmentLimits{WorkspaceQuotaBytes: a.attach.WorkspaceQuotaBytes, MaxPerItem: a.attach.MaxPerItem},
	}})
	if err != nil {
		a.dropBlob(ctx, key)
		var qe *store.QuotaError
		if errors.As(err, &qe) {
			return store.Attachment{}, &renderError{Code: "quota_exceeded", Message: qe.Message}, nil
		}
		return store.Attachment{}, nil, err
	}
	return att, nil, nil
}

// previewDocument shows the document as it stands, as a PDF, without
// keeping it: the signed version once the item may be signed, the draft
// before. It is shown in the item, not saved as an attachment.
func (a *api) previewDocument(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) {
		return
	}
	if a.pdf == nil {
		writeError(w, http.StatusConflict, "pdf_disabled", "PDF preview is not set up on this server")
		return
	}
	if ok, wait := a.previewLimiter.Allow(principal(r).UserID.String()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()+0.999))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many previews; try again shortly")
		return
	}
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	ctx, wsID, projectID := r.Context(), workspaceFrom(r).ID, projectFrom(r).ID
	job, out, rerr, err := a.fillDocument(ctx, wsID, projectID, n, true)
	var conflict *store.ConflictError
	if errors.As(err, &conflict) && conflict.Code == "signing_not_allowed" {
		job, out, rerr, err = a.fillDocument(ctx, wsID, projectID, n, false)
	}
	var pdf []byte
	if rerr == nil && err == nil {
		pdf, rerr, err = a.toPDF(ctx, out)
	}
	if rerr == nil && err == nil && job.Signed {
		sum := sha256.Sum256(pdf)
		err = a.store.RecordDocumentPreview(ctx, wsID, principal(r).UserID, job, hex.EncodeToString(sum[:]))
	}
	if rerr != nil {
		writeJSON(w, rerr.status(), map[string]any{"error": rerr})
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Length", strconv.Itoa(len(pdf)))
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	// A PDF, never a page: application/pdf, nosniff, sandbox CSP; the SPA
	// reads it as a blob.
	_, _ = io.Copy(w, bytes.NewReader(pdf))
}

// letterSheet is the page a letter is written on (ADR-0115): the letter as a
// PDF with marker paragraphs where its text goes, and what the letterhead
// says about the text's font, alignment and right edge. It is signed when
// the letter is (ADR-0113), and then audited like a signed preview.
func (a *api) letterSheet(w http.ResponseWriter, r *http.Request) {
	if !a.attachmentsEnabled(w) {
		return
	}
	if a.pdf == nil {
		writeError(w, http.StatusConflict, "pdf_disabled", "PDF preview is not set up on this server")
		return
	}
	if ok, wait := a.previewLimiter.Allow(principal(r).UserID.String()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()+0.999))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many previews; try again shortly")
		return
	}
	n, ok := itemNumber(r)
	if !ok {
		a.fail(w, r, store.ErrNotFound)
		return
	}
	ctx, wsID, projectID := r.Context(), workspaceFrom(r).ID, projectFrom(r).ID
	// A letter is signed exactly when its letterhead signs directly; asking
	// for the draft never refuses one.
	job, err := a.store.PrepareRender(ctx, wsID, projectID, n, false)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !job.Letter {
		writeError(w, http.StatusConflict, "not_a_letter", "the item is not a letter")
		return
	}
	raw, err := a.readBlob(ctx, job.Template.StorageKey())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	tpl, err := doctemplate.Parse(raw)
	if err != nil {
		a.fail(w, r, fmt.Errorf("stored template %s: %w", job.Template.ID, err))
		return
	}
	out, err := tpl.RenderLetter(job.Value, doctemplate.SheetBody(), job.Signed)
	var missing *doctemplate.MissingError
	if errors.As(err, &missing) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": &renderError{Code: "missing_values", Missing: missing.Names,
			Message: "fill in these values first: " + strings.Join(missing.Names, ", ")}})
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	pdf, rerr, err := a.toPDF(ctx, out)
	if rerr == nil && err == nil && job.Signed {
		sum := sha256.Sum256(pdf)
		err = a.store.RecordLetterSheet(ctx, wsID, principal(r).UserID, job, hex.EncodeToString(sum[:]))
	}
	if rerr != nil {
		writeJSON(w, rerr.status(), map[string]any{"error": rerr})
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, letterSheetResponse{
		PDF: pdf, Layout: tpl.BodyLayout(), Signed: job.Signed,
		Markers: [3]string{doctemplate.SheetMarkerA, doctemplate.SheetMarkerB, doctemplate.SheetMarkerC},
	})
}

type letterSheetResponse struct {
	PDF    []byte             `json:"pdf"` // base64 in JSON
	Layout doctemplate.Layout `json:"layout"`
	Signed bool               `json:"signed"`
	// Markers are the texts that stand where the letter's text goes: the
	// first paragraph's two lines, then the second paragraph.
	Markers [3]string `json:"markers"`
}
