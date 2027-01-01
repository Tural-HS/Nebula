// Inline cell editing helpers (ADR-0023), shared by the table and the bulk toolbar.

import type { ItemPatch } from "../api/hooks";
import type { FieldDefinition, FieldValue, Item, Member, Status, StatusCategory } from "../api/types";
import { fieldKey, isFieldColumn } from "./views";

export type InlineKind = "status" | "assignee" | "due_date" | "select" | "user" | "number" | "money" | "text" | "date" | "url" | "email" | "boolean" | "multi_select" | "long_text";

export interface InlineEdit {
  ws: string;
  project: string;
  /** Today in the workspace's time zone (for the optimistic overdue flag). */
  today: string;
  /** People who may be assigned in this project. */
  assignable: Member[];
  commit: (item: Item, patch: Omit<ItemPatch, "version">, optimistic: Item) => void;
  /** commit that resolves with the saved item (undefined when it failed), for a cell that reacts to it (ADR-0135). */
  commitSaved?: ((item: Item, patch: Omit<ItemPatch, "version">, optimistic: Item) => Promise<Item | undefined>) | undefined;
  /** Adds a choice to a field and returns its id (ADR-0090); absent when nobody here may. */
  addChoice?: ((key: string, label: string) => Promise<string>) | undefined;
  /** Admins add choices to any field; others only where the field allows it. */
  isAdmin?: boolean | undefined;
  /** Adds a status to the item type's workflow, open to every move (ADR-0138); admins only. */
  addStatus?: ((typeKey: string, name: string, category: StatusCategory) => Promise<Status>) | undefined;
}

/** Whether this list may add a choice to the field (ADR-0090). */
export function canAddChoice(edit: InlineEdit, def: FieldDefinition | undefined): boolean {
  return Boolean(edit.addChoice && def && !def.archived && (edit.isAdmin || def.options.member_choices));
}

/**
 * The editor a cell of a locked item gets (ADR-0026): while an approval is
 * pending, only assignee and due date may change, as in the item panel.
 */
export function lockedKind(item: Pick<Item, "approval">, kind: InlineKind | null): InlineKind | null {
  if (!item.approval) return kind;
  return kind === "assignee" || kind === "due_date" ? kind : null;
}

const FIELD_KINDS: Partial<Record<FieldDefinition["type"], InlineKind>> = {
  select: "select",
  user: "user",
  number: "number",
  money: "money",
  text: "text",
  date: "date",
  url: "url",
  email: "email",
  boolean: "boolean", // one click toggles, with undo (ADR-0050)
  multi_select: "multi_select", // a small dialog of check boxes (ADR-0084)
  long_text: "long_text", // a small dialog with a text area (ADR-0084)
};

/** Which editor a column gets, or null when it is not edited inline. */
export function inlineKind(col: string, fields: ReadonlyMap<string, FieldDefinition>): InlineKind | null {
  if (col === "status" || col === "assignee" || col === "due_date") return col;
  if (!isFieldColumn(col)) return null;
  const def = fields.get(fieldKey(col));
  // An auto-numbered field (ADR-0107) is never edited.
  return def && !def.archived && def.next_number == null && def.follows === undefined ? (FIELD_KINDS[def.type] ?? null) : null;
}

/** The text an input starts with for a field value. */
export function draftOf(v: FieldValue | undefined): string {
  if (v === null || v === undefined) return "";
  if (Array.isArray(v)) return v.join(",");
  return typeof v === "object" ? "" : String(v); // a formula error marker has no draft
}

/** Parses an input back to a field value; undefined means "not a valid value". */
export function parseDraft(kind: InlineKind, s: string): FieldValue | undefined {
  const v = s.trim();
  if (v === "") return null;
  if (kind === "number") {
    const n = Number(v.replace(",", "."));
    return Number.isFinite(n) ? n : undefined;
  }
  return v;
}


/**
 * Where a URL or e-mail cell links to, or null for anything else. Only
 * http(s) web links and mailto: are followed: a stored "javascript:" or
 * "data:" value stays plain text, so a cell can never run script.
 */
export function cellHref(def: Pick<FieldDefinition, "type"> | undefined, v: unknown): string | null {
  if (typeof v !== "string") return null;
  const s = v.trim();
  if (!s) return null;
  if (def?.type === "email") return /^[^\s@/:?&#]+@[^\s@/?&#]+$/.test(s) ? `mailto:${s}` : null;
  if (def?.type !== "url") return null;
  try {
    const u = new URL(s);
    return u.protocol === "http:" || u.protocol === "https:" ? u.href : null;
  } catch {
    return null;
  }
}
