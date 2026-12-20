// Issued documents from Word templates (ADR-0092): the item panel's data,
// issuing from a source item, rendering a draft or signed .docx, renewal.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, apiBlob, apiUpload, path, retryRateLimited } from "./client";
import { attachmentKeys, type Attachment } from "./attachments";
import { collabKeys, keys } from "./hooks";
import type { Item, Status } from "./types";

export interface IssuableTemplate {
  id: string;
  name: string;
  project: string;
  holder_type: string;
  holder_type_key: string;
  /** Holder fields the documents print: what the add-driver form asks (ADR-0101). */
  holder_form_fields: string[];
  /** First day of a document issued now, and the customer's months (ADR-0134); null without a period, absent before v0.4.110. */
  start?: string | null;
  months?: number | null;
  /** The overdue, unpaid installment that holds the document back (ADR-0136); null or absent: it may be issued. */
  unpaid?: { key: string; due: string } | null;
  /** The installment due today (ADR-0142): the rule renews the documents once it is paid; no issuing by hand today. */
  payment_day?: string | null;
}

export interface HolderOption {
  number: number;
  key: string;
  title: string;
  status: Status;
  version: number;
}

export interface DocumentRef {
  key: string;
  title: string;
  status: Status;
  start: string | null;
  end: string | null;
  created_at: string;
  /** The signed document can be exported now (ADR-0095). */
  signed_allowed: boolean;
  /** The holder sub-item's number; null when the source item holds it (ADR-0099). */
  holder: number | null;
  /** The number given at issue ("ETL-7", ADR-0101); null if not numbered. */
  doc_number: string | null;
  issued_by: IssuedBy;
}

/** How a document came to be (ADR-0147): by a rule, or by a person's hand. */
export interface IssuedBy {
  auto: boolean;
  /** The person who issued it by hand. */
  user: string | null;
  /** The rule that issued it (null for documents issued before ADR-0147). */
  rule: string | null;
  /** The person whose change (e.g. the payment tick) ran the rule. */
  trigger: string | null;
}

export interface IssuedInfo {
  template_id: string;
  template: string;
  archived: boolean;
  source: string | null;
  holder: string | null;
  renewed_from: string | null;
  renewed_by: string | null;
  signatures: number;
  uploaded_status_id: string | null;
  signed_allowed: boolean;
  signed_blocking?: string;
  doc_number: string | null;
  issued_by: IssuedBy;
}

/** An item of another project this item issues documents for, by a rule's match field (ADR-0109). */
export interface DocumentSource {
  key: string;
  project: string;
  number: number;
  title: string;
}

export interface DocumentInfo {
  templates: IssuableTemplate[];
  holders: HolderOption[];
  issued: DocumentRef[];
  document: IssuedInfo | null;
  /** Leases this item issues documents for (a monthly report's lease, ADR-0109); absent from servers before v0.4.79. */
  sources?: DocumentSource[];
  /** The server converts documents to PDF (ADR-0095). */
  pdf_enabled: boolean;
  /** The item is a letter of this letterhead (ADR-0111); absent from servers before v0.4.81. */
  letter?: LetterBlank | null;
}

/** A project's letterhead: its letters are items of its type (ADR-0111). */
export interface LetterBlank {
  template_id: string;
  name: string;
  type_key: string;
  /** The auto-numbered field that numbers its letters (G№). */
  number_field: string;
}

export const letterBlanksKey = (ws: string, project: string) => ["ws", ws, "project", project, "letter-blanks"] as const;

/** The project's letterheads, for the "new outgoing letter" button. */
export const useLetterBlanks = (ws: string, project: string, enabled = true) =>
  useQuery({
    queryKey: letterBlanksKey(ws, project),
    queryFn: () => api<{ blanks: LetterBlank[]; pdf_enabled: boolean }>("GET", path`/workspaces/${ws}/projects/${project}/letter-blanks`),
    staleTime: 5 * 60_000,
    enabled,
  });

/** Creates an empty letter with the next register number. */
export function useCreateLetter(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { template_id: string; title: string }) =>
      api<Item>("POST", path`/workspaces/${ws}/projects/${project}/letters`, body),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: keys.items(ws, project) });
    },
  });
}

export interface RenderError {
  code: string;
  message: string;
  missing?: string[];
}

export interface IssuedResponse {
  item: Item;
  draft: Attachment | null;
  draft_error: RenderError | null;
}

export type DocumentFormat = "docx" | "pdf";

/** Renders an issued document (signed or draft) and returns the new attachment. */
export const renderDocument = (ws: string, project: string, n: number, signed: boolean, format: DocumentFormat) =>
  api<Attachment>("POST", base(ws, project, n) + "/render", { signed, format });

/** The document as it stands, as a PDF blob: signed once approved, else the draft. */
export const previewDocument = (ws: string, project: string, n: number) => apiBlob(base(ws, project, n) + "/preview");

/** What a letterhead says about its letter's text (ADR-0115); lengths in
 * points from the page's left edge, 0 = unknown. */
export interface LetterLayout {
  font: string;
  align: "left" | "center" | "right" | "justify";
  size_pt: number;
  page_width_pt: number;
  margin_left_pt: number;
  right_pt: number;
}

/** The page a letter is written on: the letter as a PDF (base64) with three
 * markers where its text goes (two lines, then a second paragraph). */
export interface LetterSheet {
  pdf: string;
  layout: LetterLayout;
  signed: boolean;
  markers: [string, string, string];
}

export const fetchLetterSheet = (ws: string, project: string, n: number) =>
  retryRateLimited(() => api<LetterSheet>("GET", path`/workspaces/${ws}/projects/${project}/items/${n}/letter/sheet`));

export const documentKeys = {
  info: (ws: string, project: string, n: number) => ["ws", ws, "p", project, "item", n, "documents"] as const,
  templates: (ws: string) => ["ws", ws, "document-templates"] as const,
};

/** A template as the admin list shows it (GET document-templates, admins only). */
export interface DocumentTemplateSummary {
  id: string;
  name: string;
  project: string;
  source_project: string | null;
  holder_type_key: string;
  signed_status_ids: string[];
  signatures: number;
  archived: boolean;
}

export const useDocumentTemplates = (ws: string) =>
  useQuery({
    queryKey: documentKeys.templates(ws),
    queryFn: () => api<{ templates: DocumentTemplateSummary[] }>("GET", path`/workspaces/${ws}/document-templates`),
    select: (r) => r.templates.filter((x) => !x.archived),
  });

const base = (ws: string, project: string, n: number) => path`/workspaces/${ws}/projects/${project}/items/${n}/documents`;

/** Holder types (drivers) a new item of the project is asked for (ADR-0099). */
/** The holder types of a project's documents; also fetched on demand (fetchQuery) by the table's add row. */
export const documentHoldersQuery = (ws: string, project: string) => ({
  queryKey: ["ws", ws, "project", project, "document-holders"] as const,
  queryFn: async () => (await api<{ holder_types: { key: string; name: string; form_fields: string[] }[] }>("GET", path`/workspaces/${ws}/projects/${project}/document-holders`)).holder_types,
  staleTime: 5 * 60_000,
});

export const useDocumentHolders = (ws: string, project: string, enabled = true) =>
  useQuery({ ...documentHoldersQuery(ws, project), enabled });

/** pollWhile: refetch every 2 s while it returns true (a document being issued). */
export const useDocumentInfo = (ws: string, project: string, n: number, pollWhile?: (d: DocumentInfo | undefined) => boolean) =>
  useQuery({
    queryKey: documentKeys.info(ws, project, n),
    queryFn: () => api<DocumentInfo>("GET", base(ws, project, n)),
    refetchInterval: pollWhile ? (q) => (pollWhile(q.state.data) ? 2000 : false) : undefined,
  });

/** "ETB-12" → project key and number. */
export function splitKey(key: string): { project: string; number: number } | null {
  const m = /^([A-Z][A-Z0-9]{1,9})-(\d+)$/.exec(key);
  const [, project, number] = m ?? [];
  return project && number ? { project, number: Number(number) } : null;
}

export function itemKeyHref(ws: string, key: string): string | null {
  const k = splitKey(key);
  return k ? `/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(k.project)}?item=${String(k.number)}` : null;
}

export function useDocumentMutations(ws: string, project: string, n: number) {
  const qc = useQueryClient();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: documentKeys.info(ws, project, n) });
    void qc.invalidateQueries({ queryKey: attachmentKeys.list(ws, project, n) });
    void qc.invalidateQueries({ queryKey: collabKeys.activity(ws, project, n) });
  };
  return {
    issue: useMutation({
      mutationFn: (body: { template_id: string; holder: number | null; end?: string }) =>
        api<IssuedResponse>("POST", base(ws, project, n), body),
      onSuccess: refresh,
    }),
    render: useMutation({
      mutationFn: ({ signed, format = "docx" }: { signed: boolean; format?: DocumentFormat }) =>
        api<Attachment>("POST", base(ws, project, n) + "/render", { signed, format }),
      onSuccess: refresh,
    }),
    renew: useMutation({
      mutationFn: () => api<IssuedResponse>("POST", base(ws, project, n) + "/renew", {}),
      onSuccess: refresh,
    }),
    /** Uploads the signed scan, then moves the item to the template's status. */
    uploadSigned: useMutation({
      mutationFn: async ({ file, item, statusId }: { file: File; item: Item; statusId: string | null }) => {
        const form = new FormData();
        form.append("file", file, file.name);
        await apiUpload(path`/workspaces/${ws}/projects/${project}/items/${n}/attachments`, form);
        if (statusId && item.status.id !== statusId) {
          // The upload does not change the item's version: the PATCH uses the one shown.
          await api<Item>("PATCH", path`/workspaces/${ws}/projects/${project}/items/${n}`, { version: item.version, status_id: statusId });
        }
      },
      onSettled: () => {
        refresh();
        void qc.invalidateQueries({ queryKey: keys.item(ws, project, n) });
        void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
      },
    }),
  };
}
