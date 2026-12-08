// Helpers for issued documents (ADR-0092).
import type { RenderError } from "../api/documents";
import { tdoc } from "../i18n-documents";

/** "2026-12-08" → "08.12.2026", as on the paper. */
export function paperDate(d: string | null): string {
  const m = d ? /^(\d{4})-(\d{2})-(\d{2})/.exec(d) : null;
  return m ? `${m[3] ?? ""}.${m[2] ?? ""}.${m[1] ?? ""}` : "";
}

/** Missing placeholder names ("field.dl_number") as the fields' own names. */
export function missingText(err: RenderError, names: Map<string, string>): string {
  const list = (err.missing ?? []).map((n) => names.get(n.replace(/^field\./, "")) ?? n);
  return list.length > 0 ? tdoc.missing(list.join(", ")) : err.message;
}
