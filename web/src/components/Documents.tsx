// Issued documents (ADR-0092). On a source item (a lease): its additional
// holders (driver subtasks), "create document" per template and the list of
// documents issued from it, with the signed export of each. On an issued
// document: where it came from, the draft and signed .docx and .pdf, a PDF
// preview (ADR-0095), the signed PDF upload and renewal.
import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useEffect, useId, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router";

import { downloadAttachment } from "../api/attachments";
import { ApiError, retryRateLimited } from "../api/client";
import {
  documentKeys, itemKeyHref, previewDocument, renderDocument, splitKey, useDocumentInfo, useDocumentMutations,
  type DocumentFormat, type DocumentRef, type DocumentSource, type HolderOption, type IssuableTemplate, type IssuedBy, type IssuedResponse,
} from "../api/documents";
import { useFields, useItem, useItemTypes, useUpdateItem } from "../api/hooks";
import type { Item } from "../api/types";
import { tdoc } from "../i18n-documents";
import { cn } from "../lib/cn";
import { TOUCH_ONLY, useMediaQuery } from "../lib/responsive";
import { missingText, paperDate } from "../lib/documents";
import { CreateItemDialog } from "../pages/CreateItemDialog";
import { IssueDialog } from "./IssueDialog";
import { Button, ErrorState, Select, StatusBadge } from "./ui";
import { useConfirm } from "./confirm-context";
import { useToast } from "./toast-context";

// The letter's sheet brings pdf.js: loaded only when a letter is opened (ADR-0115).
const LetterSheet = lazy(() => import("./LetterSheet"));
const PdfPages = lazy(() => import("./PdfPages"));

/** Saves the item's description; resolves false when it was refused. */
export type SaveDescription = (description: string | null) => Promise<boolean>;

function errorText(err: unknown): string {
  return err instanceof ApiError ? err.message : String(err);
}

export function DocumentsSection({ ws, project, item, canEdit, onSaveDescription }: {
  ws: string; project: string; item: Item; canEdit: boolean;
  /** Writing a letter on its sheet saves its description through this (ADR-0115). */
  onSaveDescription?: SaveDescription;
}) {
  const info = useDocumentInfo(ws, project, item.number);
  if (info.isPending) return null;
  if (info.isError) return <ErrorState error={info.error} onRetry={() => void info.refetch()} />;
  const d = info.data;
  return (
    <>
      <OwnDocuments ws={ws} project={project} item={item} canEdit={canEdit} onSaveDescription={onSaveDescription} />
      {/* A monthly report shows its lease's documents, to issue them from here (ADR-0109). */}
      {(d.sources ?? []).map((s) => <SourceDocuments key={s.key} ws={ws} source={s} canEdit={canEdit} />)}
    </>
  );
}

/** The documents of the lease a monthly report issues for, as on the lease itself. */
function SourceDocuments({ ws, source, canEdit }: { ws: string; source: DocumentSource; canEdit: boolean }) {
  const item = useItem(ws, source.project, source.number);
  const headingId = useId();
  if (!item.data) return null;
  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h3 id={headingId} className="flex min-w-0 items-baseline gap-2 text-sm font-semibold">
        <Link to={itemKeyHref(ws, source.key) ?? "#"} className="shrink-0 hover:underline">{tdoc.sourceSection(source.key)}</Link>
        <span className="min-w-0 truncate text-xs font-normal text-zinc-500 dark:text-zinc-400">{source.title}</span>
      </h3>
      <OwnDocuments ws={ws} project={source.project} item={item.data} canEdit={canEdit} nested />
    </section>
  );
}

/** The item's own documents panel: what it issues and what it is. */
function OwnDocuments({ ws, project, item, canEdit, nested = false, onSaveDescription }: {
  ws: string; project: string; item: Item; canEdit: boolean; nested?: boolean; onSaveDescription?: SaveDescription;
}) {
  const info = useDocumentInfo(ws, project, item.number);
  const headingId = useId();
  if (!info.data) return null;
  const d = info.data;
  if (d.templates.length === 0 && d.issued.length === 0 && !d.document && !d.letter) return null;
  const body = (
    <>
      {d.letter && (
        <LetterPanel ws={ws} project={project} item={item} canEdit={canEdit} blank={d.letter.name} pdf={d.pdf_enabled}
          onSaveDescription={onSaveDescription} />
      )}
      {d.document && <IssuedPanel ws={ws} project={project} item={item} canEdit={canEdit} />}
      {d.templates.length > 0 && !item.parent && <SourcePanel ws={ws} project={project} item={item} canEdit={canEdit} />}
      {d.issued.length > 0 || d.templates.length > 0 ? (
        <div>
          <h4 className="mb-1 text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.issuedHeading}</h4>
          {d.issued.length === 0 ? (
            <p className="text-sm text-zinc-500 dark:text-zinc-400">{tdoc.noneIssued}</p>
          ) : (
            <ul className="divide-y divide-zinc-100 rounded-md ring-1 ring-zinc-200 dark:divide-zinc-800 dark:ring-zinc-800">
              {d.issued.map((doc) => (
                <li key={doc.key} className="flex min-w-0 items-center max-sm:flex-wrap">
                  <Link
                    to={itemKeyHref(ws, doc.key) ?? "#"}
                    className="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-sm hover:bg-zinc-50 max-sm:basis-full max-sm:flex-wrap max-sm:gap-y-1.5 pointer-coarse:min-h-11 dark:hover:bg-zinc-800"
                  >
                    <span className="shrink-0 font-mono text-xs text-zinc-500 dark:text-zinc-400">{doc.key}</span>
                    <span className="min-w-0 flex-1 truncate max-sm:basis-3/4">{doc.title}</span>
                    {doc.start && doc.end && (
                      <span className="shrink-0 text-xs tabular-nums text-zinc-500 dark:text-zinc-400">
                        {tdoc.period(paperDate(doc.start), paperDate(doc.end))}
                      </span>
                    )}
                    <IssuedByBadge by={doc.issued_by} />
                    <StatusBadge name={doc.status.name} category={doc.status.category} />
                  </Link>
                  {canEdit && doc.signed_allowed && <SignedExport ws={ws} doc={doc} pdf={d.pdf_enabled} />}
                </li>
              ))}
            </ul>
          )}
        </div>
      ) : null}
    </>
  );
  if (nested) return <div className="space-y-3">{body}</div>;
  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h3 id={headingId} className="text-sm font-semibold">{tdoc.section}</h3>
      {body}
    </section>
  );
}

/** Renders a document and downloads it; missing values are named. */
function useDownloadDocument(ws: string) {
  const toast = useToast();
  const fields = useFields(ws);
  return async (project: string, n: number, signed: boolean, format: DocumentFormat) => {
    try {
      const att = await retryRateLimited(() => renderDocument(ws, project, n, signed, format));
      await downloadAttachment(ws, project, n, att);
    } catch (err) {
      if (err instanceof ApiError && err.code === "missing_values") {
        // The server lists them after the colon: "...: field.a, field.b".
        const missing = err.message.split(": ").slice(1).join(": ").split(", ").filter(Boolean);
        toast("error", missingText({ code: err.code, message: err.message, missing }, new Map((fields.data ?? []).map((f) => [f.key, f.name]))));
        return;
      }
      toast("error", errorText(err));
    }
  };
}

/** The signed export of an issued document, from the source item's list. */
function SignedExport({ ws, doc, pdf }: { ws: string; doc: DocumentRef; pdf: boolean }) {
  const download = useDownloadDocument(ws);
  const [busy, setBusy] = useState(false);
  const k = splitKey(doc.key);
  if (!k) return null;
  const run = (format: DocumentFormat) => {
    setBusy(true);
    void download(k.project, k.number, true, format).finally(() => { setBusy(false); });
  };
  return (
    <span className="flex shrink-0 gap-1 pr-2 max-sm:pb-1">
      <Button variant="ghost" disabled={busy} aria-label={tdoc.downloadSigned(doc.key, "DOCX")} title={tdoc.downloadSigned(doc.key, "DOCX")} onClick={() => { run("docx"); }}>
        DOCX
      </Button>
      {pdf && (
        <Button variant="ghost" disabled={busy} aria-label={tdoc.downloadSigned(doc.key, "PDF")} title={tdoc.downloadSigned(doc.key, "PDF")} onClick={() => { run("pdf"); }}>
          PDF
        </Button>
      )}
    </span>
  );
}

/** The document as it stands, shown as a PDF in the item (ADR-0095). */
function DocumentPreview({ ws, project, item, signed, note }: { ws: string; project: string; item: Item; signed: boolean; note?: string }) {
  const fields = useFields(ws);
  const q = useQuery({
    queryKey: [...documentKeys.info(ws, project, item.number), "preview", item.version, signed],
    queryFn: () => previewDocument(ws, project, item.number),
    staleTime: 5 * 60_000,
    retry: false,
  });
  // Phones and tablets cannot show a PDF in a frame.
  const touch = useMediaQuery(TOUCH_ONLY);
  const url = useMemo(() => (q.data && !touch ? URL.createObjectURL(q.data) : null), [q.data, touch]);
  useEffect(() => () => { if (url) URL.revokeObjectURL(url); }, [url]);
  let body;
  if (q.isPending) {
    body = <p role="status" className="text-sm text-zinc-500 dark:text-zinc-400">{tdoc.previewLoading}</p>;
  } else if (q.isError) {
    const err = q.error;
    body = (
      <p role="alert" className="text-sm text-red-700 dark:text-red-300">
        {err instanceof ApiError && err.code === "missing_values"
          ? missingText({ code: err.code, message: err.message, missing: err.message.split(": ").slice(1).join(": ").split(", ").filter(Boolean) },
            new Map((fields.data ?? []).map((f) => [f.key, f.name])))
          : tdoc.previewFailed}
      </p>
    );
  } else if (touch) {
    body = <Suspense fallback={null}><PdfPages blob={q.data} title={tdoc.previewHeading} /></Suspense>;
  } else if (url) {
    body = <iframe title={tdoc.previewHeading} src={url} className="h-[75vh] min-h-96 w-full rounded-md bg-white ring-1 ring-zinc-200 dark:ring-zinc-700" />;
  }
  return (
    <div className="space-y-1">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <h4 className="text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.previewHeading}</h4>
        <span className="text-xs text-zinc-500 dark:text-zinc-400">{note ?? (signed ? tdoc.previewSigned : tdoc.previewDraft)}</span>
      </div>
      {body}
    </div>
  );
}

/**
 * A letter (ADR-0111): its text is the item's description, written on the
 * sheet (ADR-0115); the letterhead is added on export. Preview on demand:
 * every edit would convert again.
 */
function LetterPanel({ ws, project, item, canEdit, blank, pdf, onSaveDescription }: {
  ws: string; project: string; item: Item; canEdit: boolean; blank: string; pdf: boolean; onSaveDescription?: SaveDescription;
}) {
  const download = useDownloadDocument(ws);
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState(false);
  // The last save of the text: an export waits for it, so the file has what
  // was just typed and does not collide with the save.
  const saving = useRef<Promise<boolean>>(Promise.resolve(true));
  const save: SaveDescription = (d) => {
    saving.current = onSaveDescription ? onSaveDescription(d) : Promise.resolve(false);
    return saving.current;
  };
  const run = async (format: DocumentFormat) => {
    setBusy(true);
    try {
      // Leaving the text saves it.
      if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
      if (await saving.current) await download(project, item.number, false, format);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <h4 className="text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.letterHeading}</h4>
        <span className="text-xs text-zinc-500 dark:text-zinc-400">{tdoc.letterBlank(blank)}</span>
      </div>
      {canEdit && onSaveDescription && <p className="text-sm text-zinc-600 dark:text-zinc-300">{tdoc.letterHint}</p>}
      <div className="flex flex-wrap gap-2">
        {pdf && canEdit && (
          <Button aria-expanded={preview} onClick={() => { setPreview((v) => !v); }}>
            {preview ? tdoc.letterHidePreview : tdoc.letterPreview}
          </Button>
        )}
        {canEdit && (
          <>
            <Button disabled={busy} title={tdoc.letterDownload("DOCX")} aria-label={tdoc.letterDownload("DOCX")} onClick={() => { void run("docx"); }}>DOCX</Button>
            {pdf && (
              <Button disabled={busy} title={tdoc.letterDownload("PDF")} aria-label={tdoc.letterDownload("PDF")} onClick={() => { void run("pdf"); }}>PDF</Button>
            )}
          </>
        )}
      </div>
      {pdf && canEdit && preview && <DocumentPreview ws={ws} project={project} item={item} signed={false} note={tdoc.letterPreviewNote} />}
      <Suspense fallback={<p role="status" className="text-xs text-zinc-500 dark:text-zinc-400">{tdoc.sheetLoading}</p>}>
        <LetterSheet ws={ws} project={project} item={item} canEdit={canEdit && Boolean(onSaveDescription)} pdf={pdf}
          onSave={save} />
      </Suspense>
    </div>
  );
}

/** After issuing or renewing: say what happened and open the new item. */
function useAfterIssue(ws: string) {
  const toast = useToast();
  const navigate = useNavigate();
  const fields = useFields(ws);
  return (res: IssuedResponse, message: string) => {
    if (res.draft_error) {
      const names = new Map((fields.data ?? []).map((f) => [f.key, f.name]));
      toast("error", missingText(res.draft_error, names));
    } else {
      toast("success", message);
    }
    const href = itemKeyHref(ws, res.item.key);
    if (href) void navigate(href);
  };
}

function SourcePanel({ ws, project, item, canEdit }: { ws: string; project: string; item: Item; canEdit: boolean }) {
  const info = useDocumentInfo(ws, project, item.number);
  const m = useDocumentMutations(ws, project, item.number);
  const toast = useToast();
  const after = useAfterIssue(ws);
  const [holder, setHolder] = useState("");
  // The template whose issue dialog is open (a template with a period, ADR-0134).
  const [dialog, setDialog] = useState<IssuableTemplate | null>(null);
  if (!info.data) return null;
  const { templates } = info.data;
  const holders = info.data.holders.filter((h) => h.status.category !== "canceled");
  const holderTemplate = templates.find((t) => t.holder_type_key !== "");
  // On the payment day the rule renews every document once paid (ADR-0142).
  const paymentDay = templates.find((t) => t.payment_day)?.payment_day ?? null;
  const chosen = holder;

  return (
    <div className="space-y-3">
      {holderTemplate && (
        <DriversBlock ws={ws} project={project} item={item} canEdit={canEdit} holderTypeKey={holderTemplate.holder_type_key}
          formFields={holderTemplate.holder_form_fields} />
      )}
      {canEdit && (
        <div className="flex flex-wrap items-end gap-2">
          {holders.length > 0 && (
            <label className="flex flex-col gap-1 text-xs text-zinc-500 dark:text-zinc-400">
              {tdoc.holderLabel}
              <Select value={chosen} onChange={(e) => { setHolder(e.target.value); }}>
                <option value="">{tdoc.holderSelf(item.title)}</option>
                {holders.map((h) => <option key={h.number} value={String(h.number)}>{h.title}</option>)}
              </Select>
            </label>
          )}
          {templates.map((t) => (
            <Button
              key={t.id}
              variant="primary"
              disabled={m.issue.isPending}
              onClick={() => {
                if (t.start) {
                  m.issue.reset();
                  setDialog(t);
                  return;
                }
                m.issue.mutate(
                  { template_id: t.id, holder: chosen && t.holder_type_key ? Number(chosen) : null },
                  { onSuccess: (res) => { after(res, tdoc.created(res.item.key)); }, onError: (err) => { toast("error", errorText(err)); } },
                );
              }}
            >
              {tdoc.issue(t.name)}
            </Button>
          ))}
        </div>
      )}
      {paymentDay && (
        <p role="status" className="rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800 ring-1 ring-amber-200 dark:bg-amber-950/40 dark:text-amber-300 dark:ring-amber-900">
          {tdoc.paymentDay(paymentDay)}
        </p>
      )}
      {canEdit && templates.map((t) => t.unpaid && (
        <p key={t.id} role="status" className="text-xs text-amber-700 dark:text-amber-400">
          {tdoc.unpaidNote(t.unpaid.key, paperDate(t.unpaid.due))}
        </p>
      ))}
      {dialog && (
        <IssueDialog template={dialog} open pending={m.issue.isPending} error={m.issue.error}
          onClose={() => { setDialog(null); }}
          onIssue={(end) => {
            m.issue.mutate(
              { template_id: dialog.id, holder: chosen && dialog.holder_type_key ? Number(chosen) : null, end },
              { onSuccess: (res) => { setDialog(null); after(res, tdoc.created(res.item.key)); } },
            );
          }} />
      )}
    </div>
  );
}

const ISSUE_WAIT_MS = 30_000;

/** The lease's drivers (ADR-0099): the customer and each driver with their
 * latest power of attorney, "+ add driver" and "remove". A driver's document
 * is issued by an automation after the add; the block polls until it shows. */
function DriversBlock({ ws, project, item, canEdit, holderTypeKey, formFields }: {
  ws: string; project: string; item: Item; canEdit: boolean; holderTypeKey: string; formFields: string[];
}) {
  const [waiting, setWaiting] = useState<number | null>(null);
  // Drivers added in the new lease form (ADR-0099) are created just before
  // this card opens, and their document follows from the automation a moment
  // later: poll for a while after opening too, until every current driver
  // has one, not only after "+ add driver" here.
  const [pollUntil, setPollUntil] = useState(() => Date.now() + ISSUE_WAIT_MS);
  const info = useDocumentInfo(ws, project, item.number, (d) => {
    if (!d || Date.now() > pollUntil) return false;
    const has = (holder: number) => d.issued.some((x) => x.holder === holder);
    if (waiting !== null) return !has(waiting);
    return d.holders.some((h) => h.status.category !== "canceled" && !has(h.number));
  });
  const types = useItemTypes(ws);
  const update = useUpdateItem(ws, project);
  const confirm = useConfirm();
  const toast = useToast();
  const [adding, setAdding] = useState(false);
  const issued = info.data?.issued ?? [];
  const latest = (holder: number | null) => issued.find((d) => d.holder === holder);
  const { refetch } = info;
  if (!info.data) return null;
  const canceled = types.data?.find((x) => x.key === holderTypeKey)?.statuses.find((st) => st.category === "canceled");
  const pdf = info.data.pdf_enabled;

  const remove = (h: HolderOption) => {
    if (!canceled) {
      toast("error", tdoc.noCanceled);
      return;
    }
    void confirm({ title: tdoc.removeTitle(h.title), body: tdoc.removeBody, action: tdoc.remove, danger: true }).then((ok) => {
      if (!ok) return;
      update.mutate({ n: h.number, patch: { version: h.version, status_id: canceled.id } }, {
        onSuccess: () => { toast("success", tdoc.removed); void refetch(); },
        onError: (err) => { toast("error", errorText(err)); },
      });
    });
  };

  const docCell = (holder: number | null) => {
    const doc = latest(holder);
    if (!doc) {
      return waiting !== null && waiting === holder
        ? <span role="status" className="text-xs text-zinc-500 dark:text-zinc-400">{tdoc.issuing}</span>
        : <span className="text-xs text-zinc-500 dark:text-zinc-400">{tdoc.noDocument}</span>;
    }
    return (
      <span className="flex flex-wrap items-center gap-2">
        <Link to={itemKeyHref(ws, doc.key) ?? "#"} className="font-mono text-xs text-brand-700 hover:underline dark:text-brand-300">{doc.key}</Link>
        {doc.doc_number && <span className="font-mono text-xs text-zinc-600 dark:text-zinc-300">{tdoc.numberShort(doc.doc_number)}</span>}
        <IssuedByBadge by={doc.issued_by} />
        <StatusBadge name={doc.status.name} category={doc.status.category} />
        {doc.end && <span className="text-xs tabular-nums text-zinc-500 dark:text-zinc-400">{tdoc.validUntil(paperDate(doc.end))}</span>}
        {canEdit && doc.signed_allowed && <SignedExport ws={ws} doc={doc} pdf={pdf} />}
      </span>
    );
  };

  return (
    <div data-testid="drivers-block">
      <div className="mb-1 flex flex-wrap items-center gap-2">
        <h4 className="text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.driversHeading}</h4>
        {canEdit && <Button className="ml-auto" onClick={() => { setAdding(true); }}>{tdoc.addDriver}</Button>}
      </div>
      <ul className="divide-y divide-zinc-100 rounded-md ring-1 ring-zinc-200 dark:divide-zinc-800 dark:ring-zinc-800">
        <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-sm">
          <span className="min-w-0 flex-1 truncate">
            {item.title} <span className="text-xs text-zinc-500 dark:text-zinc-400">· {tdoc.customer}</span>
          </span>
          {docCell(null)}
        </li>
        {info.data.holders.map((h) => {
          const gone = h.status.category === "canceled";
          return (
            <li key={h.number} className={"flex flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2 text-sm" + (gone ? " opacity-60" : "")}>
              <Link to={itemKeyHref(ws, h.key) ?? "#"} className="min-w-0 flex-1 truncate hover:underline">{h.title}</Link>
              {gone ? <StatusBadge name={h.status.name} category={h.status.category} /> : docCell(h.number)}
              {canEdit && !gone && (
                <Button variant="ghost" className="text-red-600" disabled={update.isPending} onClick={() => { remove(h); }}>{tdoc.remove}</Button>
              )}
            </li>
          );
        })}
      </ul>
      {canEdit && (
        <CreateItemDialog
          ws={ws}
          project={project}
          open={adding}
          parent={item.number}
          defaultType={holderTypeKey}
          heading={tdoc.addDriver}
          titleLabel={tdoc.driverName}
          fieldKeys={formFields}
          onClose={() => { setAdding(false); }}
          onCreated={(created) => {
            setWaiting(created.number);
            setPollUntil(Date.now() + ISSUE_WAIT_MS);
            // Stop polling if the automation issues nothing (no rule, or the
            // customer has no current document to follow).
            setTimeout(() => { setWaiting((w) => (w === created.number ? null : w)); }, ISSUE_WAIT_MS);
            void refetch();
          }}
        />
      )}
    </div>
  );
}

function IssuedPanel({ ws, project, item, canEdit }: { ws: string; project: string; item: Item; canEdit: boolean }) {
  const info = useDocumentInfo(ws, project, item.number);
  const m = useDocumentMutations(ws, project, item.number);
  const fields = useFields(ws);
  const toast = useToast();
  const after = useAfterIssue(ws);
  const file = useRef<HTMLInputElement>(null);
  const doc = info.data?.document;
  if (!doc) return null;

  const render = (signed: boolean, format: DocumentFormat = "docx") => {
    m.render.mutate({ signed, format }, {
      onSuccess: (att) => { void downloadAttachment(ws, project, item.number, att); },
      onError: (err) => {
        if (err instanceof ApiError && err.code === "missing_values") {
          // The server lists them after the colon: "...: field.a, field.b".
          const missing = err.message.split(": ").slice(1).join(": ").split(", ").filter(Boolean);
          toast("error", missingText({ code: err.code, message: err.message, missing }, new Map((fields.data ?? []).map((f) => [f.key, f.name]))));
          return;
        }
        toast("error", errorText(err));
      },
    });
  };
  const pdf = info.data?.pdf_enabled === true;
  const ref = (key: string | null, fallback?: string) => {
    if (!key) return fallback ?? "—";
    const href = itemKeyHref(ws, key);
    return href ? <Link to={href} className="font-mono text-xs text-brand-700 hover:underline dark:text-brand-300">{key}</Link> : key;
  };
  const busy = m.render.isPending || m.renew.isPending || m.uploadSigned.isPending;
  const signedTitle = doc.signatures === 0 ? tdoc.noSignature : doc.signed_allowed ? undefined : tdoc.signedNeedsApproval;

  return (
    <div className="space-y-2">
      <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-1 text-sm">
        <dt className="text-zinc-500 dark:text-zinc-400">{tdoc.template}</dt>
        <dd>{doc.template}</dd>
        {doc.doc_number && (<><dt className="text-zinc-500 dark:text-zinc-400">{tdoc.docNumber}</dt><dd className="font-mono">{doc.doc_number}</dd></>)}
        <dt className="text-zinc-500 dark:text-zinc-400">{tdoc.issuedBy}</dt>
        <dd data-testid="issued-by">{issuedByText(doc.issued_by)}</dd>
        <dt className="text-zinc-500 dark:text-zinc-400">{tdoc.source}</dt>
        <dd>{ref(doc.source)}</dd>
        <dt className="text-zinc-500 dark:text-zinc-400">{tdoc.holder}</dt>
        <dd>{ref(doc.holder, tdoc.holderIsSource)}</dd>
        {doc.renewed_from && (<><dt className="text-zinc-500 dark:text-zinc-400">{tdoc.renewedFrom}</dt><dd>{ref(doc.renewed_from)}</dd></>)}
        {doc.renewed_by && (<><dt className="text-zinc-500 dark:text-zinc-400">{tdoc.renewedBy}</dt><dd>{ref(doc.renewed_by)}</dd></>)}
      </dl>
      {doc.archived && <p role="status" className="text-sm text-amber-700 dark:text-amber-300">{tdoc.archived}</p>}
      {canEdit && !doc.archived && (
        <div className="flex flex-wrap gap-2">
          <Button disabled={busy} onClick={() => { render(false); }}>{tdoc.draft}</Button>
          <Button variant="primary" disabled={busy || !doc.signed_allowed} title={signedTitle} onClick={() => { render(true); }}>
            {tdoc.signed}
          </Button>
          {pdf && (
            <Button variant="primary" disabled={busy || !doc.signed_allowed} title={signedTitle} onClick={() => { render(true, "pdf"); }}>
              {tdoc.signedPdf}
            </Button>
          )}
          {/* Only templates whose documents are signed on paper and scanned
              back have an upload step (uploaded_status_id); otherwise the
              approved, signed .docx is the document. */}
          {doc.uploaded_status_id && (
            <>
              <Button disabled={busy} onClick={() => file.current?.click()}>{tdoc.uploadPdf}</Button>
              <input
                ref={file}
                type="file"
                accept="application/pdf,.pdf"
                className="hidden"
                data-testid="signed-pdf-input"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  e.target.value = "";
                  if (!f) return;
                  if (!/\.pdf$/i.test(f.name)) {
                    toast("error", tdoc.pdfOnly);
                    return;
                  }
                  m.uploadSigned.mutate(
                    { file: f, item, statusId: doc.uploaded_status_id },
                    { onSuccess: () => { toast("success", tdoc.uploaded); }, onError: (err) => { toast("error", errorText(err)); } },
                  );
                }}
              />
            </>
          )}
          {!doc.renewed_by && (
            <Button
              variant="ghost"
              disabled={busy}
              onClick={() => {
                m.renew.mutate(undefined, {
                  onSuccess: (res) => { after(res, tdoc.renewed(res.item.key)); },
                  onError: (err) => { toast("error", errorText(err)); },
                });
              }}
            >
              {tdoc.renew}
            </Button>
          )}
        </div>
      )}
      {!canEdit && signedTitle && <p className="text-xs text-zinc-500 dark:text-zinc-400">{signedTitle}</p>}
      {pdf && canEdit && !doc.archived && <DocumentPreview ws={ws} project={project} item={item} signed={doc.signed_allowed} />}
    </div>
  );
}


/** "Avtomatik · qayda «…» · Nazira-nın dəyişikliyi ilə" or "Əl ilə · Nazira" (ADR-0147). */
function issuedByText(b: IssuedBy | undefined): string {
  if (!b) return "—";
  if (!b.auto) return tdoc.issuedManual(b.user ?? "—");
  return tdoc.issuedAuto(b.rule, b.trigger);
}

/** A small "Avto" / "Əl ilə" chip; the full text is its tooltip. */
function IssuedByBadge({ by }: { by: IssuedBy | undefined }) {
  if (!by) return null;
  return (
    <span
      title={issuedByText(by)}
      className={cn("max-w-full shrink-0 truncate rounded px-1.5 py-0.5 text-[11px] font-medium",
        by.auto ? "bg-sky-50 text-sky-800 dark:bg-sky-950/50 dark:text-sky-200" : "bg-amber-50 text-amber-900 dark:bg-amber-950/50 dark:text-amber-200")}
    >
      {by.auto ? tdoc.autoShort : tdoc.manualShort(by.user)}
    </span>
  );
}
