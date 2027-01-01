import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { api, path } from "./client";
import type { ActivityPage, Choice, Comment, CommentPage, FieldDefinition, FieldSums, FieldValue, Item, ItemPage, ItemType, Me, Member, Project, ProjectMember, Status, StatusCategory, TransitionTarget, Workspace } from "./types";
import type { CreateWorkspaceBody } from "../lib/workspaceKinds";

export const keys = {
  me: ["me"] as const,
  workspaces: ["workspaces"] as const,
  workspace: (ws: string) => ["ws", ws] as const,
  members: (ws: string) => ["ws", ws, "members"] as const,
  projects: (ws: string) => ["ws", ws, "projects"] as const,
  itemTypes: (ws: string) => ["ws", ws, "item-types"] as const,
  fields: (ws: string) => ["ws", ws, "fields"] as const,
  items: (ws: string, project: string) => ["ws", ws, "p", project, "items"] as const,
  item: (ws: string, project: string, n: number) => ["ws", ws, "p", project, "item", n] as const,
  /** Every single-item query of a project (keys.item and what lives under it). */
  itemPrefix: (ws: string, project: string) => ["ws", ws, "p", project, "item"] as const,
  transitions: (ws: string, project: string, n: number) => ["ws", ws, "p", project, "item", n, "transitions"] as const,
};

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: () => api<Me>("GET", "/me") });

export const useWorkspaces = () =>
  useQuery({ queryKey: keys.workspaces, queryFn: async () => (await api<{ workspaces: Workspace[] }>("GET", "/workspaces")).workspaces });

export const useWorkspace = (ws: string) =>
  // Layout-wide callers (the archived banner) pass "" outside a workspace.
  useQuery({ queryKey: keys.workspace(ws), queryFn: () => api<Workspace>("GET", path`/workspaces/${ws}`), enabled: ws !== "" });

export const useMembers = (ws: string) =>
  useQuery({
    queryKey: keys.members(ws),
    queryFn: async () => (await api<{ members: Member[] }>("GET", path`/workspaces/${ws}/members`)).members,
    staleTime: 60_000,
  });

/** Sets or clears the view a project opens with (admin+). */
export function useSetDefaultView(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string | null) => api<Project>("PATCH", path`/workspaces/${ws}/projects/${project}`, { default_view_id: id }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects(ws) }),
  });
}

export const useProjects = (ws: string) =>
  useQuery({
    queryKey: keys.projects(ws),
    queryFn: async () => (await api<{ projects: Project[] }>("GET", path`/workspaces/${ws}/projects`)).projects,
  });

export const useProjectMembers = (ws: string, project: string, enabled = true) =>
  useQuery({
    enabled,
    queryKey: ["ws", ws, "p", project, "members"],
    queryFn: async () => (await api<{ members: ProjectMember[] }>("GET", path`/workspaces/${ws}/projects/${project}/members`)).members,
  });

/**
 * Workspace members who can see the project: everyone for a workspace
 * project; for a private one, its members plus workspace admins. Assignee
 * pickers and @mentions offer only these people (the server enforces it).
 */
export function useAssignable(ws: string, project: string): Member[] {
  const members = useMembers(ws);
  const projects = useProjects(ws);
  const isPrivate = projects.data?.find((p) => p.key === project)?.visibility === "private";
  const projectMembers = useProjectMembers(ws, project, isPrivate);
  return assignable(members.data ?? [], isPrivate, projectMembers.data ?? []);
}

export function assignable(members: readonly Member[], isPrivate: boolean, projectMembers: readonly { user_id: string }[]): Member[] {
  if (!isPrivate) return [...members];
  const inProject = new Set(projectMembers.map((m) => m.user_id));
  return members.filter((m) => m.role === "admin" || m.role === "owner" || inProject.has(m.user_id));
}

export const useItemTypes = (ws: string) =>
  useQuery({
    queryKey: keys.itemTypes(ws),
    queryFn: async () => (await api<{ item_types: ItemType[] }>("GET", path`/workspaces/${ws}/item-types`)).item_types,
    staleTime: 60_000,
  });

/** Adds a choice to a select field while editing an item (ADR-0090); the field cache takes the returned definition. */
export function useAddChoice(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { key: string; label: string }) =>
      api<{ choice: Choice; field: FieldDefinition }>("POST", path`/workspaces/${ws}/fields/${v.key}/choices`, { label: v.label }),
    onSuccess: ({ field }) => {
      qc.setQueryData<FieldDefinition[]>(keys.fields(ws), (old) => old?.map((f) => (f.key === field.key ? field : f)));
    },
  });
}

/**
 * An admin adds a status to a workflow from the table (ADR-0138): open to
 * every move, selected right away. Item types, workflows and the cached
 * transition lists are refreshed.
 */
export function useAddOpenStatus(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: { wf: string; name: string; category: StatusCategory }): Promise<Status> => {
      const wf = await api<{ statuses: Status[] }>("POST", path`/workspaces/${ws}/workflows/${v.wf}/statuses`,
        { name: v.name, category: v.category, open: true });
      const st = wf.statuses.find((s) => s.name === v.name.trim());
      if (!st) throw new Error("status not returned");
      return { id: st.id, name: st.name, category: st.category };
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.itemTypes(ws) });
      void qc.invalidateQueries({ queryKey: ["ws", ws, "workflows"] });
      void qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === "ws" && q.queryKey[1] === ws && q.queryKey.at(-1) === "transitions" });
    },
  });
}

export const useFields = (ws: string) =>
  useQuery({
    queryKey: keys.fields(ws),
    queryFn: async () => (await api<{ fields: FieldDefinition[] }>("GET", path`/workspaces/${ws}/fields`)).fields,
    staleTime: 60_000,
  });

export type DueFilter = "" | "overdue" | "today" | "week" | "month" | "none";
/** Built-in sorts, or a field sort (ADR-0030): "field.<key>" ascending, "-field.<key>" descending. */
export type ItemSort = "number" | "due" | "title" | "-title" | `field.${string}` | `-field.${string}`;

export interface ItemFilters {
  /** Status category (ADR-0065). */
  category?: StatusCategory;
  q: string;
  /** "", "me", "none" or a user id. */
  assignee: string;
  due?: DueFilter;
  status?: readonly string[];
  fields?: Readonly<Record<string, string>>;
  sort?: ItemSort;
  /** Inclusive due-date window (calendar view), YYYY-MM-DD. */
  dueFrom?: string;
  dueTo?: string;
  /** Only subtasks of this item number (ADR-0021). */
  parent?: number;
  /** Pending approvals (ADR-0026): any open request, or ones the viewer may decide. */
  approval?: "" | "pending" | "mine";
  /** Only items with an open blocker the viewer can see (ADR-0028). */
  blocked?: boolean;
  /** Open SLA targets past due or in their last quarter (ADR-0045). */
  sla?: SlaFilter;
  /** Active items (the default), the archive of passive ones, or both (ADR-0131). */
  state?: ItemState;
}

export type ItemState = "" | "passive" | "all";

export type SlaFilter = "" | "breached" | "at_risk";

const PAGE_SIZE = 100;

export function itemsQueryString(f: ItemFilters, cursor: string | null): string {
  const p = new URLSearchParams({ limit: String(PAGE_SIZE) });
  if (f.q.trim()) p.set("q", f.q.trim());
  if (f.assignee) p.set("assignee", f.assignee);
  if (f.due) p.set("due", f.due);
  if (f.category) p.set("category", f.category);
  if (f.status && f.status.length > 0) p.set("status", f.status.join(","));
  for (const [k, v] of Object.entries(f.fields ?? {}).sort(([a], [b]) => a.localeCompare(b))) p.set("field." + k, v);
  if (f.sort && f.sort !== "number") p.set("sort", f.sort);
  if (f.dueFrom) p.set("due_from", f.dueFrom);
  if (f.dueTo) p.set("due_to", f.dueTo);
  if (f.parent) p.set("parent", String(f.parent));
  if (f.approval) p.set("approval", f.approval);
  if (f.blocked) p.set("blocked", "true");
  if (f.sla) p.set("sla", f.sla);
  if (f.state) p.set("state", f.state);
  if (cursor) p.set("cursor", cursor);
  return p.toString();
}

export const useItems = (ws: string, project: string, filters: ItemFilters, enabled = true) =>
  useInfiniteQuery({
    enabled,
    queryKey: [...keys.items(ws, project), filters],
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) =>
      api<ItemPage>("GET", path`/workspaces/${ws}/projects/${project}/items` + "?" + itemsQueryString(filters, pageParam)),
    getNextPageParam: (last) => last.next_cursor,
    // A new filter keeps the current rows on screen until the answer comes
    // (typing in a column filter must not flash a spinner and close the
    // menu), but never another project's rows.
    placeholderData: (prev, prevQuery) =>
      prevQuery?.queryKey[1] === ws && prevQuery.queryKey[3] === project ? prev : undefined,
  });

const COLUMN_PAGE = 50;

/** One board column: items in any of the given statuses, newest first, paged.
 *  The key lives under keys.items, so every item mutation refreshes it. */
export const useColumnItems = (ws: string, project: string, filters: ItemFilters, statusIds: readonly string[]) =>
  useInfiniteQuery({
    enabled: statusIds.length > 0,
    queryKey: [...keys.items(ws, project), "column", statusIds, filters],
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams(itemsQueryString(filters, pageParam));
      p.set("limit", String(COLUMN_PAGE));
      p.set("status", statusIds.join(",")); // the column's statuses, already narrowed to the filter
      return api<ItemPage>("GET", path`/workspaces/${ws}/projects/${project}/items` + "?" + p.toString());
    },
    getNextPageParam: (last) => last.next_cursor,
  });

/** Item counts per status for the current filters (board column sizes). */
export const useItemCounts = (ws: string, project: string, filters: ItemFilters, enabled = true) =>
  useQuery({
    enabled,
    queryKey: [...keys.items(ws, project), "counts", filters],
    queryFn: () =>
      api<{ by_status: Record<string, number>; total: number }>(
        "GET",
        path`/workspaces/${ws}/projects/${project}/items/counts` + "?" + itemsQueryString(filters, null),
      ),
  });

/** Quick-filter counts (ADR-0035): one request for all presets. */
export interface QueueCounts {
  all: number;
  mine: number;
  overdue: number;
  approval: number;
  blocked: number;
  week: number;
  sla_breached: number;
  sla_at_risk: number;
  /** ADR-0065 */
  todo?: number;
  done?: number;
  month?: number;
}

/**
 * The list's search, status and field filters apply to every count; the
 * presets set assignee, due, approval and blocked themselves, so those are
 * left out of the request (and of the cache key).
 */
export const useQueueCounts = (ws: string, project: string, filters: ItemFilters, enabled = true) => {
  const base: ItemFilters = { q: filters.q, assignee: "", ...(filters.status ? { status: filters.status } : {}), ...(filters.fields ? { fields: filters.fields } : {}), ...(filters.state ? { state: filters.state } : {}) };
  return useQuery({
    enabled,
    queryKey: [...keys.items(ws, project), "queue-counts", base],
    queryFn: () => api<QueueCounts>("GET", path`/workspaces/${ws}/projects/${project}/items/queue-counts` + "?" + itemsQueryString(base, null)),
    placeholderData: keepPreviousData,
  });
};

/** Totals of number fields over every item matching the filters (the table's sum row). */
export const useItemSums = (ws: string, project: string, filters: ItemFilters, fields: readonly string[]) =>
  useQuery({
    enabled: fields.length > 0,
    queryKey: [...keys.items(ws, project), "sums", filters, fields],
    queryFn: async () => {
      const p = new URLSearchParams(itemsQueryString(filters, null));
      p.delete("limit");
      p.delete("sort");
      p.set("fields", fields.join(","));
      return (await api<{ sums: FieldSums }>("GET", path`/workspaces/${ws}/projects/${project}/items/sums` + "?" + p.toString())).sums;
    },
  });

/** The table footer: sums of the amount columns (maybe none) and how many
 * items match the filters, in one request. */
export const useItemTotals = (ws: string, project: string, filters: ItemFilters, fields: readonly string[], enabled = true) =>
  useQuery({
    enabled,
    queryKey: [...keys.items(ws, project), "totals", filters, fields],
    queryFn: async () => {
      const p = new URLSearchParams(itemsQueryString(filters, null));
      p.delete("limit");
      p.delete("sort");
      if (fields.length > 0) p.set("fields", fields.join(","));
      return api<{ sums: FieldSums; count?: number }>("GET", path`/workspaces/${ws}/projects/${project}/items/sums` + "?" + p.toString());
    },
    placeholderData: keepPreviousData,
  });

export const useItem = (ws: string, project: string, n: number | null) =>
  useQuery({
    queryKey: keys.item(ws, project, n ?? 0),
    queryFn: () => api<Item>("GET", path`/workspaces/${ws}/projects/${project}/items/${n ?? 0}`),
    enabled: n !== null,
  });

export const useTransitions = (ws: string, project: string, n: number | null) =>
  useQuery({
    queryKey: keys.transitions(ws, project, n ?? 0),
    queryFn: async () =>
      (await api<{ statuses: TransitionTarget[] }>("GET", path`/workspaces/${ws}/projects/${project}/items/${n ?? 0}/transitions`)).statuses,
    enabled: n !== null,
  });

export interface ItemPatch {
  version: number;
  title?: string;
  description?: string | null;
  status_id?: string;
  assignee_id?: string | null;
  due_date?: string | null;
  fields?: Record<string, FieldValue>;
  /** Parent item number or key; null makes the item top-level. */
  parent?: number | string | null;
}

/**
 * Rules run a moment after a change, on the server (ADR-0147): a status a
 * rule sets (back from "Tamamlandı" when "Ödədi" is taken off, or to it when
 * ticked) reaches the page only if it looks again. The lists, the calendar
 * and the item are read again shortly after each edit.
 */
export const RULE_REFRESH_MS = [1500, 4000, 10_000] as const;

export function refreshAfterRules(qc: QueryClient, ws: string, project: string, n?: number) {
  for (const ms of RULE_REFRESH_MS) {
    setTimeout(() => {
      void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
      if (n !== undefined) void qc.invalidateQueries({ queryKey: keys.item(ws, project, n) });
    }, ms);
  }
}

export function useUpdateItem(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ n, patch }: { n: number; patch: ItemPatch }) =>
      api<Item>("PATCH", path`/workspaces/${ws}/projects/${project}/items/${n}`, patch),
    onSuccess: (item) => {
      qc.setQueryData(keys.item(ws, project, item.number), item);
    },
    onSettled: (item, _e, vars) => {
      void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
      void qc.invalidateQueries({ queryKey: keys.item(ws, project, vars.n) });
      // A subtask's status or parent changes its parents' progress (ADR-0021).
      if (item?.parent || vars.patch.parent !== undefined) void qc.invalidateQueries({ queryKey: keys.itemPrefix(ws, project) });
      if (item) refreshAfterRules(qc, ws, project, vars.n);
    },
  });
}

export interface NewItem {
  title: string;
  type?: string;
  assignee_id?: string | null;
  due_date?: string | null;
  description?: string | null;
  fields?: Record<string, FieldValue>;
  parent?: number | string;
}

export function useCreateItem(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: NewItem) => api<Item>("POST", path`/workspaces/${ws}/projects/${project}/items`, body),
    onSuccess: async (item) => {
      if (item.parent) await qc.invalidateQueries({ queryKey: keys.item(ws, project, item.parent.number) });
      await qc.invalidateQueries({ queryKey: keys.items(ws, project) });
    },
  });
}

export function useDeleteItem(ws: string, project: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (n: number) => api<undefined>("DELETE", path`/workspaces/${ws}/projects/${project}/items/${n}`),
    onSuccess: async () => {
      // Its parent's progress and its subtasks' parent links change too.
      await qc.invalidateQueries({ queryKey: keys.itemPrefix(ws, project) });
      await qc.invalidateQueries({ queryKey: keys.items(ws, project) });
    },
  });
}

export function useCreateWorkspace() {
  const qc = useQueryClient();
  return useMutation({
    /** kind: team template, ADR-0033 (omitted = general). */
    mutationFn: (body: CreateWorkspaceBody) => api<Workspace>("POST", "/workspaces", body),
    // The home page's workspace cards (ADR-0037) come from /me/home.
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: keys.workspaces }), qc.invalidateQueries({ queryKey: ["home"] })]),
  });
}

export function useCreateProject(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      key: string; name: string; description?: string; visibility?: Project["visibility"];
      /** Copy setup from an existing project (ADR-0020). */
      template?: { from: string; members: boolean; recurrences: boolean; views: boolean };
    }) =>
      api<Project>("POST", path`/workspaces/${ws}/projects`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects(ws) }),
  });
}

// ---------------------------------------------------------------------------
// Comments and activity
// ---------------------------------------------------------------------------

export const collabKeys = {
  comments: (ws: string, project: string, n: number) => ["ws", ws, "p", project, "item", n, "comments"] as const,
  activity: (ws: string, project: string, n: number) => ["ws", ws, "p", project, "item", n, "activity"] as const,
};

export const useComments = (ws: string, project: string, n: number) =>
  useInfiniteQuery({
    queryKey: collabKeys.comments(ws, project, n),
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) =>
      api<CommentPage>(
        "GET",
        path`/workspaces/${ws}/projects/${project}/items/${n}/comments` + "?limit=50" + (pageParam ? "&cursor=" + encodeURIComponent(pageParam) : ""),
      ),
    getNextPageParam: (last) => last.next_cursor,
  });

export const useActivity = (ws: string, project: string, n: number) =>
  useInfiniteQuery({
    queryKey: collabKeys.activity(ws, project, n),
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      api<ActivityPage>(
        "GET",
        path`/workspaces/${ws}/projects/${project}/items/${n}/activity` + "?limit=50" + (pageParam ? `&before=${String(pageParam)}` : ""),
      ),
    getNextPageParam: (last) => last.next_before ?? undefined,
  });

function useInvalidateCollab(ws: string, project: string, n: number) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: collabKeys.comments(ws, project, n) });
    void qc.invalidateQueries({ queryKey: collabKeys.activity(ws, project, n) });
    // Commenting and mentioning make people watchers (ADR-0028).
    void qc.invalidateQueries({ queryKey: [...keys.item(ws, project, n), "watchers"] });
  };
}

export function useCommentMutations(ws: string, project: string, n: number) {
  const invalidate = useInvalidateCollab(ws, project, n);
  const base = path`/workspaces/${ws}/projects/${project}/items/${n}/comments`;
  return {
    create: useMutation({
      mutationFn: (body: string) => api<Comment>("POST", base, { body }),
      onSuccess: invalidate,
    }),
    update: useMutation({
      mutationFn: ({ id, body }: { id: string; body: string }) => api<Comment>("PATCH", base + path`/${id}`, { body }),
      onSuccess: invalidate,
    }),
    remove: useMutation({
      mutationFn: (id: string) => api<undefined>("DELETE", base + path`/${id}`),
      onSuccess: invalidate,
    }),
  };
}

/** A project's item rules (ADR-0061): complete fields and late (overdue-coloured) fields. */
export interface ProjectRules {
  complete_fields: string[];
  late_fields: string[];
  /** Summary bar above the table (ADR-0064). */
  summary?: SummaryItem[];
  /** Quick-filter counters shown, in order; empty = default (ADR-0065). */
  queues?: string[];
  /** Monthly report panel (ADR-0066); null = none. */
  report?: ReportConfig | null;
  /** Dates announced ahead of time (ADR-0069). */
  reminders?: ReminderRule[];
  /** Whose viewers get the reminders; null = this project. */
  remind_project?: string | null;
  /** Year tabs above the table (ADR-0075); null = none. */
  periods?: PeriodsConfig | null;
  /** One message a day with all reminders goes here (ADR-0070); null = no email. */
  remind_email?: string | null;
  /** All of the project's mail goes only to remind_email, right away, never to the workspace's notification address (ADR-0129). */
  mail_only?: boolean;
  /** Days after the due date that are not late for risk (ADR-0120); null = 3. */
  grace_days?: number | null;
  /** "month": the counters count this month's list (ADR-0069). */
  queue_scope?: "" | "month";
  /** Boolean fields announced every day until ticked (ADR-0133); null = none. */
  flag_reminder?: FlagReminder | null;
  /** Fields a phone's list card shows, in order (ADR-0153); empty = the view's first columns. */
  card_fields?: string[];
  /** Fields whose values come from another project (ADR-0160); set by the server. */
  followed?: { key: string; project: string }[];
}

/** Daily reminder of unticked boolean fields (ADR-0133). */
export interface FlagReminder {
  fields: string[];
  /** Who gets the in-app notification: the item's assignee, or the viewers like date reminders. */
  notify: "assignee" | "viewers";
}

/** A date field announced `days` before its date (ADR-0069). */
/** Year tabs above the table (ADR-0075): period items of another project. */
export interface PeriodsConfig {
  project: string;
  group_field: string;
  columns: string[];
  /** Row columns overlaid with a period field per year (ADR-0077). */
  map?: { field: string; group: string; from: string }[];
  /** The row feeds its period items; the table shows the row (ADR-0080). */
  sync?: boolean;
  /** With sync: the period's end date field. */
  end?: string;
  /** With sync and end: the next period starts `days` before the end (ADR-0143). */
  advance?: { days: number; start?: string; keep?: string[]; status?: string; pending?: string } | null;
}

export interface PeriodCell {
  row: number;
  year: number;
  group: string;
  project_key: string;
  number: number;
  category: string;
  version: number;
  fields: Record<string, FieldValue>;
}

export interface PeriodTable {
  config: PeriodsConfig | null;
  years: number;
  cells: PeriodCell[];
}

export function usePeriodTable(ws: string, project: string, enabled: boolean) {
  return useQuery({
    queryKey: ["ws", ws, "p", project, "periods"],
    queryFn: () => api<PeriodTable>("GET", path`/workspaces/${ws}/projects/${project}/periods`),
    enabled,
    staleTime: 30_000,
  });
}

export interface ReminderRule {
  /** A date field's key, or "due_date": the item's own due date (ADR-0124). */
  field: string;
  days: number;
  /** Days counts working days of the workspace calendar (ADR-0124). */
  workdays?: boolean;
  /** Select field tracking the renewal (ADR-0071): the reminder sets it to
   * `pending` and repeats daily until it is `done`. */
  status_field?: string;
  pending?: string;
  done?: string;
  /** Start date field (ADR-0073): Done creates the next period's item. */
  renew_from?: string;
  /** Fields the next period's item starts without. */
  renew_clear?: string[];
}

/** Fields of the report panel. */
export interface ReportConfig {
  plan_field: string;
  remaining_field: string;
  breakdown_field?: string;
}

/** One total of the summary bar: sum(field) − sum(minus), with a unit. */
export interface SummaryItem {
  label: string;
  field: string;
  minus?: string;
  unit?: string;
}

export function useProjectRules(ws: string, project: string) {
  return useQuery({
    queryKey: ["ws", ws, "p", project, "rules"],
    queryFn: () => api<ProjectRules>("GET", path`/workspaces/${ws}/projects/${project}/rules`),
    enabled: project !== "",
    staleTime: 60_000,
  });
}
