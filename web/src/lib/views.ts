// Project page state: filters, table columns, sort and board grouping. The
// URL is the single source of truth, so every state (saved view or not) is a
// shareable link; a saved view (ADR-0014) is a named preset of this state.

import type { DueFilter, ItemFilters, ItemSort, ItemState, SlaFilter } from "../api/hooks";
import type { FieldDefinition, FieldValue, Member, SavedView, StatusCategory, ViewConfig } from "../api/types";
import { t } from "../i18n";
import { tv } from "../i18n-views";
import { activeLocale, type Locale } from "../i18n/locale";
import { tf } from "../i18n-formulas";
import { isAmount, isFormulaError, parseSort, valueType } from "./formula";
import { formatMoney, isMoneyValue } from "./money";
import { formatDate, formatDateTime } from "./format";
import type { GroupBy } from "./board";

export type Mode = "table" | "board" | "calendar";
export const MODES: readonly Mode[] = ["table", "board", "calendar"];

export interface PageState {
  mode: Mode;
  q: string;
  assignee: string; // "", "me", "none" or a user id
  due: DueFilter;
  status: string[]; // sorted status ids
  fields: Record<string, string>; // field key -> exact value
  columns: string[]; // table columns in order
  sort: ItemSort;
  group: GroupBy;
  /** The calendar's date field (ADR-0084): "" is the due date. */
  date: string;
  /** Pending approvals (ADR-0026). Part of the link, not of saved views. */
  approval: ApprovalFilter;
  /** Only items with an open blocker (ADR-0028). Part of the link, not of saved views. */
  blocked: boolean;
  /** SLA queue (ADR-0045). Part of the link, not of saved views. */
  sla: SlaFilter;
  /** Status category (ADR-0065): "" or todo/in_progress/done/canceled. */
  category: "" | StatusCategory;
  /** Active (""), the passive archive or both (ADR-0131). Part of the link, not of saved views. */
  state: ItemState;
}

export type ApprovalFilter = "" | "pending" | "mine";
const APPROVAL: readonly ApprovalFilter[] = ["pending", "mine"];
const SLA: readonly SlaFilter[] = ["breached", "at_risk"];
const CATEGORY: readonly StatusCategory[] = ["todo", "in_progress", "done", "canceled"];
const STATES: readonly ItemState[] = ["passive", "all"];

/** Built-in table columns; custom fields are "field.<key>". */
export const BUILTIN_COLUMNS = ["key", "title", "type", "status", "assignee", "due_date", "created_at", "updated_at", "doc_number"] as const;
export type BuiltinColumn = (typeof BUILTIN_COLUMNS)[number];
/** The table before saved views existed. */
export const DEFAULT_COLUMNS: readonly string[] = ["key", "title", "type", "status", "assignee", "updated_at"];
export const MAX_COLUMNS = 60;
/** Number columns whose totals one request may ask for (server: store.MaxSumFields). */
export const MAX_SUM_FIELDS = 10;

const DUE: readonly DueFilter[] = ["overdue", "today", "week", "month", "none"];
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const FIELD_KEY = /^[a-z][a-z0-9_]{0,62}$/;
// Every built-in column (BUILTIN_COLUMNS) or a field column.
const COLUMN = /^(key|title|type|status|assignee|due_date|created_at|updated_at|doc_number|field\.[a-z][a-z0-9_]{0,62})$/;

/** URL parameters that make up the page state (others, like item, are kept). */
const STATE_PARAMS = ["view", "q", "assignee", "due", "category", "status", "cols", "sort", "group", "date", "approval", "blocked", "sla", "state"];

export const isFieldColumn = (c: string) => c.startsWith("field.");
export const fieldKey = (c: string) => c.slice("field.".length);

const splitList = (v: string | null) => (v ? v.split(",").map((s) => s.trim()).filter(Boolean) : []);
const uniqSorted = (xs: string[]) => [...new Set(xs)].sort();

export function emptyState(): PageState {
  return { mode: "table", q: "", assignee: "", due: "", status: [], fields: {}, columns: [...DEFAULT_COLUMNS], sort: "number", group: "status", date: "", approval: "", blocked: false, sla: "", category: "", state: "" };
}

/** Reads the page state from the URL, ignoring anything malformed. */
export function readState(p: URLSearchParams): PageState {
  const s = emptyState();
  s.mode = MODES.find((m) => m !== "table" && m === p.get("view")) ?? "table";
  s.q = p.get("q") ?? "";
  const a = p.get("assignee") ?? "";
  if (a === "me" || a === "none" || UUID.test(a)) s.assignee = a;
  s.due = DUE.find((d) => d === p.get("due")) ?? "";
  s.status = uniqSorted(splitList(p.get("status")).filter((id) => UUID.test(id))).slice(0, 50);
  for (const [k, v] of p) {
    if (k.startsWith("field.") && FIELD_KEY.test(fieldKey(k)) && v !== "" && Object.keys(s.fields).length < 10) s.fields[fieldKey(k)] = v;
  }
  const cols = [...new Set(splitList(p.get("cols")).filter((c) => COLUMN.test(c)))].slice(0, MAX_COLUMNS);
  if (cols.length > 0) s.columns = cols;
  s.sort = parseSort(p.get("sort"));
  if (p.get("group") === "category") s.group = "category";
  const date = p.get("date") ?? "";
  if (s.mode === "calendar" && FIELD_KEY.test(date)) s.date = date;
  s.approval = APPROVAL.find((a) => a === p.get("approval")) ?? "";
  s.blocked = p.get("blocked") === "true";
  s.sla = SLA.find((x) => x === p.get("sla")) ?? "";
  s.category = CATEGORY.find((c) => c === p.get("category")) ?? "";
  s.state = STATES.find((x) => x === p.get("state")) ?? "";
  return s;
}

/** Writes the state into a copy of base, keeping unrelated parameters. */
export function writeState(s: PageState, base: URLSearchParams = new URLSearchParams()): URLSearchParams {
  const p = new URLSearchParams(base);
  for (const k of STATE_PARAMS) p.delete(k);
  for (const k of [...p.keys()]) if (k.startsWith("field.")) p.delete(k);
  if (s.mode !== "table") p.set("view", s.mode);
  if (s.q.trim()) p.set("q", s.q.trim());
  if (s.assignee) p.set("assignee", s.assignee);
  if (s.due) p.set("due", s.due);
  if (s.category) p.set("category", s.category);
  if (s.status.length > 0) p.set("status", uniqSorted(s.status).join(","));
  for (const k of Object.keys(s.fields).sort()) {
    const v = s.fields[k];
    if (v) p.set("field." + k, v);
  }
  if (!sameList(s.columns, DEFAULT_COLUMNS)) p.set("cols", s.columns.join(","));
  if (s.sort !== "number") p.set("sort", s.sort);
  if (s.group === "category") p.set("group", "category");
  if (s.mode === "calendar" && s.date) p.set("date", s.date);
  if (s.approval) p.set("approval", s.approval);
  if (s.blocked) p.set("blocked", "true");
  if (s.sla) p.set("sla", s.sla);
  if (s.state) p.set("state", s.state);
  return p;
}

/** True when the URL carries no page state at all (a bare ?saved=<id> link). */
export function hasState(p: URLSearchParams): boolean {
  return STATE_PARAMS.some((k) => p.has(k)) || [...p.keys()].some((k) => k.startsWith("field."));
}

const sameList = (a: readonly string[], b: readonly string[]) => a.length === b.length && a.every((x, i) => x === b[i]);

/** Equal states, used to tell whether the page still shows a saved view unchanged. */
export function sameState(a: PageState, b: PageState): boolean {
  return writeState(a).toString() === writeState(b).toString();
}

export function stateFromView(v: Pick<SavedView, "kind" | "config">): PageState {
  const f = v.config.filters;
  const s = emptyState();
  s.mode = v.kind;
  s.q = f.q ?? "";
  s.assignee = f.assignee ?? "";
  s.due = f.due ?? "";
  s.category = f.category ?? "";
  s.status = uniqSorted(f.status ?? []);
  s.fields = { ...(f.fields ?? {}) };
  if (v.config.columns.length > 0) s.columns = [...v.config.columns];
  s.sort = parseSort(v.config.sort);
  s.group = v.config.group_by === "category" ? "category" : "status";
  if (v.kind === "calendar" && v.config.date_field) s.date = v.config.date_field;
  return s;
}

export function viewFromState(s: PageState): { kind: Mode; config: ViewConfig } {
  const filters: ViewConfig["filters"] = {};
  if (s.q.trim()) filters.q = s.q.trim();
  if (s.assignee) filters.assignee = s.assignee;
  if (s.due) filters.due = s.due;
  if (s.category) filters.category = s.category;
  if (s.status.length > 0) filters.status = uniqSorted(s.status);
  if (Object.keys(s.fields).length > 0) filters.fields = { ...s.fields };
  return { kind: s.mode, config: { filters, columns: [...s.columns], sort: s.sort, group_by: s.group, ...(s.mode === "calendar" && s.date ? { date_field: s.date } : {}) } };
}

/** The list filters for the API (the debounced search replaces s.q). */
export function filtersOf(s: PageState, q: string): ItemFilters {
  return { q, assignee: s.assignee, due: s.due, ...(s.category ? { category: s.category } : {}), status: s.status, fields: s.fields, sort: s.sort, ...(s.approval ? { approval: s.approval } : {}), ...(s.blocked ? { blocked: true } : {}), ...(s.sla ? { sla: s.sla } : {}), ...(s.state ? { state: s.state } : {}) };
}

/**
 * Columns the table can show: unknown or archived fields (deleted since the
 * view was saved) are dropped, and the title is always there.
 */
export function visibleColumns(columns: readonly string[], fields: ReadonlyMap<string, FieldDefinition>): string[] {
  const out = columns.filter((c) => (isFieldColumn(c) ? fields.get(fieldKey(c))?.archived === false : (BUILTIN_COLUMNS as readonly string[]).includes(c)));
  if (!out.includes("title")) out.splice(out[0] === "key" ? 1 : 0, 0, "title");
  return out;
}

export function columnHeader(col: string, fields: ReadonlyMap<string, FieldDefinition>): string {
  if (isFieldColumn(col)) return fields.get(fieldKey(col))?.name ?? fieldKey(col);
  return tv.col[col as BuiltinColumn];
}

/** Number and money fields among the columns: these get a server-computed total (money: per currency). */
export function sumFields(columns: readonly string[], fields: ReadonlyMap<string, FieldDefinition>): string[] {
  return columns
    .filter((c) => {
      const f = isFieldColumn(c) ? fields.get(fieldKey(c)) : undefined;
      return isAmount(f) && !f?.archived;
    })
    .map(fieldKey)
    .slice(0, MAX_SUM_FIELDS);
}

/** Moves a column one place left (-1) or right (+1). */
export function moveColumn(columns: readonly string[], col: string, dir: -1 | 1): string[] {
  const i = columns.indexOf(col);
  const j = i + dir;
  if (i < 0 || j < 0 || j >= columns.length) return [...columns];
  const out = [...columns];
  [out[i], out[j]] = [out[j] ?? col, out[i] ?? col];
  return out;
}

/**
 * Moves a column next to another one (drag and drop): before the target, or
 * after it. Unknown columns, or a column dropped on itself, leave the order.
 */
export function placeColumn(columns: readonly string[], col: string, target: string, after: boolean): string[] {
  if (col === target || !columns.includes(col) || !columns.includes(target)) return [...columns];
  const out = columns.filter((c) => c !== col);
  const at = out.indexOf(target) + (after ? 1 : 0);
  out.splice(at, 0, col);
  return out;
}

// ---------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------

const NBSP = " ";

/** Digit grouping and decimal mark per UI language (ADR-0025). */
const NUMBER_STYLE: Record<Locale, { group: string; decimal: string }> = {
  az: { group: NBSP, decimal: "," }, // 1 234 567,5
  en: { group: ",", decimal: "." }, // 1,234,567.5
  tr: { group: ".", decimal: "," }, // 1.234.567,5
  ru: { group: NBSP, decimal: "," }, // 1 234 567,5
};

/**
 * Formats a decimal ("1234567.5", "-0.25", or a JS number) in the UI
 * language: "1 234 567,5" in Azerbaijani. Works on the text, so exact server
 * sums (numeric) are never rounded through a float.
 */
export function formatDecimal(v: string | number, locale: Locale = activeLocale()): string {
  const s = typeof v === "number" ? (Number.isFinite(v) ? numberText(v) : "") : v.trim();
  const m = /^(-?)(\d+)(?:\.(\d+))?$/.exec(s);
  if (!m) return s || "—";
  const [, sign = "", int = "", frac] = m;
  const { group, decimal } = NUMBER_STYLE[locale];
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, group);
  return sign + grouped + (frac ? decimal + frac : "");
}

// Plain notation for every number the API accepts (|v| <= 1e15), no "1e+21".
function numberText(n: number): string {
  const s = String(n);
  if (!/e/i.test(s)) return s;
  return n.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 });
}

/** A field value as text, by field type ("" when empty). */
// Units that are currencies show two decimals ("622,20 ₼" beside "1 315,00 ₼").
const CURRENCY_UNITS = new Set(["₼", "AZN", "USD", "$", "EUR", "€", "RUB", "₽", "TRY", "₺", "GBP", "£"]);

/** Two decimals for a currency unit, else the number as given. */
export function amountText(v: string | number, def: FieldDefinition | undefined): string {
  const unit = def?.type === "number" ? def.options.unit : undefined;
  if (unit && CURRENCY_UNITS.has(unit.toUpperCase()) && Number.isFinite(Number(v))) return formatDecimal(Number(v).toFixed(2));
  return formatDecimal(v);
}

/** A number with its field's display unit ("2 665 ₼"); a no-break space keeps them together. */
export function withUnit(text: string, def: FieldDefinition | undefined): string {
  const unit = def?.type === "number" ? def.options.unit : undefined;
  return unit ? `${text}\u00a0${unit}` : text;
}

export function formatFieldValue(def: FieldDefinition | undefined, v: FieldValue | undefined, members: ReadonlyMap<string, Member>): string {
  if (v === null || v === undefined || v === "") return "";
  if (isFormulaError(v)) return tf.errors[v.error] ?? "#" + v.error;
  if (isMoneyValue(v)) return def?.type === "money" ? formatMoney(v) : `${v.amount} ${v.currency}`;
  if (!def) return Array.isArray(v) ? v.join(", ") : String(v);
  const label = (id: string) => def.options.choices?.find((c) => c.id === id)?.label ?? "?";
  switch (valueType(def)) {
    case "number":
      return typeof v === "number" ? withUnit(amountText(v, def), def) : String(v);
    case "money":
      return ""; // not in the stored form
    case "date":
      return typeof v === "string" ? formatDate(v) : String(v);
    case "datetime":
      return typeof v === "string" ? formatDateTime(v) : String(v);
    case "boolean":
      return v === true ? t.yes : v === false ? t.no : String(v);
    case "select":
      return typeof v === "string" ? label(v) : String(v);
    case "multi_select":
      return Array.isArray(v) ? v.map(label).join(", ") : String(v);
    case "user":
      return typeof v === "string" ? (members.get(v)?.display_name ?? "…") : String(v);
    default:
      return Array.isArray(v) ? v.join(", ") : String(v);
  }
}

/**
 * What a link without page state shows: its saved view, or the project's
 * default view (ADR-0014). The page writes that state into the URL only after
 * its first render, so it is worked out here for the render itself: the
 * plain "all items" table never appears for a moment. null: the views are
 * still loading and it is not known yet.
 */
export function openingParams(
  raw: URLSearchParams,
  o: { inPage: boolean; loading: boolean; views: readonly SavedView[] | undefined; defaultViewId: string | null | undefined },
): URLSearchParams | null {
  if (hasState(raw)) return raw;
  const saved = raw.get("saved");
  // The page's own bare URL is "all items"; one with an open item is left to the page.
  if (!saved && (o.inPage || raw.has("item"))) return raw;
  if (o.loading) return null;
  const v = o.views?.find((x) => x.id === (saved ?? o.defaultViewId));
  if (!v) return raw;
  const next = writeState(stateFromView(v), raw);
  next.set("saved", v.id);
  return next;
}
