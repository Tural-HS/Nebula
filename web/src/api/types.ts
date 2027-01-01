import type { Debt } from "../lib/debt";

// Types mirror the Go API (internal/store). Keep in sync when the API changes.

export type Role = "guest" | "member" | "admin" | "owner";
export type StatusCategory = "todo" | "in_progress" | "done" | "canceled";

export interface Me {
  id: string;
  email: string;
  display_name: string;
}

export interface Workspace {
  id: string;
  slug: string;
  name: string;
  role: Role;
  created_at: string;
  /** IANA zone that defines "today" for due dates and digests. */
  timezone: string;
  /** Local hour of the daily overdue digest; null = off. */
  overdue_digest_hour: number | null;
  /** Minute of the digest hour (ADR-0059). */
  overdue_digest_minute?: number;
  /** Send the digest on the calendar's days off too (ADR-0068). */
  overdue_digest_days_off?: boolean;
  /** Chat messages of the night wait for the digest time (ADR-0085). */
  night_chat_hold?: boolean;
  /** Accent colour key (lib/accent.ts, ADR-0035, migration 00028); null = the
   * Nebula teal. Optional so an older API (without the field) hides the picker. */
  accent?: string | null;
  /** Project ids shown as links on every member's home page (ADR-0053,
   * migration 00039), in order. Optional: an older API hides the picker. */
  home_projects?: string[];
  /** Archived: read-only and hidden from lists (ADR-0039); null = active. */
  archived_at?: string | null;
  /** Permanent deletion requested; the purge is running. */
  deleting?: boolean;
}

export interface Member {
  user_id: string;
  email: string;
  display_name: string;
  role: Role;
}

export interface Project {
  id: string;
  key: string;
  name: string;
  description: string | null;
  created_at: string;
  updated_at: string;
  /** "private": only project members and workspace admins see it (ADR-0013). */
  visibility: "workspace" | "private";
  /** The shared view the project opens with; null: all items. */
  default_view_id: string | null;
  /** The item type new items get (ADR-0087); null: the most common loaded type. */
  default_type_id?: string | null;
  /** Archived: hidden and read-only (ADR-0039); null = active. */
  archived_at?: string | null;
  /** Permanent deletion requested; the purge is running. */
  deleting?: boolean;
  /** Cancel on the creation day only, never delete; cancelled items shown to admins only (ADR-0110). */
  strict_cancel?: boolean;
}

export interface ProjectMember {
  user_id: string;
  display_name: string;
  email: string;
  role: Role;
  added_at: string;
}

export interface Status {
  id: string;
  name: string;
  category: StatusCategory;
}

export interface ItemTypeField {
  key: string;
  required: boolean;
  position: number;
}

export interface ItemType {
  id: string;
  key: string;
  name: string;
  icon: string | null;
  workflow_id: string;
  statuses: Status[];
  fields: ItemTypeField[];
  /** Its sub-items show only on the parent's card (ADR-0099). */
  card_only: boolean;
}

export type FieldType =
  | "text" | "long_text" | "number" | "date" | "datetime" | "boolean"
  | "select" | "multi_select" | "user" | "url" | "email" | "formula" | "money";

export interface Choice {
  id: string;
  label: string;
  color?: string | null;
  archived?: boolean;
}

export interface FieldDefinition {
  id: string;
  key: string;
  name: string;
  type: FieldType;
  /** unit: number fields only, a display suffix such as "₼". */
  options: { choices?: Choice[]; formula?: FormulaOptions; money?: MoneyOptions; unit?: string; /** Members may add choices while editing (ADR-0090). */ member_choices?: boolean; /** Yes/no fields: a green badge on calendar cards while ticked (ADR-0105). */ card_badge?: boolean; /** Date fields: a new item gets today unless a date is given (ADR-0112). */ default_today?: boolean; /** Admins hear when a person changes it (ADR-0149). */ notify_admins?: boolean };
  archived: boolean;
  /** Auto-numbered number fields only (ADR-0107): the value the next new item gets; the field is read-only. */
  next_number?: number;
  /** Set by the page (ADR-0160): the key of the project this field follows; it is changed there. */
  follows?: string;
}

/** options.formula of a formula field (ADR-0030); all but expression/scale are derived by the server. */
export interface FormulaOptions {
  expression: string;
  /** Decimal places of a number result. */
  scale?: number;
  /** ADR-0089: the project @link_overdue reads, matched on a text/number field. */
  link?: { project: string; match: string; project_id?: string };
  /** ADR-0089: [green max, yellow max] of a number result; above is red. */
  bands?: [number, number];
  result_type: "number" | "date" | "boolean";
  refs: string[];
  volatile?: boolean;
  calendar?: boolean;
}

/** options.money of a money field (ADR-0044). The scale is fixed at creation. */
export interface MoneyOptions {
  currencies: string[];
  default_currency: string;
  scale: number;
}

/** A money value: exact decimal text with the field's scale and an ISO 4217 code. */
export interface MoneyValue {
  amount: string;
  currency: string;
}

/** A formula value that could not be computed, e.g. {"error": "division_by_zero"}. */
export interface FormulaErrorValue {
  error: string;
}

export type FieldValue = string | number | boolean | string[] | FormulaErrorValue | MoneyValue | null;

/** POST /fields/formula-preview. */
export interface FormulaPreview {
  valid: boolean;
  error?: { position: number; message: string };
  result_type?: FormulaOptions["result_type"];
  refs?: string[];
  volatile: boolean;
  calendar: boolean;
  value: FieldValue;
  item?: string;
}

export type SlaState = "on_track" | "at_risk" | "breached" | "met";

export interface ItemSla {
  state: SlaState;
  started_at: string | null;
  response_due: string | null;
  resolution_due: string | null;
  responded_at: string | null;
  resolved_at: string | null;
}

export interface SlaPolicy {
  response_days: number | null;
  resolution_days: number | null;
  since: string | null;
}

export interface Item {
  id: string;
  key: string;
  number: number;
  project_id: string;
  type: { id: string; key: string; name: string };
  status: Status;
  title: string;
  description: string | null;
  assignee_id: string | null;
  reporter_id: string | null;
  fields: Record<string, FieldValue>;
  /** YYYY-MM-DD in the workspace's time zone. */
  due_date: string | null;
  /** Past due and not done/canceled, computed by the server. */
  overdue: boolean;
  /** The parent item (ADR-0021); null for a top-level item. */
  parent?: ItemParent | null;
  /** Live subtasks; done counts done and canceled ones. */
  subtasks?: SubtaskSummary;
  /** The pending approval request (ADR-0026); null when none. */
  approval?: PendingApproval | null;
  /** An open item the viewer can see blocks this one (ADR-0028); list responses only. */
  blocked?: boolean;
  /** Day (YYYY-MM-DD) each true yes/no field was last ticked, from the audit log (ADR-0105); list responses only. */
  ticked_on?: Record<string, string>;
  /** What a late payment item owes by month (ADR-0159); absent when nothing is late. */
  debt?: Debt | null;
  /** SLA clock (ADR-0045); null when the project has no SLA policy. */
  sla?: ItemSla | null;
  /** Out of the working lists and the scheduler (ADR-0131). */
  passive?: boolean;
  /** When it was made passive; null while active. */
  passive_at?: string | null;
  /** An issued document's number (ADR-0140); absent otherwise. */
  doc_number?: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  /** Set only on the response of an edit that recorded a payment (ADR-0135). */
  payment?: { event_id: number } | undefined;
}

export interface ViewConfig {
  filters: {
    q?: string;
    assignee?: string;
    due?: "" | "overdue" | "today" | "week" | "month" | "none";
    category?: StatusCategory;
    status?: string[];
    fields?: Record<string, string>;
  };
  columns: string[];
  /** "number", "due", "title"/"-title" (ADR-0063) or a field sort: "field.<key>" / "-field.<key>" (ADR-0030). */
  sort: string;
  group_by: "status" | "category";
  /** A calendar's date field (ADR-0084); absent: the due date. */
  date_field?: string;
}

/** A saved view (ADR-0014): personal (owner only) or shared with the project. */
export interface SavedView {
  id: string;
  project_id: string;
  owner_id: string;
  name: string;
  kind: "table" | "board" | "calendar";
  shared: boolean;
  config: ViewConfig;
  /** The caller may rename, change or delete it. */
  can_edit: boolean;
  created_at: string;
  updated_at: string;
}

/**
 * Totals of number fields over the whole filtered list; sum is an exact
 * decimal string. Money fields have no sum but one total per currency.
 */
export type FieldSums = Record<string, { sum?: string; count: number; currencies?: { currency: string; sum: string; count: number }[] }>;

export interface ItemPage {
  items: Item[];
  next_cursor: string | null;
}

export const ROLE_RANK: Record<Role, number> = { guest: 0, member: 1, admin: 2, owner: 3 };

export function roleAtLeast(role: Role | undefined, min: Role): boolean {
  return role !== undefined && ROLE_RANK[role] >= ROLE_RANK[min];
}

export interface PersonRef {
  id: string;
  display_name: string;
}

export interface Comment {
  id: string;
  item_id: string;
  author: PersonRef | null;
  body: string | null; // null when deleted
  mentions: string[];
  edited: boolean;
  deleted: boolean;
  /** Written by Nebula itself, e.g. a document warning (ADR-0134); absent before v0.4.110. */
  system?: boolean;
  created_at: string;
  updated_at: string;
}

export interface CommentPage {
  comments: Comment[];
  next_cursor: string | null;
}

export interface Activity {
  id: number;
  action: string;
  entity_type: string;
  entity_id: string;
  actor: PersonRef | null; // null for automation/system
  source: "user" | "automation" | "system" | "import";
  automation_rule_id: string | null;
  data: Record<string, unknown>;
  occurred_at: string;
}

export interface ActivityPage {
  activity: Activity[];
  next_before: number | null;
}

export interface ItemParent {
  key: string;
  number: number;
  title: string;
}

export interface SubtaskSummary {
  count: number;
  done: number;
}

/** Summary of an item's open approval request (ADR-0026). */
export interface PendingApproval {
  id: string;
  to_status: Status;
  requested_by: string;
  approvals: number;
  min_approvals: number;
  /** ADR-0034: the decision deadline (workspace-local date) and whether it passed. */
  due_on?: string | null;
  overdue?: boolean;
}

/** A status the item can move to next; requires_approval means via a request. */
export interface TransitionTarget extends Status {
  requires_approval?: boolean;
}
