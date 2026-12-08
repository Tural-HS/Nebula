// Issued documents (ADR-0092). On a source item (a lease): its additional
// holders (driver subtasks), "create document" per template and the list of
// documents issued from it. On an issued document: where it came from, the
// draft and signed .docx, the signed PDF upload and renewal.
import { useRef, useState } from "react";
import { Link, useNavigate } from "react-router";

import { downloadAttachment } from "../api/attachments";
import { ApiError } from "../api/client";
import { itemKeyHref, useDocumentInfo, useDocumentMutations, type IssuedResponse } from "../api/documents";
import { useCreateItem, useFields } from "../api/hooks";
import type { Item } from "../api/types";
import { tdoc } from "../i18n-documents";
import { missingText, paperDate } from "../lib/documents";
import { Button, ErrorState, Input, Select, StatusBadge } from "./ui";
import { useToast } from "./toast-context";

function errorText(err: unknown): string {
  return err instanceof ApiError ? err.message : String(err);
}

export function DocumentsSection({ ws, project, item, canEdit }: { ws: string; project: string; item: Item; canEdit: boolean }) {
  const info = useDocumentInfo(ws, project, item.number);
  if (info.isPending) return null;
  if (info.isError) return <ErrorState error={info.error} onRetry={() => void info.refetch()} />;
  const d = info.data;
  if (d.templates.length === 0 && d.issued.length === 0 && !d.document) return null;
  return (
    <section aria-labelledby="documents-heading" className="space-y-3">
      <h3 id="documents-heading" className="text-sm font-semibold">{tdoc.section}</h3>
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
                <li key={doc.key}>
                  <Link
                    to={itemKeyHref(ws, doc.key) ?? "#"}
                    className="flex min-w-0 items-center gap-2 px-3 py-2 text-sm hover:bg-zinc-50 pointer-coarse:min-h-11 dark:hover:bg-zinc-800"
                  >
                    <span className="shrink-0 font-mono text-xs text-zinc-500 dark:text-zinc-400">{doc.key}</span>
                    <span className="min-w-0 flex-1 truncate">{doc.title}</span>
                    {doc.start && doc.end && (
                      <span className="shrink-0 text-xs tabular-nums text-zinc-500 dark:text-zinc-400">
                        {tdoc.period(paperDate(doc.start), paperDate(doc.end))}
                      </span>
                    )}
                    <StatusBadge name={doc.status.name} category={doc.status.category} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      ) : null}
    </section>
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
  const create = useCreateItem(ws, project);
  const toast = useToast();
  const after = useAfterIssue(ws);
  const [holder, setHolder] = useState("");
  const [name, setName] = useState("");
  if (!info.data) return null;
  const { templates, holders } = info.data;
  const holderTemplate = templates.find((t) => t.holder_type_key !== "");

  const addHolder = () => {
    const v = name.trim();
    if (!v || !holderTemplate) return;
    create.mutate(
      { title: v, parent: item.number, type: holderTemplate.holder_type_key },
      {
        onSuccess: () => {
          setName("");
          toast("success", tdoc.holderAdded);
          void info.refetch();
        },
        onError: (err) => { toast("error", errorText(err)); },
      },
    );
  };

  return (
    <div className="space-y-3">
      {holderTemplate && (
        <div>
          <h4 className="mb-1 text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.holdersHeading(holderTemplate.holder_type)}</h4>
          {holders.length === 0 ? (
            <p className="text-sm text-zinc-500 dark:text-zinc-400">{tdoc.noHolders}</p>
          ) : (
            <ul className="flex flex-wrap gap-2">
              {holders.map((h) => (
                <li key={h.number}>
                  <Link to={itemKeyHref(ws, h.key) ?? "#"} className="inline-flex items-center gap-1.5 rounded px-2 py-1 text-sm ring-1 ring-zinc-200 hover:bg-zinc-50 pointer-coarse:min-h-11 dark:ring-zinc-700 dark:hover:bg-zinc-800">
                    <span className="font-mono text-xs text-zinc-500 dark:text-zinc-400">{h.key}</span>
                    {h.title}
                  </Link>
                </li>
              ))}
            </ul>
          )}
          {canEdit && (
            <form className="mt-2 flex gap-2" onSubmit={(e) => { e.preventDefault(); addHolder(); }}>
              <Input
                aria-label={tdoc.addHolderPlaceholder}
                placeholder={tdoc.addHolderPlaceholder}
                value={name}
                maxLength={500}
                onChange={(e) => { setName(e.target.value); }}
                className="min-w-0 flex-1"
              />
              <Button type="submit" disabled={!name.trim() || create.isPending}>{tdoc.addHolder}</Button>
            </form>
          )}
        </div>
      )}
      {canEdit && (
        <div className="flex flex-wrap items-end gap-2">
          {holders.length > 0 && (
            <label className="flex flex-col gap-1 text-xs text-zinc-500 dark:text-zinc-400">
              {tdoc.holderLabel}
              <Select value={holder} onChange={(e) => { setHolder(e.target.value); }}>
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
                m.issue.mutate(
                  { template_id: t.id, holder: holder && t.holder_type_key ? Number(holder) : null },
                  { onSuccess: (res) => { after(res, tdoc.created(res.item.key)); }, onError: (err) => { toast("error", errorText(err)); } },
                );
              }}
            >
              {tdoc.issue(t.name)}
            </Button>
          ))}
        </div>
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

  const render = (signed: boolean) => {
    m.render.mutate(signed, {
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
    </div>
  );
}

