import { useQueryClient } from "@tanstack/react-query";
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useParams, useSearchParams, type SetURLSearchParams } from "react-router";

import { MAX_BULK, useOptimisticUpdate } from "../api/bulk";
import { ApiError } from "../api/client";
import { documentHoldersQuery, useLetterBlanks } from "../api/documents";
import { useAddChoice, useAddOpenStatus, useAssignable, useCreateItem, useFields, useItemCounts, useItems, usePeriodTable, useProjectRules, type PeriodCell, useItemTotals, useItemTypes, useMembers, useProjects, useQueueCounts, useSetDefaultView, useWorkspace, type DueFilter, type ItemFilters } from "../api/hooks";
import { roleAtLeast, type Item, type SavedView, type Status } from "../api/types";
import { useViews } from "../api/views";
import { DeletedArchive } from "../components/DeletedArchive";
import { RelatedProjects } from "../components/RelatedProjects";
import { Layout } from "../components/Layout";
import { useToast } from "../components/toast-context";
import { Icon } from "../components/icons";
import { Button, Dialog, EmptyState, ErrorState, Input, Select, Spinner } from "../components/ui";
import { tv } from "../i18n-views";
import { cn } from "../lib/cn";
import { t } from "../i18n";
import { tap } from "../i18n-approvals";
import { tp } from "../i18n-project";
import { tr } from "../i18n-recur";
import { tcy } from "../i18n-cycle";
import { ti } from "../i18n-import";
import { tm } from "../i18n-mobile";
import { tc } from "../i18n-calendar";
import { tps } from "../i18n-passive";
import { monthOf, parseDay, parseMonth, todayIn } from "../lib/calendar";
import { activeFilterCount, useCompact, useMediaQuery } from "../lib/responsive";
import { flattenPages, mainTypeKey, typesInUse, usesDueDates } from "../lib/board";
import { cardFields } from "../lib/cardChips";
import { SummaryBar } from "../components/SummaryBar";
import { NextPeriodValue, PeriodValue, PeriodYearTable, YearTabs } from "../components/PeriodYears";
import { useNextPeriod, usePeriodSave } from "../components/usePeriodSave";
import { MAX_YEARS, MIN_YEARS, closedYearColumn, storeYears, storedYears, parseClosedYear, parseYearColumn, renewalWatches, yearColumn, yearOf } from "../lib/periods";
import { ReportPanel } from "../components/ReportPanel";
import { DEFAULT_QUEUES, QUEUES, type Queue } from "../lib/queues";
import { fieldSortOptions, isSortable, parseSort, sortFieldKey, withFollowed } from "../lib/formula";
import { tf } from "../i18n-formulas";
import { emptyState, filtersOf, hasState, openingParams, placeColumn, readState, sameState, stateFromView, sumFields, visibleColumns, writeState, type PageState, fieldKey, isFieldColumn } from "../lib/views";
import { AddRow } from "../components/AddRow";
import { CreateItemDialog } from "./CreateItemDialog";
import { NewLetterButton } from "../components/NewLetter";
import { BulkBar } from "./BulkBar";
import { useDensity, setDensity } from "../lib/density";
import type { PayFields } from "../lib/phoneCards";
import { PhoneCards, PhoneListSwitch } from "./PhoneCards";
import { usePhoneList } from "../lib/phoneList";
import { useCycle } from "../api/cycle";
import { ItemTable, type ColumnAlias, type TableSelection } from "./ItemTable";
import type { InlineEdit } from "../lib/inline";
import { CardFieldsPicker, ColumnPicker, FilterPicker, Popover, ViewSwitcher } from "./ViewTools";
import { ExportMenu } from "./ExportMenu";
import { FilterChips, QueueStrip } from "./ListTools";
import { filterChips } from "../lib/filterChips";
import { itemSaveErrorText } from "../lib/approvals";
import { removeTarget } from "../lib/strictRemove";
import { tlg } from "../i18n-ledger";

// The board (drag and drop) and the item panel (comments, activity) load on
// demand: the table needs neither for its first paint.
const Board = lazy(async () => ({ default: (await import("./BoardView")).Board }));
const ItemDrawer = lazy(async () => ({ default: (await import("./ItemDrawer")).ItemDrawer }));
const CalendarView = lazy(async () => ({ default: (await import("./CalendarView")).CalendarView }));

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => { setV(value); }, ms);
    return () => { clearTimeout(id); };
  }, [value, ms]);
  return v;
}

const VIEW_ICON = { table: "list", board: "board", calendar: "calendar" } as const;

/** Every filter back to "any" (search and view settings stay). */
function clearFilters(): Partial<PageState> {
  return { assignee: "", due: "", approval: "", blocked: false, sla: "", category: "", status: [], fields: {}, state: "" };
}

/** History state of the URL changes the items page makes itself. */
const IN_PAGE = { itemsPage: true } as const;
const isInPage = (st: unknown) => typeof st === "object" && st !== null && "itemsPage" in st;

export function ItemsPage() {
  const density = useDensity();
  const { ws = "", project = "" } = useParams();
  const [urlParams, setRawParams] = useSearchParams();
  // Every URL change this page makes is marked as its own, so a later click
  // on a bare link to the project (the related-projects strip, the
  // breadcrumb) is told apart from choosing "all items" here.
  const setParams = useCallback<SetURLSearchParams>((next, opts) => { setRawParams(next, { ...opts, state: IN_PAGE }); }, [setRawParams]);
  const location = useLocation();
  const projects = useProjects(ws);
  const views = useViews(ws, project);
  const projectData = projects.data?.find((p) => p.key === project);
  // A link without state shows its view from the first render; the effects
  // below then write the same state into the URL.
  const opening = useMemo(() => openingParams(urlParams, {
    inPage: isInPage(location.state),
    loading: projects.isPending || views.isPending,
    views: views.data,
    defaultViewId: projectData?.default_view_id,
  }), [urlParams, location.state, projects.isPending, views.isPending, views.data, projectData?.default_view_id]);
  const settling = opening === null;
  const params = opening ?? urlParams;
  // Filters, columns, sort and grouping live in the URL (lib/views), so any
  // state is a shareable link; ?saved=<id> names the saved view it came from.
  const state = useMemo(() => readState(params), [params]);
  const view = state.mode;
  const groupBy = state.group;
  const savedId = params.get("saved");
  const openItem = Number(params.get("item")) || null;
  // The search box writes the URL on every keystroke (history replace), so
  // the box, the URL, "modified" and a view saved at any moment always agree;
  // only the list query waits for typing to pause.
  const q = useDebounced(state.q, 300);
  const [creating, setCreating] = useState(false);
  const [sheet, setSheet] = useState(false);
  const compact = useCompact();
  const wideHeader = useMediaQuery("(min-width: 96rem)");
  // Rotated to a wider layout with the sheet open: it is gone, do not
  // reopen it on the next rotation.
  if (!compact && sheet) setSheet(false);
  const toast = useToast();

  const workspace = useWorkspace(ws);
  const members = useMembers(ws);
  const fieldDefs = useFields(ws);
  const types = useItemTypes(ws);
  const createItem = useCreateItem(ws, project);
  const filters = useMemo(() => filtersOf(state, q), [state, q]);
  const items = useItems(ws, project, filters, view === "table" && !settling);
  const canEdit = roleAtLeast(workspace.data?.role, "member");
  const isAdmin = roleAtLeast(workspace.data?.role, "admin");
  const canImport = isAdmin;
  const projectName = projectData?.name ?? project;
  const setDefaultView = useSetDefaultView(ws, project);

  const followed = useProjectRules(ws, project).data?.followed;
  const fields = useMemo(() => new Map(withFollowed(fieldDefs.data ?? [], followed).map((f) => [f.key, f])), [fieldDefs.data, followed]);
  const columns = useMemo(() => visibleColumns(state.columns, fields), [state.columns, fields]);
  const sortFields = useMemo(() => {
    const opts = fieldSortOptions(columns, fields);
    const current = fields.get(sortFieldKey(state.sort));
    if (current && isSortable(current) && !opts.some((o) => o.key === current.key)) opts.push({ key: current.key, name: current.name });
    return opts;
  }, [columns, fields, state.sort]);
  const sumKeys = useMemo(() => (view === "table" ? sumFields(columns, fields) : []), [view, columns, fields]);
  const totals = useItemTotals(ws, project, filters, sumKeys, view === "table");
  const queueCounts = useQueueCounts(ws, project, filters);
  const statuses = useMemo(() => {
    const seen = new Map<string, Status>();
    for (const it of types.data ?? []) for (const st of it.statuses) if (!seen.has(st.id)) seen.set(st.id, st);
    return [...seen.values()];
  }, [types.data]);
  // Status column filter: the statuses of the item types this project uses.
  const projectCounts = useItemCounts(ws, project, ALL_ITEMS);
  const tableStatuses = useMemo(() => {
    const used = typesInUse(types.data ?? [], projectCounts.data?.by_status);
    const seen = new Map<string, Status>();
    for (const it of used) for (const st of it.statuses) if (!seen.has(st.id)) seen.set(st.id, st);
    return [...seen.values()];
  }, [types.data, projectCounts.data]);
  // The filter panel offers what this project has: the statuses and fields of
  // its item types, plus whatever the current filter already names. Another
  // project's field would only ever give an empty list.
  const panelStatuses = useMemo(() => {
    const offered = new Set(tableStatuses.map((s) => s.id));
    return [...tableStatuses, ...statuses.filter((s) => !offered.has(s.id) && state.status.includes(s.id))];
  }, [tableStatuses, statuses, state.status]);
  const panelFields = useMemo(() => {
    const used = typesInUse(types.data ?? [], projectCounts.data?.by_status);
    if (used.length === 0) return fields;
    const keys = new Set([...used.flatMap((ty) => ty.fields.map((f) => f.key)), ...Object.keys(state.fields)]);
    return new Map([...fields].filter(([k]) => keys.has(k)));
  }, [types.data, projectCounts.data, fields, state.fields]);
  // A project with a letter blank (the letter register, ADR-0111) gets one
  // create button per item type instead of "+ New": the blank's types make
  // letters, the others open the form with their type chosen (ADR-0114).
  const letterBlanks = useLetterBlanks(ws, project, canEdit);
  const typeButtons = useMemo(() => {
    const letterTypes = new Set((letterBlanks.data?.blanks ?? []).map((b) => b.type_key));
    if (letterTypes.size === 0) return null;
    return typesInUse(types.data ?? [], projectCounts.data?.by_status).filter((ty) => !letterTypes.has(ty.key));
  }, [letterBlanks.data, types.data, projectCounts.data]);
  const [createType, setCreateType] = useState<string | undefined>(undefined);
  // A strict project (ADR-0110) removes items only with the red "Sil" in the
  // bulk bar above the table (ADR-0123): tick the rows, "Sil", confirm. Only
  // items created today move to the hidden cancelled status (ADR-0114). The
  // server enforces the day; the page only offers it. Rows have no "Sil".
  const rules = useProjectRules(ws, project);
  // Year tabs (ADR-0075): ?year=N shows that year of the linked periods.
  const periodsConfig = rules.data?.periods ?? null;
  // With a column map (ADR-0077, ADR-0083) the table is one table: the
  // mapped columns repeat once per year, side by side, and each year's
  // group can be hidden (?hideyears=1,2). A synced config (ADR-0080) feeds
  // the periods from the row: a row's newest year shows (and edits) the
  // row's own values, older years the period history.
  const overlayMode = (periodsConfig?.map?.length ?? 0) > 0;
  const year = periodsConfig && !overlayMode ? yearOf(params.get("year"), false) : 0;
  const periodTable = usePeriodTable(ws, project, periodsConfig !== null);
  const periodProjectKey = projects.data?.find((p) => p.id === periodsConfig?.project)?.key ?? "";
  const periodRules = useProjectRules(ws, periodProjectKey);
  const savePeriod = usePeriodSave(ws, project, periodProjectKey);
  const startNextPeriod = useNextPeriod(ws, project);
  const yearsScope = `${ws}/${project}`;
  const [addedYears, setAddedYears] = useState(() => storedYears(yearsScope));
  const yearCount = Math.min(Math.max(periodTable.data?.years ?? 0, MIN_YEARS, addedYears), MAX_YEARS);
  const hiddenYears = useMemo(() => new Set((params.get("hideyears") ?? "").split(",").map(Number).filter((n) => n > 0)), [params]);
  const yearOverlay = useMemo(() => {
    if (!overlayMode || !periodsConfig?.map) return undefined;
    const byField = new Map(periodsConfig.map.map((m) => [m.field, m]));
    const cells = new Map<string, PeriodCell>(); // row:group:year
    const newest = new Map<string, number>(); // row:group
    for (const c of periodTable.data?.cells ?? []) {
      cells.set(`${String(c.row)}:${c.group}:${String(c.year)}`, c); // oldest first: the newest of a year wins
      const k = `${String(c.row)}:${c.group}`;
      newest.set(k, Math.max(newest.get(k) ?? 0, c.year));
    }
    const ownValue = (row: number, group: string, y: number) => {
      if (!periodsConfig.sync) return false;
      const last = newest.get(`${String(row)}:${group}`) ?? 0;
      return last === y || (last === 0 && y === 1);
    };
    const cellOf = (row: number, group: string, y: number) => cells.get(`${String(row)}:${group}:${String(y)}`);
    // The year a group's next period would be, typed by hand (ADR-0086); 0
    // when the group has no period yet (its first year is the row's own).
    const nextYear = (row: number, group: string) => {
      const last = newest.get(`${String(row)}:${group}`) ?? 0;
      return periodsConfig.sync && periodsConfig.end && last > 0 ? last + 1 : 0;
    };
    return { byField, cellOf, ownValue, nextYear, loaded: periodTable.data !== undefined, watches: renewalWatches(periodRules.data) };
  }, [overlayMode, periodsConfig, periodTable.data, periodRules.data]);
  // Phones show the list as cards unless this browser chose the table (ADR-0153).
  const cards = usePhoneList() === "cards" && compact;
  const cycle = useCycle(ws, project, canEdit && Boolean(rules.data?.report));
  const lateFields = useMemo(() => new Set(rules.data?.late_fields ?? []), [rules.data]);
  // Reminder dates with a renewal status colour by their own date (ADR-0072).
  const renewals = useMemo(() => new Map((rules.data?.reminders ?? []).flatMap((r) =>
    r.status_field && r.done ? [[r.field, { statusField: r.status_field, done: r.done }] as const] : [])), [rules.data]);
  // The project's chosen counters, else the default set (ADR-0065).
  const projectQueues = useMemo(() => {
    const chosen = (rules.data?.queues ?? []).filter((q): q is Queue => (QUEUES as readonly string[]).includes(q));
    return chosen.length > 0 ? chosen : DEFAULT_QUEUES;
  }, [rules.data]);
  const active = views.data?.find((v) => v.id === savedId);
  const dirty = active !== undefined && !sameState(state, stateFromView(active));

  const setParam = (k: string, v: string | null) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (v) next.set(k, v);
        else next.delete(k);
        return next;
      },
      { replace: k !== "item" },
    );
  };
  /** The calendar shows a month or a week, never both. */
  const setCalendar = (cal: string | null, week: string | null) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        for (const [k, v] of [["cal", cal], ["week", week]] as const) {
          if (v) next.set(k, v);
          else next.delete(k);
        }
        return next;
      },
      { replace: true },
    );
  };
  /** Replaces the page state, keeping ?item and (unless given) ?saved. */
  const applyState = (patch: Partial<PageState>, saved?: string | null) => {
    setParams(
      (prev) => {
        const next = writeState({ ...readState(prev), ...patch }, prev);
        if (saved === null) next.delete("saved");
        else if (saved) next.set("saved", saved);
        return next;
      },
      { replace: saved === undefined },
    );
  };
  const selectView = (v: SavedView | null) => {
    applyState(v ? stateFromView(v) : emptyState(), v ? v.id : null);
  };


  // A bare ?saved=<id> link (bookmark, shared URL) applies the view's state;
  // a view that is gone or not shared with this user is dropped with a note.
  const urlSaved = urlParams.get("saved");
  useEffect(() => {
    if (!urlSaved || !views.data) return;
    const v = views.data.find((x) => x.id === urlSaved);
    if (!v) {
      toast("error", tv.viewMissing);
      setParam("saved", null);
    } else if (!hasState(urlParams)) {
      applyState(stateFromView(v));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- run when the view list or the selected view changes
  }, [urlSaved, views.data]);

  // Opening the project from a bare link applies its default view
  // (ADR-0014 addendum): on the first visit, and again on each later click
  // on a bare link to it (no filters, no open item). Choosing "all items" on
  // the page is respected: the page's own URL changes are marked IN_PAGE.
  const defaultTried = useRef<{ project: string; key: string } | null>(null);
  useEffect(() => {
    if (!projects.data || !views.data) return;
    const tried = defaultTried.current;
    // An outside link is always settled, as openingParams shows it.
    const bareLink = !isInPage(location.state) && !urlParams.has("item");
    if (!bareLink && tried?.project === project && tried.key === location.key) return;
    defaultTried.current = { project, key: location.key };
    const again = tried?.project === project;
    if (again && !bareLink) return;
    if (urlSaved || hasState(urlParams)) return;
    const v = views.data.find((x) => x.id === projectData?.default_view_id);
    if (v) {
      setParams((prev) => {
        const next = writeState(stateFromView(v), prev);
        next.set("saved", v.id);
        return next;
      }, { replace: true });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- per project and per navigation, once its views have loaded
  }, [project, location.key, projects.data, views.data]);

  const memberById = useMemo(() => new Map((members.data ?? []).map((m) => [m.user_id, m])), [members.data]);
  const all = useMemo(() => flattenPages(items.data?.pages ?? []), [items.data]);
  // New rows are added at the end of the table on a desktop (a spreadsheet's
  // last line), with the project's main type; phones keep the + button.
  // The project's chosen default type wins (ADR-0087); an archived one is
  // not in the list, so the most common loaded type takes over.
  const defaultType = types.data?.find((ty) => ty.id === projectData?.default_type_id);
  const mainTypeKeyOf = defaultType?.key ?? mainTypeKey(all);
  const mainType = types.data?.find((ty) => ty.key === (mainTypeKeyOf ?? "task"));
  // A project whose documents have holders (a lease's drivers) always asks
  // for them in the full form (ADR-0099). Asked only when the row is used, so
  // the page load sends no extra request (per-user rate limit).
  const queryClient = useQueryClient();
  const needsFull = () => queryClient.query(documentHoldersQuery(ws, project)).then((h) => h.length > 0);
  const addRow = canEdit && view === "table" && !compact && mainType !== undefined && !(year > 0 && periodsConfig && !overlayMode)
    ? (
      <AddRow
        label={t.newOfType(mainType.name)}
        busy={createItem.isPending}
        onFull={() => { setCreating(true); }}
        full={mainType.fields.some((f) => f.required)}
        needsFull={needsFull}
        onCreate={(title) => createItem.mutateAsync({ title, type: mainType.key, fields: {} }).then(
          (it) => { toast("success", t.created(it.key)); },
          (err: unknown) => { toast("error", err instanceof ApiError ? `${tc.saveFailed}: ${err.message}` : tc.saveFailed); throw err; },
        )}
      />
    )
    : undefined;
  const assignable = useAssignable(ws, project);
  const today = todayIn(workspace.data?.timezone);
  const debts = useMemo(() => (rules.data?.report && cycle.data?.enabled && cycle.data.paid_field
    ? { remaining: rules.data.report.remaining_field, paid: cycle.data.paid_field } : null), [rules.data, cycle.data]);
  // Strict projects list removed items nowhere but in the admins' archive (ADR-0121).
  const archiveView = Boolean(projectData?.strict_cancel) && state.category === "canceled";
  // Any other project's archive lists soft-deleted items (ADR-0132), admins only.
  const deletedView = isAdmin && projectData !== undefined && !projectData.strict_cancel && params.get("deleted") === "1";
  // Every project has a deleted archive for admins: a strict project's is its
  // cancelled list (ADR-0121), any other's the soft-deleted items (ADR-0132).
  const archiveToggle = isAdmin && projectData
    ? projectData.strict_cancel
      ? { on: archiveView, run: () => { applyState({ category: archiveView ? "" : "canceled" }); } }
      : { on: deletedView, run: () => { setParam("deleted", deletedView ? null : "1"); } }
    : null;
  const strictRemove = projectData?.strict_cancel && canEdit && !archiveView
    ? (it: Item) => removeTarget(it, types.data, workspace.data?.timezone, today)
    : undefined;
  const month = parseMonth(params.get("cal")) ?? monthOf(today);

  // Bulk selection (ADR-0023): item numbers of the current filtered list. A
  // different filter or view is a different list, so the selection resets.
  const listKey = JSON.stringify([filters, view]);
  const [selection, setSelection] = useState<{ key: string; numbers: Set<number> }>({ key: listKey, numbers: new Set() });
  const selectedNumbers = selection.key === listKey ? selection.numbers : EMPTY;
  const selectedItems = useMemo(() => all.filter((it) => selectedNumbers.has(it.number)), [all, selectedNumbers]);
  const setSelected = (numbers: Set<number>) => { setSelection({ key: listKey, numbers }); };
  // Phones pick rows in a mode of their own (ADR-0154): "Seç" or a held row
  // starts it, the bar's ✕ or a finished change ends it.
  const [picking, setPicking] = useState(false);
  const endPicking = () => { setPicking(false); setSelected(new Set()); };
  const [selectingAll, setSelectingAll] = useState(false);
  const selectAll = async () => {
    // Every row of the filtered result, loading further pages up to the cap.
    setSelectingAll(true);
    try {
      let list: Item[] = all;
      let more = items.hasNextPage;
      while (more && list.length < MAX_BULK) {
        const r = await items.fetchNextPage();
        list = flattenPages(r.data?.pages ?? []);
        more = r.hasNextPage;
      }
      setSelected(new Set(list.slice(0, MAX_BULK).map((it) => it.number)));
      if (list.length > MAX_BULK || more) toast("success", tc.bulkCap(MAX_BULK));
    } finally {
      setSelectingAll(false);
    }
  };
  const tableSelection: TableSelection | undefined = canEdit
    ? {
        selected: selectedNumbers,
        state: selectedNumbers.size === 0 ? "none" : selectedNumbers.size >= Math.min(all.length, MAX_BULK) && !items.hasNextPage ? "all" : "some",
        toggle: (n) => {
          const next = new Set(selectedNumbers);
          if (next.has(n)) next.delete(n);
          else if (next.size < MAX_BULK) next.add(n);
          else toast("error", tc.bulkCap(MAX_BULK));
          setSelected(next);
        },
        toggleAll: () => {
          if (selectingAll) return;
          if (selectedNumbers.size > 0) setSelected(new Set());
          else void selectAll();
        },
        picking,
        start: (n) => {
          setPicking(true);
          setSelected(new Set(n > 0 ? [n] : []));
        },
      }
    : undefined;

  const optimistic = useOptimisticUpdate(ws, project);
  const addChoice = useAddChoice(ws);
  const addStatus = useAddOpenStatus(ws);
  const inline: InlineEdit | undefined = canEdit
    ? {
        ws,
        project,
        today,
        assignable,
        isAdmin,
        addChoice: async (key, label) => (await addChoice.mutateAsync({ key, label })).choice.id,
        addStatus: isAdmin
          ? async (typeKey, name, category) => {
              const wf = types.data?.find((ty) => ty.key === typeKey)?.workflow_id;
              if (!wf) throw new Error(tc.saveFailed);
              return addStatus.mutateAsync({ wf, name, category });
            }
          : undefined,
        commit: (item, patch, next) => {
          optimistic.mutate(
            { item, patch, optimistic: next },
            { onError: (err) => { toast("error", itemSaveErrorText(err, tc.saveFailed)); } },
          );
        },
        commitSaved: (item, patch, next) => new Promise<Item | undefined>((resolve) => {
          optimistic.mutate(
            { item, patch, optimistic: next },
            {
              onSuccess: (saved) => { resolve(saved); },
              onError: (err) => { toast("error", itemSaveErrorText(err, tc.saveFailed)); resolve(undefined); },
            },
          );
        }),
      }
    : undefined;

  // Toolbar controls, laid out in one row from md up and in a bottom sheet
  // on phones (only one layout is rendered at a time, ADR-0019).
  const base = `/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(project)}`;
  const links = [
    ...(canEdit ? [{ to: `${base}/recurring`, label: tr.nav }, { to: `${base}/cycle`, label: tcy.nav }] : []),
    ...(canImport ? [{ to: `${base}/settings`, label: tp.settings }, { to: `${base}/import`, label: ti.importAction }] : []),
  ];
  const filterCount = activeFilterCount(state);
  // Previous/next in the loaded list (table, board or calendar order).
  const at = openItem === null ? -1 : all.findIndex((i) => i.number === openItem);
  const drawerNav = at < 0 ? undefined : {
    prev: at > 0 ? (all[at - 1]?.number ?? null) : null,
    next: at < all.length - 1 ? (all[at + 1]?.number ?? null) : null,
    index: at + 1,
    total: all.length,
    go: (n: number) => { setParam("item", String(n)); },
  };
  const cardPay = useMemo((): PayFields | null => (rules.data?.report
    ? { plan: rules.data.report.plan_field, remaining: rules.data.report.remaining_field, paid: cycle.data?.paid_field ?? null } : null), [rules.data, cycle.data]);
  const viewSwitcher = (
    <ViewSwitcher ws={ws} project={project} views={views.data ?? []} active={active} dirty={dirty} state={state} isAdmin={isAdmin} onSelect={selectView}
      defaultViewId={projectData?.default_view_id ?? null}
      onSetDefault={isAdmin ? (id) => setDefaultView.mutateAsync(id) : undefined} />
  );
  const searchBox = (className: string) => (
    <Input
      type="search"
      aria-label={t.search}
      placeholder={t.search}
      value={state.q}
      onChange={(e) => { setParam("q", e.target.value || null); }}
      className={className}
      maxLength={500}
    />
  );
  const assigneeSelect = (className: string) => (
    <Select aria-label={t.assignee} value={state.assignee} onChange={(e) => { applyState({ assignee: e.target.value }); }} className={className}>
      <option value="">{t.filterAll}</option>
      <option value="me">{t.filterMine}</option>
      <option value="none">{t.filterNone}</option>
      {/* A view may filter by a specific person. */}
      {state.assignee && state.assignee !== "me" && state.assignee !== "none" && (
        <option value={state.assignee}>{memberById.get(state.assignee)?.display_name ?? "…"}</option>
      )}
    </Select>
  );
  const dueSelect = (className: string) => (
    <Select aria-label={t.dueFilter} value={state.due} onChange={(e) => { applyState({ due: DUE_FILTERS.find((d) => d === e.target.value) ?? "" }); }} className={className}>
      <option value="">{t.dueAll}</option>
      <option value="overdue">{t.dueOverdue}</option>
      <option value="today">{t.dueToday}</option>
      <option value="week">{t.dueWeek}</option>
      <option value="month">{t.dueMonth}</option>
      <option value="none">{t.dueNone}</option>
    </Select>
  );
  const approvalSelect = (className: string) => (
    <Select aria-label={tap.filter.label} value={state.approval} onChange={(e) => { applyState({ approval: e.target.value === "pending" || e.target.value === "mine" ? e.target.value : "" }); }} className={className}>
      <option value="">{tap.filter.all}</option>
      <option value="pending">{tap.filter.pending}</option>
      <option value="mine">{tap.filter.mine}</option>
    </Select>
  );
  // Active items by default; the archive of passive ones, or both (ADR-0131).
  const stateSelect = (className: string) => (
    <Select aria-label={tps.filter} value={state.state} onChange={(e) => { applyState({ state: e.target.value === "passive" || e.target.value === "all" ? e.target.value : "" }); }}
      className={cn(className, state.state && "ring-brand-500")}>
      <option value="">{tps.active}</option>
      <option value="passive">{tps.archive}</option>
      <option value="all">{tps.all}</option>
    </Select>
  );
  const blockedCheck = (
    <label className="flex items-center gap-2 text-sm pointer-coarse:min-h-11">
      <input type="checkbox" className="size-4 accent-brand-600" checked={state.blocked} onChange={(e) => { applyState({ blocked: e.target.checked }); }} />
      {tlg.blockedChip}
    </label>
  );
  const filterPicker = (inline: boolean) => (
    <FilterPicker
      inline={inline}
      statuses={panelStatuses}
      fields={panelFields}
      status={state.status}
      values={state.fields}
      onStatus={(ids) => { applyState({ status: [...ids].sort() }); }}
      onField={(key, value) => {
        const rest = Object.fromEntries(Object.entries(state.fields).filter(([k]) => k !== key));
        applyState({ fields: value ? { ...rest, [key]: value } : rest });
      }}
      onClear={() => { applyState({ status: [], fields: {} }); }}
    />
  );
  const sortSelect = (className: string) => (
    <Select aria-label={tv.sort} value={state.sort} onChange={(e) => { applyState({ sort: parseSort(e.target.value) }); }} className={className}>
      <option value="number">{tv.sortNumber}</option>
      <option value="due">{tv.sortDue}</option>
      <option value="title">{tv.sortTitle}</option>
      <option value="-title">{tv.sortTitleDesc}</option>
      {/* Number, date and formula columns (ADR-0030); a sort on a hidden column stays selectable. */}
      {sortFields.map((f) => (
        <optgroup key={f.key} label={f.name}>
          <option value={`field.${f.key}`}>{tf.sortAsc(f.name)}</option>
          <option value={`-field.${f.key}`}>{tf.sortDesc(f.name)}</option>
        </optgroup>
      ))}
    </Select>
  );
  // One group of the mapped columns per open year, side by side (ADR-0083).
  const tableColumns = useMemo(() => {
    if (!yearOverlay) return columns;
    const mapped = columns.filter((c) => isFieldColumn(c) && yearOverlay.byField.has(fieldKey(c)));
    if (mapped.length === 0) return columns;
    const last = columns.indexOf(mapped[mapped.length - 1] ?? "");
    // A closed year leaves a narrow strip that opens it again.
    const groups = Array.from({ length: yearCount }, (_, i) => i + 1)
      .flatMap((y) => (hiddenYears.has(y) ? [closedYearColumn(y)] : mapped.map((c) => yearColumn(y, c))));
    return [...columns.slice(0, last + 1).filter((c) => !mapped.includes(c)), ...groups, ...columns.slice(last + 1)];
  }, [columns, yearOverlay, yearCount, hiddenYears]);
  const toggleYear = useCallback((key: string) => {
    const y = Number(key);
    const next = new Set(hiddenYears);
    if (next.has(y)) next.delete(y);
    else next.add(y);
    setParams((prev) => {
      const p = new URLSearchParams(prev);
      if (next.size > 0) p.set("hideyears", [...next].sort((a, b) => a - b).join(","));
      else p.delete("hideyears");
      return p;
    }, { replace: true });
  }, [hiddenYears, setParams]);
  const yearAlias = useMemo((): ColumnAlias | undefined => {
    if (!yearOverlay) return undefined;
    const mappedYear = (c: string) => {
      const { year: y, col } = parseYearColumn(c);
      return isFieldColumn(col) && yearOverlay.byField.has(fieldKey(col)) ? { y, col } : undefined;
    };
    const name = (col: string) => fields.get(fieldKey(col))?.name ?? fieldKey(col);
    return {
      base: (c) => parseYearColumn(c).col,
      header: (c) => { const m = mappedYear(c); return m && name(m.col); },
      label: (c) => { const m = mappedYear(c); return m && `${name(m.col)} · ${tlg.yearTab(m.y)}`; },
      group: (c) => {
        const closed = parseClosedYear(c);
        const y = closed ?? mappedYear(c)?.y;
        if (y === undefined) return undefined;
        return { key: String(y), label: tlg.yearTab(y), open: closed === undefined, tint: y % 2 === 0 };
      },
      onToggle: toggleYear,
      onAdd: yearCount < MAX_YEARS ? () => {
        setAddedYears(yearCount + 1);
        storeYears(yearsScope, yearCount + 1);
      } : undefined,
      addLabel: tlg.addYear,
    };
  }, [yearOverlay, fields, toggleYear, yearCount, yearsScope]);
  // Calendar cards show the view's select fields as chips (ADR-0087).
  const detailFields = useMemo(() => state.columns.flatMap((c) => {
    const f = c.startsWith("field.") ? fields.get(c.slice("field.".length)) : undefined;
    return f && !f.archived ? [f] : [];
  }), [state.columns, fields]);
  const chipFields = useMemo(() => cardFields(state.columns, fields), [state.columns, fields]);
  const chipPicker = (inline: boolean) => <CardFieldsPicker inline={inline} columns={state.columns} fields={fields} onChange={(c) => { applyState({ columns: c }); }} />;
  const columnPicker = (inline: boolean) => <ColumnPicker inline={inline} columns={columns} fields={fields} canReorder={isAdmin} onChange={(c) => { applyState({ columns: c }); }} />;
  // What the table shows, all pages (ADR-0040).
  const exportMenu = (inline: boolean) => <ExportMenu inline={inline} ws={ws} project={project} filters={filters} columns={columns} />;
  const groupSelect = (className: string) => (
    <Select aria-label={t.groupBy} value={groupBy} onChange={(e) => { applyState({ group: e.target.value === "category" ? "category" : "status" }); }} className={className}>
      <option value="status">{t.groupStatus}</option>
      <option value="category">{t.groupCategory}</option>
    </Select>
  );
  // A calendar places items by the due date or by a date field (ADR-0084).
  const dateFields = [...fields.values()].filter((f) => f.type === "date" && !f.archived);
  const dateSelect = (className: string) => dateFields.length > 0 && (
    <Select aria-label={tc.dateBy} value={state.date} onChange={(e) => { applyState({ date: e.target.value }); }} className={className}>
      <option value="">{tc.byDue}</option>
      {dateFields.map((f) => <option key={f.key} value={f.key}>{f.name}</option>)}
    </Select>
  );
  const viewTabs = (
    // A segmented control: toggle buttons in a labelled group. Tab roles
    // promised arrow keys and a tab panel that were not there.
    <div role="group" aria-label={t.viewMode} className="inline-flex shrink-0 rounded-md ring-1 ring-zinc-300 dark:ring-zinc-700">
      {(["table", "board", "calendar"] as const).map((v) => (
        <button
          key={v}
          type="button"
          aria-pressed={view === v}
          title={v === "table" ? t.viewTable : v === "board" ? t.viewBoard : tc.viewCalendar}
          onClick={() => { applyState({ mode: v }); }}
          className={cn(
            "px-3 py-1.5 text-sm first:rounded-l-md last:rounded-r-md pointer-coarse:min-h-11 max-md:px-2.5",
            view === v ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : "text-zinc-600 dark:text-zinc-300",
          )}
        >
          {/* Phones: a symbol, so search, filters and the switch keep one row
              in every language; the name stays for screen readers and as a tooltip. */}
          <Icon name={VIEW_ICON[v]} className="size-5 sm:hidden" />
          <span className="max-sm:sr-only">{v === "table" ? t.viewTable : v === "board" ? t.viewBoard : tc.viewCalendar}</span>
        </button>
      ))}
    </div>
  );
  const readOnly = !canEdit && workspace.data ? <span className="text-xs text-zinc-500 dark:text-zinc-400">{t.readOnly}</span> : null;
  // Desktop and tablet (ADR-0035): every filter control in one menu, what is
  // applied as chips beside it, so the toolbar stays one row.
  const filtersMenu = (
    <Popover label={filterCount > 0 ? tv.activeFilters(filterCount) : tv.filters}>
      <div className="flex flex-col gap-3">
        <SheetGroup label={t.assignee}>{assigneeSelect("w-full")}</SheetGroup>
        <SheetGroup label={t.dueFilter}>{dueSelect("w-full")}</SheetGroup>
        <SheetGroup label={tap.filter.label}>{approvalSelect("w-full")}</SheetGroup>
        {blockedCheck}
        {filterPicker(true)}
      </div>
    </Popover>
  );
  const chips = filterChips(state, statuses, fields, memberById);

  return (
    <Layout
      crumbs={[
        { label: t.workspaces, to: "/" },
        { label: workspace.data?.name ?? ws, to: `/w/${encodeURIComponent(ws)}` },
        { label: projectName, switcher: { ws, project } },
      ]}
      actions={
        <>
          {compact || !wideHeader ? (
            // Phones and screens below 2xl: the project links share one menu,
            // so the header never wraps and the project name stays readable.
            (links.length > 0 || (compact && archiveToggle)) && (
              <Popover label={<span aria-hidden>⋯</span>} summaryLabel={tm.moreActions} align="right">
                <nav aria-label={tm.moreActions} className="flex flex-col">
                  {links.map((l) => (
                    <Link key={l.to} to={l.to} className={cn(HEADER_LINK, "min-h-11 content-center")}>
                      {l.label}
                    </Link>
                  ))}
                  {/* Phones have no room for one more header button. */}
                  {compact && archiveToggle && (
                    <button type="button" aria-pressed={archiveToggle.on} onClick={archiveToggle.run} className={cn(HEADER_LINK, "min-h-11 text-left")}>
                      {archiveToggle.on ? t.deletedArchiveBack : t.deletedArchive}
                    </button>
                  )}
                </nav>
              </Popover>
            )
          ) : (
            links.map((l) => (
              <Link key={l.to} to={l.to} className={HEADER_LINK}>
                {l.label}
              </Link>
            ))
          )}
          {archiveToggle && !compact && (
            <Button aria-pressed={archiveToggle.on} onClick={archiveToggle.run}>
              {archiveToggle.on ? t.deletedArchiveBack : t.deletedArchive}
            </Button>
          )}
          {canEdit && (
            <NewLetterButton ws={ws} project={project} onCreated={(it) => { setParam("item", String(it.number)); }}
              wrap={(letters) => {
                const all = (
                  <>
                    {letters}
                    {typeButtons?.map((ty) => (
                      <Button key={ty.key} variant="primary" onClick={() => { setCreateType(ty.key); setCreating(true); }}>
                        {t.newOfType(ty.name)}
                      </Button>
                    ))}
                  </>
                );
                // Phones: several "New …" buttons would push the search, the
                // bell and the account off the screen, so one "+" holds them.
                return compact ? (
                  <Popover primary align="right" summaryLabel={t.newItem} label={<span aria-hidden className="text-lg leading-none">+</span>}>
                    <div className="flex flex-col gap-2" onClick={(e) => { e.currentTarget.closest("details")?.removeAttribute("open"); }}>{all}</div>
                  </Popover>
                ) : all;
              }} />
          )}
          {canEdit && !addRow && !typeButtons && (
            // Off until the letterheads are known: a register's "+" is a menu,
            // and an early tap would open the wrong form.
            <Button variant="primary" disabled={letterBlanks.isPending} aria-label={compact ? t.newItem : undefined} className="pointer-coarse:min-w-11" onClick={() => { setCreateType(undefined); setCreating(true); }}>
              {compact ? <span aria-hidden className="text-lg leading-none">+</span> : t.newItem}
            </Button>
          )}
        </>
      }
    >
      <div className="flex h-full flex-col">
        <RelatedProjects ws={ws} project={project} />
        {deletedView ? <DeletedArchive ws={ws} project={project} /> : (<>
        {/* A phone's payment cards are grouped with their own counts: the same
            filters are in the sheet, and the cards get the room. */}
        {!(cards && view === "table" && rules.data?.report) && <QueueStrip state={state} counts={queueCounts.data} queues={projectQueues} monthScope={rules.data?.queue_scope === "month"} onPick={(patch) => { applyState(patch); }} />}
        {projectData?.description && (
          // What the project is for, in one line (the full text on hover):
          // e.g. that its items are made from another project, not by hand.
          <p
            title={projectData.description}
            className="flex min-w-0 items-center gap-2 border-b border-zinc-200 bg-brand-50/60 px-4 py-1.5 text-xs text-zinc-600 dark:border-zinc-800 dark:bg-zinc-900 dark:text-zinc-300"
          >
            <span aria-hidden className="shrink-0 text-brand-600 dark:text-brand-300">ⓘ</span>
            <span className="min-w-0 truncate">{projectData.description}</span>
          </p>
        )}
        {compact ? (
          <div className="flex flex-wrap items-center gap-2 border-b border-zinc-200 bg-white px-3 py-2 dark:border-zinc-800 dark:bg-zinc-900">
            {searchBox("min-w-0 flex-1")}
            <Button aria-haspopup="dialog" onClick={() => { setSheet(true); }} className="shrink-0">
              {tv.filters}
              {filterCount > 0 && (
                <span className="rounded-full bg-brand-600 px-1.5 text-2xs text-white tabular-nums">{filterCount}</span>
              )}
            </Button>
            {viewTabs}
            {/* What is applied, one tap to remove, as beside the desktop's toolbar. */}
            {chips.length > 0 && (
              <div className="min-w-0 basis-full">
                <FilterChips chips={chips} onClear={(patch) => { applyState(patch); }} onClearAll={() => { applyState(clearFilters()); }} />
              </div>
            )}
          </div>
        ) : (
          <div className="border-b border-zinc-200 bg-white dark:border-zinc-800 dark:bg-zinc-900">
            <div className="flex flex-wrap items-center gap-2 px-4 py-2">
              {viewSwitcher}
              {/* grows into the row's free space, so a wrapped toolbar has no gap on the first row */}
              {searchBox("w-44 min-w-32 max-w-sm grow xl:w-60")}
              {filtersMenu}
              {stateSelect("max-w-44")}
              <div className="ml-auto flex shrink-0 items-center gap-2">
                {view !== "calendar" && sortSelect("max-w-44")}
                {view === "table" && columnPicker(false)}
                {view === "calendar" && chipPicker(false)}
                {view === "table" && (
                  <Button
                    aria-pressed={density === "compact"}
                    title={tv.densityHint}
                    className={cn("max-md:hidden", density === "compact" && "bg-brand-50 ring-brand-500 dark:bg-brand-950")}
                    onClick={() => { setDensity(density === "compact" ? "normal" : "compact"); }}
                  >
                    {tv.density}
                  </Button>
                )}
                {view === "table" && exportMenu(false)}
                {view === "board" && groupSelect("max-w-44")}
                {view === "calendar" && dateSelect("max-w-44")}
                {viewTabs}
                {readOnly}
              </div>
            </div>
            {/* What is applied, one click to remove; only while filters are on. */}
            {chips.length > 0 && (
              <div className="-mt-1 px-4 pb-2">
                <FilterChips
                  chips={chips}
                  onClear={(patch) => { applyState(patch); }}
                  onClearAll={() => { applyState(clearFilters()); }}
                />
              </div>
            )}
          </div>
        )}
        {compact && (
          <Dialog variant="sheet" open={sheet} onClose={() => { setSheet(false); }} title={tm.filtersSheet}>
            <div className="flex flex-col gap-4">
              <SheetGroup label={tv.views}>{viewSwitcher}</SheetGroup>
              <SheetGroup label={tps.filter}>{stateSelect("")}</SheetGroup>
              <SheetGroup label={t.assignee}>{assigneeSelect("")}</SheetGroup>
              <SheetGroup label={t.dueFilter}>{dueSelect("")}</SheetGroup>
              <SheetGroup label={tap.filter.label}>{approvalSelect("")}</SheetGroup>
              {blockedCheck}
              {filterPicker(true)}
              {view !== "calendar" && <SheetGroup label={tv.sort}>{sortSelect("")}</SheetGroup>}
              {view === "board" && <SheetGroup label={t.groupBy}>{groupSelect("")}</SheetGroup>}
              {view === "calendar" && dateFields.length > 0 && <SheetGroup label={tc.dateBy}>{dateSelect("")}</SheetGroup>}
              {view === "table" && columnPicker(true)}
              {view === "calendar" && chipPicker(true)}
              {view === "table" && exportMenu(true)}
              {readOnly}
            </div>
          </Dialog>
        )}

        {view === "table" && !compact && selectedItems.length > 0 && (
          <BulkBar
            ws={ws}
            project={project}
            projectKey={project}
            selected={selectedItems}
            types={types.data ?? []}
            assignable={assignable}
            fields={fields}
            isAdmin={isAdmin}
            strict={projectData?.strict_cancel ?? false}
            strictRemove={strictRemove}
            onClear={() => { setSelected(new Set()); }}
          />
        )}
        {/* From lg the item panel sits beside the list (ADR-0035): reserve its width. */}
        <div className={cn("min-h-0 flex-1", openItem !== null && "lg:pr-(--drawer-w)")}>
          {settling ? (
            <Spinner />
          ) : view === "calendar" ? (
            <Suspense fallback={<Spinner />}>
              <CalendarView
                ws={ws}
                project={project}
                filters={filters}
                month={month}
                today={today}
                dateField={dateFields.find((f) => f.key === state.date)}
                cardFields={chipFields}
                detailFields={detailFields}
                week={parseDay(params.get("week"))}
                onMonth={(m) => { setCalendar(m === monthOf(today) ? null : m, null); }}
                onWeek={(d) => { setCalendar(null, d); }}
                members={memberById}
                canEdit={canEdit}
                compact={compact}
                onOpen={(n) => { setParam("item", String(n)); }}
              />
            </Suspense>
          ) : view === "board" ? (
            <Suspense fallback={<Spinner />}>
            <Board
              ws={ws}
              project={project}
              filters={filters}
              groupBy={groupBy}
              members={memberById}
              canEdit={canEdit}
              onOpen={(n) => { setParam("item", String(n)); }}
            />
            </Suspense>
          ) : items.isPending ? (
            <Spinner />
          ) : items.isError ? (
            <ErrorState error={items.error} onRetry={() => void items.refetch()} />
          ) : all.length === 0 && Object.keys(state.fields).length === 0 && state.status.length === 0 ? (
            <EmptyState>
              {filterCount > 0 || state.q || state.state ? (
                <>
                  <p>{t.noItemsFiltered}</p>
                  <Button className="mt-3" onClick={() => { applyState({ ...clearFilters(), q: "" }); }}>{tlg.clearFilters}</Button>
                </>
              ) : (
                <>
                  <p>{t.noItemsYet}</p>
                  {addRow && <div className="mx-auto mt-3 w-[40rem] max-w-full rounded-md text-left ring-1 ring-zinc-200 dark:ring-zinc-800">{addRow}</div>}
                </>
              )}
            </EmptyState>
          ) : (
            // Always the same tree, so a column filter that matches nothing keeps
            // the header (and its open menu) instead of swapping to an empty page.
            <div className="flex h-full flex-col">
              {periodsConfig && (overlayMode
                ? null
                : <YearTabs years={periodTable.data?.years ?? 0} year={year} main />)}
              {year > 0 && periodsConfig && !overlayMode ? (
                <div className="min-h-0 flex-1">
                  <PeriodYearTable ws={ws} project={project} canEdit={canEdit} rows={all} cells={periodTable.data?.cells ?? []} year={year} config={periodsConfig}
                    fields={fields} members={memberById} periodRules={periodRules.data} periodProjectKey={periodProjectKey}
                    hasMore={items.hasNextPage} loadMore={() => void items.fetchNextPage()} onOpen={(n) => { setParam("item", String(n)); }} />
                </div>
              ) : (<>
              {compact && (!cards || all.length === 0) && <div className="px-3 py-2"><PhoneListSwitch count={totals.data?.count} onPick={tableSelection && !picking && all.length > 0 ? () => { tableSelection.start?.(0); } : undefined} /></div>}
              {cards ? (all.length > 0 && (rules.isPending ? <Spinner /> : (
                <div className="min-h-0 flex-1">
                  <PhoneCards
                    items={all}
                    columns={columns}
                    cardFields={rules.data?.card_fields ?? []}
                    fields={fields}
                    members={memberById}
                    report={rules.data?.report ?? null}
                    paidField={cycle.data?.paid_field ?? null}
                    debts={debts}
                    monthList={state.due === "month"}
                    count={totals.data?.count}
                    today={today}
                    hasMore={items.hasNextPage}
                    loadingMore={items.isFetchingNextPage}
                    loadMore={() => void items.fetchNextPage()}
                    onOpen={(n) => { setParam("item", String(n)); }}
                    inline={inline}
                    selection={tableSelection}
                  />
                </div>
              ))) : (<>
              {rules.data?.report ? (
                <ReportPanel ws={ws} project={project} config={rules.data.report} statuses={statuses} fields={fields}
                  today={today} onOpen={(n) => { setParam("item", String(n)); }} />
              ) : (
                <SummaryBar ws={ws} project={project} filters={filters} items={rules.data?.summary ?? []} today={today} />
              )}
              <div className={cn("min-h-0", all.length > 0 && "flex-1")}>
                <ItemTable
                  items={all}
                  columns={tableColumns}
                  fields={fields}
                  members={memberById}
                  sums={totals.data?.sums}
                  count={totals.data?.count}
                  hasMore={items.hasNextPage}
                  loadingMore={items.isFetchingNextPage}
                  loadMore={() => void items.fetchNextPage()}
                  onOpen={(n) => { setParam("item", String(n)); }}
                  widthScope={`${ws}/${project}`}
                  onReorder={isAdmin ? (col, target, after) => { applyState({ columns: placeColumn(columns, col, target, after) }); } : undefined}
                  footer={addRow}
                  selection={tableSelection}
                  inline={inline}
                  filters={state.fields}
                  onFilter={(key, value) => {
                    const rest = Object.fromEntries(Object.entries(state.fields).filter(([k]) => k !== key));
                    applyState({ fields: value ? { ...rest, [key]: value } : rest });
                  }}
                  lateFields={lateFields}
                  debts={debts}
                  renewals={renewals}
                  overlay={yearOverlay && ((it, col) => {
                    const { year: y, col: base } = parseYearColumn(col);
                    const m = isFieldColumn(base) ? yearOverlay.byField.get(fieldKey(base)) : undefined;
                    if (!m || yearOverlay.ownValue(it.number, m.group, y)) return undefined;
                    if (!yearOverlay.loaded) return <span className="text-zinc-400 dark:text-zinc-500">…</span>;
                    const c = yearOverlay.cellOf(it.number, m.group, y);
                    if (!c && periodsConfig?.sync && canEdit) {
                      return (
                        <NextPeriodValue def={fields.get(m.field)} members={memberById} canStart={yearOverlay.nextYear(it.number, m.group) === y}
                          label={yearAlias?.label(col)} onStart={(v) => { startNextPeriod(it, m.field, v); }} />
                      );
                    }
                    return (
                      <PeriodValue c={c} fieldKey={m.from} fields={fields} members={memberById}
                        canEdit={canEdit} watch={yearOverlay.watches.get(m.from)} onSave={savePeriod} label={yearAlias?.label(col)} />
                    );
                  })}
                  alias={yearAlias}
                  statuses={tableStatuses}
                  statusFilter={state.status}
                  onStatusFilter={(status) => { applyState({ status }); }}
                  sort={state.sort}
                  onSort={(sort) => { applyState({ sort }); }}
                  density={density}
                />
              </div>
              </>)}
              </>)}
              {all.length === 0 && (
                <div role="status" className="flex flex-wrap items-center gap-3 p-6 text-sm text-zinc-600 dark:text-zinc-300">
                  <p>{t.noItemsFiltered}</p>
                  <Button onClick={() => { applyState({ ...clearFilters(), q: "" }); }}>{tlg.clearFilters}</Button>
                </div>
              )}
            </div>
          )}
        </div>
        {view === "table" && compact && picking && (
          <BulkBar
            ws={ws}
            project={project}
            projectKey={project}
            selected={selectedItems}
            types={types.data ?? []}
            assignable={assignable}
            fields={fields}
            isAdmin={isAdmin}
            strict={projectData?.strict_cancel ?? false}
            strictRemove={strictRemove}
            onClear={endPicking}
            phone={{ onAll: () => void selectAll(), busy: selectingAll }}
          />
        )}
        </>)}
      </div>

      {openItem !== null && !deletedView && (
        <Suspense fallback={null}>
          <ItemDrawer ws={ws} project={project} n={openItem} canEdit={canEdit} isAdmin={isAdmin} onClose={() => { setParam("item", null); }} nav={drawerNav} pay={cardPay} today={today} />
        </Suspense>
      )}
      <CreateItemDialog
        key={createType ?? ""}
        ws={ws}
        project={project}
        open={creating}
        onClose={() => { setCreating(false); }}
        onCreated={(it) => { setParam("item", String(it.number)); }}
        defaultType={createType ?? mainTypeKeyOf}
        withDue={usesDueDates(all)}
      />
    </Layout>
  );
}

// No filter: which item types the project uses at all.
const ALL_ITEMS: ItemFilters = { q: "", assignee: "" };

const DUE_FILTERS: readonly DueFilter[] = ["overdue", "today", "week", "month", "none"];
const EMPTY: ReadonlySet<number> = new Set();

const HEADER_LINK = "rounded-md px-3 py-1.5 text-sm whitespace-nowrap text-zinc-700 hover:bg-zinc-100 dark:text-zinc-300 dark:hover:bg-zinc-800";

/** A labelled group in the phone filter sheet; the controls keep their own accessible names. */
function SheetGroup({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <p aria-hidden className="mb-1 text-xs font-medium text-zinc-600 dark:text-zinc-400">{label}</p>
      {children}
    </div>
  );
}
