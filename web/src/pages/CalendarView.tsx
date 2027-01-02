import {
  DndContext, DragOverlay, KeyboardSensor, MouseSensor, pointerWithin, rectIntersection, TouchSensor, useDraggable, useDroppable, useSensor, useSensors,
  type CollisionDetection, type DragEndEvent, type DragStartEvent,
} from "@dnd-kit/core";
import { useInfiniteQuery } from "@tanstack/react-query";
import { createContext, use, useCallback, useEffect, useMemo, useState, type CSSProperties, type HTMLAttributes, type Ref } from "react";

import { useOptimisticUpdate } from "../api/bulk";
import { useWorkCalendar } from "../api/calendar";
import { api, path } from "../api/client";
import { useCloses, useCycle, useSnapshots } from "../api/cycle";
import { itemsQueryString, keys, useItems, useProjectRules, type ItemFilters, type ReportConfig } from "../api/hooks";
import type { FieldDefinition, Item, ItemPage, Member } from "../api/types";
import { useToast } from "../components/toast-context";
import { ChoiceChip } from "../components/ChoiceChip";
import { DebtHint } from "../components/DebtHint";
import { Avatar, Button, ErrorState, Spinner } from "../components/ui";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tdb } from "../i18n-debt";
import { tw } from "../i18n-workdays";
import { debtOf, debtText, type Debt, type DebtFields } from "../lib/debt";
import { itemLateLevel, LATE_CHIP, LATE_DOT, lateDays, lateLevel, daysLate, localToday, type LateDay, type LateLevel } from "../lib/overdue";
import { addDays, byDay, monthDays, monthGrid, monthOf, monthTitle, nextDues, overdueOn, shiftMonth, weekday, weekTitle, type Month, type NextDue } from "../lib/calendar";
import { closedEntries, liveEntry, sortEntries, sumEntries, weekEntries, weekOf, type PayKeys, type WeekEntry } from "../lib/calendarWeek";
import { flattenPages } from "../lib/board";
import { cardChips } from "../lib/cardChips";
import { cn } from "../lib/cn";
import { formatDate } from "../lib/format";
import { stateText, TONE } from "../lib/payState";
import { formatDecimal, formatFieldValue } from "../lib/views";
import { dayLookup, type DayInfo } from "../lib/workdays";
import { CalendarWeek, Flag, PaySums } from "./CalendarWeek";
import { itemSaveErrorText } from "../lib/approvals";

// ---------------------------------------------------------------------------
// Calendar (ADR-0023): the month's items by due date, Monday first, in the
// workspace's time zone. The visible weeks load with one ranged query
// (?due_from&due_to, sorted by due date) page by page up to a cap; items
// without a due date are listed beside the grid. Drag a card to another day
// (or onto the side list) to change or clear its due date. Phones get an
// agenda list of the month instead of the grid (ADR-0019).
// A day shows everyone due on it, with the payment and the view's columns: a
// week is as tall as its fullest day and the month scrolls (ADR-0163).
// A calendar may use a date field instead (ADR-0084): then the project's
// items load page by page up to the same cap, sit on their field's day,
// a drop sets the field, and nothing is late (a plan has no due date, so
// it never reaches the due-date digest).
// ---------------------------------------------------------------------------

const PAGE = 200;
/** Items one month loads at most (5 requests); more shows a hint to filter. */
const CALENDAR_CAP = 1000;
/** Least height of a week and least width of the month, in rem. */
const DAY_MIN = 4.25;
const GRID_MIN = 60;
const NO_DUE = "nodue";
/** The select fields cards show as chips (ADR-0087). */
const CardFields = createContext<readonly FieldDefinition[]>([]);

/** The fields behind a card's payment amount (ADR-0148): the report's plan
 *  field, and the cycle's paid field that hides it. Null: no amounts. */
const CardAmount = createContext<{ plan: string; paid: string } | null>(null);

/** What a customer's card says besides the name (ADR-0163): the payment and
 *  the view's columns. Null: the project has no payments. */
interface Detail { keys: PayKeys; rows: readonly FieldDefinition[]; flags: readonly FieldDefinition[]; today: string }
const CardDetail = createContext<Detail | null>(null);

/** A numeric field as text, "" when empty. */
function amountOf(item: Item, key: string | undefined): string {
  const v = key ? item.fields[key] : undefined;
  return typeof v === "number" || (typeof v === "string" && v !== "") ? formatDecimal(v) : "";
}

/** What the customer still has to pay this month; "" once paid or closed. */
function dueAmount(item: Item, by: { plan: string; paid: string } | null): string {
  if (!by || item.fields[by.paid] === true || item.status.category === "done" || item.status.category === "canceled") return "";
  return amountOf(item, by.plan);
}

/** How to add up a late customer's unpaid months (ADR-0157); null: no debts. */
const DebtRule = createContext<DebtFields | null>(null);

const useDebt = (item: Item): Debt | null => {
  return debtOf(item, use(DebtRule));
};

/** The whole debt and, past the first month, how many months it is for. */
const debtAmount = (d: Debt) => (
  <>
    {formatDecimal(d.total)}
    {d.months.length > 1 && ` · ${tdb.months(d.months.length)}`}
  </>
);

/** The debt on an overdue strip; without the rule, the month's amount. */
function LateAmount({ item }: { item: Item }) {
  const by = use(CardAmount);
  const debt = useDebt(item);
  const amount = debt ? debtAmount(debt) : dueAmount(item, by);
  return amount ? <span data-testid="calendar-late-amount" className="shrink-0 tabular-nums">{amount}</span> : null;
}

/** Status category as a dot colour on the card. */
const STATUS_DOT: Record<Item["status"]["category"], string> = {
  todo: "bg-zinc-400 dark:bg-zinc-500",
  in_progress: "bg-brand-500",
  done: "bg-emerald-600 dark:bg-emerald-500",
  canceled: "bg-zinc-300 dark:bg-zinc-600",
};

const collision: CollisionDetection = (args) => {
  const under = pointerWithin(args);
  return under.length > 0 ? under : rectIntersection(args);
};

function useRangeItems(ws: string, project: string, filters: ItemFilters, from: string, to: string, byField: boolean, enabled = true) {
  // By a date field every item is loaded (the server ranges due dates only).
  // "This month" is a list filter; the calendar shows the month it is on, so
  // the next month is not empty when the filter came along from the table.
  const f: ItemFilters = byField
    ? { ...filters, sort: "number" }
    : { ...filters, due: filters.due === "month" ? "" : (filters.due ?? ""), sort: "due", dueFrom: from, dueTo: to };
  const q = useInfiniteQuery({
    enabled,
    // Under keys.items: every item mutation refreshes the calendar too.
    queryKey: [...keys.items(ws, project), "calendar", f],
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) => {
      // The same filters as the list (queue, approval, blocked, SLA too), so
      // the grid never shows items the side list hides.
      const p = new URLSearchParams(itemsQueryString(f, pageParam));
      p.set("limit", String(PAGE));
      return api<ItemPage>("GET", path`/workspaces/${ws}/projects/${project}/items` + "?" + p.toString());
    },
    getNextPageParam: (last) => last.next_cursor,
  });
  const loaded = q.data?.pages.reduce((n, p) => n + p.items.length, 0) ?? 0;
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = q;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage && loaded < CALENDAR_CAP) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, loaded, fetchNextPage]);
  return { query: q, truncated: loaded >= CALENDAR_CAP && hasNextPage };
}

export function CalendarView({ ws, project, filters, dateField, cardFields = [], detailFields = [], month, week = null, today, onMonth, onWeek, members, canEdit, compact, onOpen }: {
  ws: string;
  project: string;
  filters: ItemFilters;
  /** Place items by this date field instead of the due date (ADR-0084). */
  dateField?: FieldDefinition | undefined;
  /** Select fields shown on cards as coloured chips (ADR-0087). */
  cardFields?: readonly FieldDefinition[];
  /** The view's columns: what a card of the week lists (ADR-0161). */
  detailFields?: readonly FieldDefinition[];
  month: Month;
  /** A day of the week to show instead of the month (ADR-0161). */
  week?: string | null;
  /** Today in the workspace's time zone, YYYY-MM-DD. */
  today: string;
  onMonth: (m: Month) => void;
  onWeek?: (day: string) => void;
  members: Map<string, Member>;
  canEdit: boolean;
  compact: boolean;
  onOpen: (n: number) => void;
}) {
  const toast = useToast();
  const grid = useMemo(() => monthGrid(month), [month]);
  const weeks = useMemo(() => Array.from({ length: grid.days.length / 7 }, (_, i) => grid.days.slice(i * 7, i * 7 + 7)), [grid]);
  const weekDays = useMemo(() => (week ? weekOf(week) : null), [week]);
  const from = weekDays?.[0] ?? (compact ? month + "-01" : grid.first);
  const to = weekDays?.[6] ?? (compact ? (monthDays(month).at(-1) ?? grid.last) : grid.last);
  const byField = dateField !== undefined;
  const range = useRangeItems(ws, project, filters, from, to, byField);
  const words = byField
    ? { none: tc.noValue(dateField.name), hint: tc.noValueHint(dateField.name), empty: tc.noValueEmpty(dateField.name), agendaEmpty: tc.agendaEmptyField(dateField.name) }
    : { none: tc.noDue, hint: tc.noDueHint, empty: tc.noDueEmpty, agendaEmpty: tc.agendaEmpty };
  // Weekends and holidays come from the workspace calendar (ADR-0027); until
  // it loads (or if it fails) the default Saturday/Sunday weekend is shown.
  const workCal = useWorkCalendar(ws, from, to);
  const lookup = useMemo(() => dayLookup(workCal.data), [workCal.data]);
  // A due filter other than "none" leaves nothing undated to show.
  const showUndated = !filters.due || filters.due === "none";
  const undatedQ = useItems(ws, project, { ...filters, due: "none", sort: "number" }, showUndated && !byField);
  // Overdue items, whatever month they fell due in: every day they have
  // been late is marked in its band colour (ADR-0057). The first page (the
  // longest overdue first) is enough for a month view. "month" is due by the
  // end of this month, earlier months included, so its late items show too.
  const lateFilter = !byField && (!filters.due || filters.due === "overdue" || filters.due === "month");
  const showLate = !compact && !week && lateFilter;
  // A late item stays on its unpaid month's date; its payment days since
  // then show as cards too (ADR-0148), on phones too. Guests cannot read
  // the cycle.
  const cycle = useCycle(ws, project, canEdit);
  const showNext = lateFilter && cycle.data?.enabled === true && cycle.data.due_day_field !== null && cycle.data.paid_field !== null;
  const report = useProjectRules(ws, project).data?.report ?? null;
  const plan = report?.plan_field;
  const paid = cycle.data?.paid_field;
  const amountBy = useMemo(() => (plan && paid ? { plan, paid } : null), [plan, paid]);
  const debtRule = useMemo(() => (showNext && paid && report
    ? { remaining: report.remaining_field, paid } : null), [showNext, paid, report]);
  const lateQ = useItems(ws, project, { ...filters, due: "overdue", sort: "due" }, showLate || showNext);
  // Coming months hold the expected payments of every customer, so they need
  // the items of the months before too.
  const plansAhead = showNext && monthOf(to) > monthOf(today);
  const planQ = useRangeItems(ws, project, filters, "", to, false, plansAhead);
  const update = useOptimisticUpdate(ws, project);
  const [drag, setDrag] = useState<Item | null>(null);
  // A tall month opens at today's week. Set by hand: scrollIntoView would move the page too.
  const gridRef = useCallback((el: HTMLDivElement | null) => {
    const cell = el?.querySelector<HTMLElement>("[data-today]");
    if (el && cell) el.scrollTop = cell.offsetTop - (el.querySelector<HTMLElement>('[role="row"]')?.offsetHeight ?? 0);
  }, []);

  // An item moved by a drop is optimistically updated in whichever list
  // holds it, so sort both lists by their current due date.
  // By a date field, each card is a copy dated by the field (and never
  // late); `source` keeps the real item for a drop.
  const { dated, undated, source } = useMemo(() => {
    const seen = new Set<string>();
    const source = new Map<string, Item>();
    const all = [...flattenPages(range.query.data?.pages ?? []), ...flattenPages(undatedQ.data?.pages ?? [])].filter((it) => {
      if (seen.has(it.id)) return false;
      seen.add(it.id);
      return true;
    }).map((it) => {
      if (!dateField) return it;
      source.set(it.id, it);
      const v = it.fields[dateField.key];
      return { ...it, due_date: typeof v === "string" && v !== "" ? v.slice(0, 10) : null, overdue: false };
    });
    const inRange = all.filter((it) => it.due_date !== null && it.due_date >= from && it.due_date <= to);
    inRange.sort((a, b) => (a.due_date ?? "").localeCompare(b.due_date ?? "") || a.number - b.number);
    return { dated: byDay(inRange), undated: showUndated ? all.filter((it) => it.due_date === null) : [], source };
  }, [range.query.data, undatedQ.data, from, to, showUndated, dateField]);

  const late = useMemo(
    () => (showLate ? lateDays(flattenPages(lateQ.data?.pages ?? []), grid.first, grid.last, today) : new Map<string, LateDay<Item>[]>()),
    [showLate, lateQ.data, grid.first, grid.last, today],
  );

  const next = useMemo(
    () => {
      if (!showNext) return new Map<string, NextDue[]>();
      const items = [...flattenPages(lateQ.data?.pages ?? []), ...(plansAhead ? flattenPages(planQ.query.data?.pages ?? []) : [])];
      return nextDues([...new Map(items.map((it) => [it.id, it])).values()], cycle.data, from, to, today);
    },
    [showNext, plansAhead, lateQ.data, planQ.query.data, cycle.data, from, to, today],
  );

  // A closed month is shown from its snapshot: its items are on the next one.
  const payKeys = useMemo(() => (!byField && report && paid ? { plan: report.plan_field, remaining: report.remaining_field, paid } : null), [byField, report, paid]);
  // A date says little inside its month, and a formula follows the rest.
  const detail = useMemo<Detail | null>(() => {
    if (!payKeys) return null;
    const own = new Set([payKeys.plan, payKeys.remaining, payKeys.paid]);
    const rest = detailFields.filter((f) => !own.has(f.key));
    return { keys: payKeys, today, flags: rest.filter((f) => f.type === "boolean"), rows: rest.filter((f) => !["boolean", "date", "formula", "long_text"].includes(f.type)) };
  }, [payKeys, detailFields, today]);
  const past = payKeys !== null && cycle.data?.enabled === true && monthOf(from) < monthOf(today);
  const closes = useCloses(ws, project, past);
  const months: Month[] = [];
  for (let m = monthOf(from); m <= monthOf(to); m = shiftMonth(m, 1)) months.push(m);
  const isClosed = (m: Month) => past && m < monthOf(today) && closes.data?.some((c) => c.period === m) === true;
  const shut = months.filter(isClosed);
  const snapshots = useSnapshots(ws, project, shut);
  // What a customer owes today, for the hover note of an unpaid past month.
  const debts = new Map(flattenPages(lateQ.data?.pages ?? []).flatMap((it) => {
    const d = debtOf(it, debtRule);
    return d ? [[it.number, d] as const] : [];
  }));
  const closed = new Map<Month, ReturnType<typeof closedEntries>>();
  shut.forEach((m, i) => {
    const rows = snapshots[i]?.data?.items;
    if (rows && cycle.data && payKeys) closed.set(m, closedEntries(rows, m, project, cycle.data, payKeys, debts));
  });
  const weekList = weekDays && weekEntries(weekDays, { dated, next, closed, keys: payKeys, today });
  /** A day of a closed month: who was due then; undefined on any other day. */
  const closedDay = (d: string) => (closed.has(monthOf(d)) ? sortEntries(closed.get(monthOf(d))?.get(d) ?? []) : undefined);

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 250, tolerance: 8 } }),
    useSensor(KeyboardSensor, { keyboardCodes: { start: ["Space"], cancel: ["Escape"], end: ["Space", "Enter"] } }),
  );

  const move = (shown: Item, due: string | null) => {
    if (!canEdit || shown.due_date === due) return;
    const real = source.get(shown.id);
    if (dateField && real) {
      const key = dateField.key;
      update.mutate(
        { item: real, patch: { fields: { [key]: due } }, optimistic: { ...real, fields: { ...real.fields, [key]: due } } },
        {
          onSuccess: (saved) => { toast("success", tc.movedField(saved.key, dateField.name, due ? formatDate(due) : "—")); },
          onError: (err) => { toast("error", itemSaveErrorText(err, t.errorGeneric)); },
        },
      );
      return;
    }
    const item = shown;
    update.mutate(
      { item, patch: { due_date: due }, optimistic: { ...item, due_date: due, overdue: overdueOn(item, due, today) } },
      {
        onSuccess: (saved) => { toast("success", tc.moved(saved.key, due ? formatDate(due) : tc.noDue)); },
        onError: (err) => { toast("error", itemSaveErrorText(err, t.errorGeneric)); },
      },
    );
  };
  const onDragStart = ({ active }: DragStartEvent) => {
    setDrag((active.data.current as { item?: Item } | undefined)?.item ?? null);
  };
  const onDragEnd = ({ active, over }: DragEndEvent) => {
    setDrag(null);
    const item = (active.data.current as { item?: Item } | undefined)?.item;
    const target = over ? String(over.id) : null;
    if (!item || !target) return;
    move(item, target === NO_DUE ? null : target.slice("day:".length));
  };

  const header = (
    <div className="flex flex-wrap items-center gap-2 border-b border-zinc-200 bg-white px-3 py-2 dark:border-zinc-800 dark:bg-zinc-900 md:px-4">
      <Button aria-label={week ? tc.prevWeek : tc.prevMonth} className="pointer-coarse:min-w-11" onClick={() => { if (week) onWeek?.(addDays(from, -7)); else onMonth(shiftMonth(month, -1)); }}>
        <span aria-hidden>‹</span>
      </Button>
      <h2 className="min-w-36 text-center text-sm font-semibold" aria-live="polite" data-testid="calendar-month">
        {week ? weekTitle(from, to) : monthTitle(month)}
      </h2>
      <Button aria-label={week ? tc.nextWeek : tc.nextMonth} className="pointer-coarse:min-w-11" onClick={() => { if (week) onWeek?.(addDays(from, 7)); else onMonth(shiftMonth(month, 1)); }}>
        <span aria-hidden>›</span>
      </Button>
      {week ? (today < from || today > to) && <Button onClick={() => { onWeek?.(today); }}>{tc.thisWeek}</Button>
        : monthOf(today) !== month && <Button onClick={() => { onMonth(monthOf(today)); }}>{tc.thisMonth}</Button>}
      {(range.query.isFetching || undatedQ.isFetching || planQ.query.isFetching) && <span className="text-xs text-zinc-500 dark:text-zinc-400">{t.loading}</span>}
      {(range.truncated || planQ.truncated) && <span role="status" className="text-xs text-amber-700 dark:text-amber-400">{tc.truncated(CALENDAR_CAP)}</span>}
      {onWeek && (
        <span role="group" aria-label={tc.modeLabel} className="ml-auto flex shrink-0 gap-1">
          <Button aria-pressed={!week} variant={week ? "secondary" : "primary"} onClick={() => { if (week) onMonth(monthOf(from <= today && today <= to ? today : from)); }}>{tc.modeMonth}</Button>
          <Button aria-pressed={week !== null} variant={week ? "primary" : "secondary"} onClick={() => { if (!week) onWeek(monthOf(today) === month ? today : month + "-01"); }}>{tc.modeWeek}</Button>
        </span>
      )}
    </div>
  );

  if (range.query.isPending) return <div className="flex h-full flex-col">{header}<Spinner /></div>;
  if (range.query.isError) return <div className="flex h-full flex-col">{header}<ErrorState error={range.query.error} onRetry={() => void range.query.refetch()} /></div>;

  const stored = [cycle, closes, ...snapshots];
  const failed = stored.find((q) => q.isError && q.fetchStatus === "idle");
  // Not the live items first and the closed month's a moment later. The month
  // itself is worth showing without them, a guest or a failed read included.
  const waiting = stored.some((q) => q.isLoading);
  if (weekDays && failed) return <div className="flex h-full flex-col">{header}<ErrorState error={failed.error} onRetry={() => void failed.refetch()} /></div>;
  if (waiting && monthOf(from) < monthOf(today)) return <div className="flex h-full flex-col">{header}<Spinner /></div>;
  const filtered = filters.q !== "" || filters.assignee !== "" || Object.entries(filters).some(([k, v]) => !["q", "assignee", "sort", "due"].includes(k) && (typeof v === "object" ? Object.keys(v as object).length > 0 : Boolean(v)));
  /** What to know about these months: closed, or nothing was kept. */
  const noteOf = (list: readonly Month[]) => [
    ...list.filter((m) => closed.has(m)).map((m) => tc.weekClosed(monthTitle(m))),
    ...(filtered && list.some((m) => closed.has(m)) ? [tc.weekNoFilter] : []),
    ...(past && closes.data ? list.filter((m) => m < monthOf(today) && !isClosed(m)).map((m) => tc.weekNoData(monthTitle(m))) : []),
  ].join(" ") || null;

  if (weekList) {
    return (
      <div className="flex h-full flex-col">
        {header}
        <CalendarWeek days={weekDays} entries={weekList} today={today} compact={compact} fields={detailFields} keys={payKeys} members={members} info={lookup.info} note={noteOf(months)} onOpen={onOpen} />
      </div>
    );
  }

  const monthNote = failed && past ? t.errorGeneric : noteOf([month]);
  const sums = monthNote && (
    <PaySums note={monthNote} sum={closed.has(month) ? sumEntries([...(closed.get(month)?.values() ?? [])].flat()) : null} />
  );

  if (compact) {
    const days = monthDays(month).filter((d) => closedDay(d)?.length ?? (dated.has(d) || next.has(d)));
    return (
      <CardFields value={cardFields}><CardAmount value={amountBy}><DebtRule value={debtRule}><CardDetail value={detail}>
      <div className="flex h-full flex-col">
        {header}
        {sums}
        <div className="min-h-0 flex-1 overflow-y-auto" data-testid="calendar-agenda">
          {days.length === 0 && <p className="px-4 py-6 text-center text-sm text-zinc-500 dark:text-zinc-400">{words.agendaEmpty}</p>}
          {days.map((d) => (
            <section key={d} aria-labelledby={`agenda-${d}`} className="border-b border-zinc-200 dark:border-zinc-800">
              <h3 id={`agenda-${d}`} className={cn("sticky top-0 z-[1] bg-zinc-50 px-3 py-1.5 text-xs font-medium text-zinc-600 dark:bg-zinc-950 dark:text-zinc-400", d === today && "text-brand-700 dark:text-brand-400")}>
                {tc.weekdaysLong[weekday(d)]}, {formatDate(d)}{d === today ? ` · ${tc.today}` : ""}
                <DayNote info={lookup.info(d)} />
              </h3>
              <ul>
                {closedDay(d)?.map((e) => <li key={"closed:" + String(e.number)} className="px-3 py-1.5"><ClosedCard entry={e} members={members} onOpen={onOpen} /></li>)}
                {(closed.has(month) ? [] : dated.get(d) ?? []).map((it) => (
                  <li key={it.id}>
                    <AgendaRow item={it} members={members} onOpen={onOpen} />
                  </li>
                ))}
                {(closed.has(month) ? [] : next.get(d) ?? []).map((n) => (
                  <li key={"next:" + n.item.id} className="px-3 py-1.5">
                    <NextCard today={today} next={n} report={report} members={members} onOpen={onOpen} className="min-h-11 text-sm" />
                  </li>
                ))}
              </ul>
            </section>
          ))}
          {showUndated && (
            <details className="border-b border-zinc-200 dark:border-zinc-800">
              <summary className="min-h-11 content-center px-3 text-sm font-medium">
                {words.none} ({undated.length}{undatedQ.hasNextPage ? "+" : ""})
              </summary>
              <ul>
                {undated.map((it) => (
                  <li key={it.id}>
                    <AgendaRow item={it} members={members} onOpen={onOpen} />
                  </li>
                ))}
              </ul>
              {undatedQ.hasNextPage && (
                <div className="p-3"><Button onClick={() => void undatedQ.fetchNextPage()} disabled={undatedQ.isFetchingNextPage}>{tc.loadMore}</Button></div>
              )}
            </details>
          )}
        </div>
      </div>
      </CardDetail></DebtRule></CardAmount></CardFields>
    );
  }

  return (
    <CardFields value={cardFields}><CardAmount value={amountBy}><DebtRule value={debtRule}><CardDetail value={detail}>
    <DndContext sensors={sensors} collisionDetection={collision} onDragStart={onDragStart} onDragCancel={() => { setDrag(null); }} onDragEnd={onDragEnd}>
      <div className="flex h-full flex-col">
        {header}
        {sums}
        <div className="flex min-h-0 flex-1">
          <div role="grid" aria-label={monthTitle(month)} data-testid="calendar-grid" key={month} ref={gridRef} className="relative min-w-0 flex-1 overflow-auto">
            <div className="flex min-h-full flex-col" style={{ minWidth: `${String(GRID_MIN)}rem` }}>
            {/* The weekday names and the weeks are rows of one grid (WAI-ARIA). */}
            <div role="row" className="sticky top-0 z-10 grid grid-cols-7 border-b border-zinc-200 bg-white text-xs dark:bg-zinc-950 font-medium text-zinc-500 dark:text-zinc-400 dark:border-zinc-800">
              {tc.weekdays.map((w, i) => (
                <span
                  key={w}
                  role="columnheader"
                  title={tc.weekdaysLong[i]}
                  className="px-2 py-1.5"
                >
                  {w}
                </span>
              ))}
            </div>
            <div
              role="rowgroup"
              className="grid flex-1 grid-cols-7"
              style={{ gridTemplateRows: `repeat(${String(weeks.length)}, minmax(${String(DAY_MIN)}rem, auto))` }}
            >
              {weeks.map((week) => (
                <div key={week[0]} role="row" className="contents">
                  {week.map((d) => (
                    <DayCell
                      key={d}
                      day={d}
                      inMonth={monthOf(d) === month}
                      today={d === today}
                      info={lookup.info(d)}
                      closed={closedDay(d)}
                      items={dated.get(d) ?? []}
                      late={late.get(d) ?? []}
                      next={next.get(d) ?? []}
                      todayDate={today}
                      report={report}
                      members={members}
                      canEdit={canEdit}
                      onOpen={onOpen}
                    />
                  ))}
                </div>
              ))}
            </div>
            </div>
          </div>
          {showUndated && (
            <UndatedList
              words={words}
              items={undated}
              hasMore={undatedQ.hasNextPage}
              loadingMore={undatedQ.isFetchingNextPage}
              loadMore={() => void undatedQ.fetchNextPage()}
              members={members}
              canEdit={canEdit}
              onOpen={onOpen}
            />
          )}
        </div>
      </div>
      <DragOverlay dropAnimation={null}>{drag ? <CardBody item={drag} members={members} className="shadow-lg ring-2 ring-brand-500" /> : null}</DragOverlay>
    </DndContext>
    </CardDetail></DebtRule></CardAmount></CardFields>
  );
}


/** Accessible text for a non-working day or a transferred working day. */
function dayNote(info: DayInfo): string | null {
  if (info.kind === "holiday") return tw.holidayLabel(info.name ?? "");
  if (info.kind === "workday") return tw.workdayLabel(info.name ?? "");
  if (info.kind === "weekend") return tw.weekendLabel;
  return null;
}

function DayNote({ info }: { info: DayInfo }) {
  if (info.kind !== "holiday" && info.kind !== "workday") return null;
  return (
    <span className={cn("ml-1 font-normal", info.kind === "holiday" ? "text-amber-800 dark:text-amber-300" : "text-emerald-800 dark:text-emerald-300")}>
      · {info.name}
    </span>
  );
}

/** A later payment day: of an unpaid customer, or of anyone in a coming
 *  month. The same card as any other, but not one to drag, since the item itself is still on its own date. Once the
 *  day has passed unpaid it is red: a second month is now owed. Until then
 *  only its dot says how late the customer already is. What it stands for is
 *  in the tooltip and the accessible name. */
function NextCard({ next, today, report, members, onOpen, className }: {
  next: NextDue; today: string; report: ReportConfig | null; members: Map<string, Member>; onOpen: (n: number) => void; className?: string;
}) {
  const { item } = next;
  const detail = use(CardDetail);
  const missed = next.day < today;
  // A coming month says it is only expected, unless an earlier one is still owed.
  const owed = item.overdue && item.due_date;
  const amount = amountOf(item, report?.plan_field);
  const owes = useDebt(item);
  const about = owed ? tc.nextPaymentTitle(amount, formatDate(owed), owes ? formatDecimal(owes.total) : amountOf(item, report?.remaining_field)) : tc.plannedPaymentTitle(amount);
  // Once the day has passed, the whole debt is what counts.
  const debt = missed ? owes : null;
  const title = `${item.key} ${item.title}. ${debt ? debtText(debt, formatDecimal) : about}`;
  const chips = cardChips(item, use(CardFields)).map((c) => c.title ?? c.label);
  return (
    <DebtHint debt={debt} money={formatDecimal} className="block min-w-0">
    <button
      type="button"
      title={debt ? undefined : title}
      aria-label={[title, ...(next.planned ? [] : [item.status.name]), ...(missed ? [t.overdue] : []), ...chips].join(", ")}
      onClick={() => { onOpen(item.number); }}
      className="block w-full min-w-0 rounded-md text-left focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none"
    >
      <CardBody data-testid="calendar-next" item={{ ...item, overdue: missed }} level={missed ? 3 : 0} dot={missed ? 3 : itemLateLevel(item, today)} members={members} entry={detail && liveEntry(item, next.day, detail.keys, today, next.planned)} ahead className={className} />
    </button>
    </DebtHint>
  );
}

function DayCell({ day, inMonth, today, info, closed: past, items, late, next, todayDate, report, members, canEdit, onOpen }: {
  day: string; inMonth: boolean; today: boolean; info: DayInfo; closed: WeekEntry[] | undefined; items: Item[]; late: LateDay<Item>[]; next: NextDue[]; todayDate: string; report: ReportConfig | null; members: Map<string, Member>; canEdit: boolean;
  onOpen: (n: number) => void;
}) {
  const { setNodeRef, isOver } = useDroppable({ id: "day:" + day, disabled: !canEdit });
  // The day's own cards come first (open ones before done), then next
  // payments, then late strips.
  const closed = (it: Item) => it.status.category === "done" || it.status.category === "canceled";
  // A day of a closed month shows what was kept of it instead (ADR-0162).
  const entries = [
    ...(past ? past.map((c) => ({ kind: "closed" as const, c })) : [
      ...[...items].sort((a, b) => Number(closed(a)) - Number(closed(b))).map((it) => ({ kind: "item" as const, it })),
      ...next.map((n) => ({ kind: "next" as const, n })),
    ]),
    ...late.map((l) => ({ kind: "late" as const, l })),
  ];
  const note = dayNote(info);
  const label = `${tc.weekdaysLong[weekday(day)]}, ${formatDate(day)}${note ? ` (${note})` : ""}`;
  return (
    <div
      ref={setNodeRef}
      role="gridcell"
      aria-label={tc.dayItems(label, past?.length ?? items.length)}
      data-day={day}
      data-today={(today && inMonth) || undefined}
      data-nonworking={info.working ? undefined : (info.kind ?? undefined)}
      title={info.name ?? undefined}
      className={cn(
        "flex min-w-0 flex-col gap-1 border-r border-b border-zinc-200 px-1 pt-0.5 pb-1 dark:border-zinc-800",
        !info.working && "bg-zinc-100/60 dark:bg-zinc-900/60",
        info.kind === "holiday" && "bg-amber-50/80 dark:bg-amber-950/30",
        !inMonth && "bg-zinc-50/70 text-zinc-500 dark:text-zinc-400 dark:bg-zinc-900/40",
        isOver && "bg-brand-50 ring-2 ring-brand-500 ring-inset dark:bg-brand-950/40",
      )}
    >
      <span aria-hidden className="flex h-5 min-w-0 shrink-0 items-center gap-1">
        {(info.kind === "holiday" || info.kind === "workday") && (
          <span className={cn("min-w-0 flex-1 truncate text-2xs", info.kind === "holiday" ? "text-amber-800 dark:text-amber-300" : "text-emerald-800 dark:text-emerald-300")}>
            {info.name}
          </span>
        )}
        <span className={cn("ml-auto px-1 text-xs tabular-nums", today && "rounded-full bg-brand-600 px-1.5 font-semibold text-white")}>
          {Number(day.slice(8))}
        </span>
      </span>
      {entries.map((e) => (e.kind === "closed"
        ? <ClosedCard key={"closed:" + String(e.c.number)} entry={e.c} members={members} onOpen={onOpen} />
        : e.kind === "item"
        ? <DraggableCard key={e.it.id} item={e.it} members={members} canEdit={canEdit} onOpen={onOpen} />
        : e.kind === "next"
        ? <NextCard key={"next:" + e.n.item.id} today={todayDate} next={e.n} report={report} members={members} onOpen={onOpen} />
        : <LateStrip key={"late:" + e.l.item.id} late={e.l} onOpen={onOpen} />))}
    </div>
  );
}

/** A customer's details side by side, so a card stays short: an amount with
 *  its name, a column's value alone (its name is in the tooltip). */
function Facts({ money, values, flags }: {
  money: readonly (readonly [string, string])[]; values: readonly (readonly [string, string, string])[]; flags: readonly (readonly [string, boolean])[];
}) {
  if (money.length + values.length + flags.length === 0) return null;
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-2xs leading-4 text-zinc-700 dark:text-zinc-300">
      {money.map(([name, v]) => <span key={name} className="tabular-nums">{name} <b className="text-zinc-900 dark:text-zinc-100">{v}</b></span>)}
      {values.map(([k, name, v]) => <span key={k} title={`${name}: ${v}`} className="max-w-full truncate tabular-nums"><span className="sr-only">{name}: </span>{v}</span>)}
      {flags.map(([name, on]) => <Flag key={name} name={name} on={on} />)}
    </span>
  );
}

/** A customer of a closed month (ADR-0162), with the same details. */
function ClosedCard({ entry: e, members, onOpen }: { entry: WeekEntry; members: Map<string, Member>; onOpen: (n: number) => void }) {
  const detail = use(CardDetail);
  const values = (detail?.rows ?? []).map((f) => [f.key, f.name, formatFieldValue(f, e.fields[f.key], members)] as const).filter(([, , v]) => v !== "");
  return (
    <DebtHint debt={e.debt} money={formatDecimal} className="block min-w-0">
      <button
        type="button"
        data-testid="calendar-closed"
        data-state={e.state}
        onClick={() => { onOpen(e.number); }}
        className={cn("block w-full min-w-0 overflow-hidden rounded-md border bg-white text-left text-xs hover:shadow-sm focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:bg-zinc-900", TONE[e.state].border)}
      >
        <span className={cn("block px-1.5 py-0.5", TONE[e.state].head)}>
          <span className="block leading-tight font-semibold wrap-break-word">{e.title}</span>
          <span className="flex flex-wrap justify-between gap-x-2">
            <span>{stateText(e)}</span>
            <span className="font-semibold tabular-nums">{formatDecimal(e.state === "paid" ? e.plan : e.rest)}</span>
          </span>
        </span>
        <span className="block px-1.5 py-1 empty:hidden">
          <Facts
            money={[
              ...(e.state === "partly" ? [[tc.weekPaidOne, formatDecimal(e.paid)] as const] : []),
              ...(e.debt ? [[tdb.total, formatDecimal(e.debt.total)] as const] : []),
            ]}
            values={values}
            flags={(detail?.flags ?? []).map((f) => [f.name, e.fields[f.key] === true])}
          />
        </span>
      </button>
    </DebtHint>
  );
}

/** One day an unpaid customer has been late. */
function LateStrip({ late: l, onOpen }: { late: LateDay<Item>; onOpen: (n: number) => void }) {
  const debt = useDebt(l.item);
  return (
    <DebtHint debt={debt} money={formatDecimal} className="block min-w-0">
      <button
        type="button"
        data-testid="calendar-late"
        data-late={l.level}
        title={`${l.item.key} ${l.item.title} · ${t.lateBy(l.days)}`}
        onClick={() => { onOpen(l.item.number); }}
        className={cn("flex h-5 w-full min-w-0 items-center gap-1 rounded px-1 text-left text-2xs", LATE_CHIP[l.level])}
      >
        <span className="min-w-0 flex-1 truncate">{l.item.title}</span>
        <LateAmount item={l.item} />
        <span className="shrink-0 rounded bg-black/10 px-1 text-2xs tabular-nums dark:bg-white/15">{l.days}</span>
        <span className="sr-only">{t.lateBy(l.days)}</span>
      </button>
    </DebtHint>
  );
}

function UndatedList({ words, items, hasMore, loadingMore, loadMore, members, canEdit, onOpen }: {
  words: { none: string; hint: string; empty: string };
  items: Item[]; hasMore: boolean; loadingMore: boolean; loadMore: () => void; members: Map<string, Member>; canEdit: boolean; onOpen: (n: number) => void;
}) {
  const { setNodeRef, isOver } = useDroppable({ id: NO_DUE, disabled: !canEdit });
  // Empty, it only is a place to drop on: a narrow strip, so the days get
  // the room. It keeps its width while a card is dragged.
  if (items.length === 0 && !hasMore) {
    return (
      <aside
        ref={setNodeRef}
        aria-label={words.none}
        title={canEdit ? `${words.empty}. ${words.hint}` : words.empty}
        data-testid="calendar-undated"
        className={cn("flex w-9 shrink-0 justify-center border-l border-zinc-200 pt-3 text-xs text-zinc-500 dark:border-zinc-800 dark:text-zinc-400", isOver && "bg-brand-50 dark:bg-brand-950/40")}
      >
        <span className="[writing-mode:vertical-rl]">{words.empty}</span>
      </aside>
    );
  }
  return (
    <aside
      ref={setNodeRef}
      aria-label={words.none}
      data-testid="calendar-undated"
      className={cn("flex w-64 shrink-0 flex-col border-l border-zinc-200 dark:border-zinc-800 max-lg:w-52", isOver && "bg-brand-50 dark:bg-brand-950/40")}
    >
      <h3 className="border-b border-zinc-200 px-3 py-2 text-sm font-medium dark:border-zinc-800">{words.none}</h3>
      {canEdit && <p className="px-3 pt-2 text-xs text-zinc-500 dark:text-zinc-400">{words.hint}</p>}
      <div className="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto p-2">
        {items.map((it) => <DraggableCard key={it.id} item={it} members={members} canEdit={canEdit} onOpen={onOpen} />)}
        {hasMore && <Button onClick={loadMore} disabled={loadingMore}>{tc.loadMore}</Button>}
      </div>
    </aside>
  );
}

function DraggableCard({ item, members, canEdit, onOpen }: {
  item: Item; members: Map<string, Member>; canEdit: boolean; onOpen: (n: number) => void;
}) {
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({ id: item.id, data: { item }, disabled: !canEdit });
  const chips = cardChips(item, use(CardFields)).map((c) => c.title ?? c.label);
  const plan = dueAmount(item, use(CardAmount));
  const debt = useDebt(item);
  const amount = debt ? debtText(debt, formatDecimal) : plan;
  return (
    <DebtHint debt={isDragging ? null : debt} money={formatDecimal} className="block min-w-0">
    <CardBody
      ref={setNodeRef}
      {...listeners}
      {...attributes}
      item={item}
      members={members}
      aria-roledescription={canEdit ? tc.dragHint : undefined}
      aria-label={[`${item.key} ${item.title}`, item.status.name, ...(amount ? [amount] : []), ...chips].join(", ")}
      onClick={() => { onOpen(item.number); }}
      onKeyDown={(e) => {
        // Space and Enter are taken by the keyboard sensor while dragging.
        if (e.key === "Enter" && !isDragging) onOpen(item.number);
        listeners?.onKeyDown?.(e);
      }}
      className={cn("cursor-pointer", isDragging && "opacity-40", canEdit && "select-none [-webkit-touch-callout:none]")}
    />
    </DebtHint>
  );
}

function CardBody({ item, members, entry: given, ahead = false, level: fixedLevel, dot: fixedDot, className, style, ref, ...rest }: {
  item: Item; members: Map<string, Member>;
  /** The payment to show; by default the one of the due date. */
  entry?: WeekEntry | null;
  /** A later payment day: the yes/no columns are not about that month. */
  ahead?: boolean;
  /** Lateness band to show; by default it follows the item's due date. */
  level?: LateLevel;
  /** Lateness band of the dot; by default the card's own. */
  dot?: LateLevel; ref?: Ref<HTMLDivElement>;
} & HTMLAttributes<HTMLDivElement>) {
  const defs = use(CardFields);
  const chips = cardChips(item, defs);
  const plan = dueAmount(item, use(CardAmount));
  const debt = useDebt(item);
  const amount = debt ? debtAmount(debt) : plan;
  const detail = use(CardDetail);
  const found = given === undefined ? (detail && item.due_date ? liveEntry(item, item.due_date, detail.keys, detail.today) : null) : given;
  const entry = found && found.state !== "none" ? found : null;
  const onChips = new Set(defs.map((f) => f.key));
  const values = detail && entry ? detail.rows.filter((f) => !onChips.has(f.key)).map((f) => [f.key, f.name, formatFieldValue(f, item.fields[f.key], members)] as const).filter(([, , v]) => v !== "") : [];
  const flags = detail && entry && !ahead ? detail.flags.filter((f) => !onChips.has(f.key)) : [];
  const name = item.assignee_id ? (members.get(item.assignee_id)?.display_name ?? "…") : null;
  const level = fixedLevel ?? (item.overdue && item.due_date ? lateLevel(Math.max(1, daysLate(item.due_date, localToday()))) : 0);
  const dot = fixedDot ?? level;
  const done = item.status.category === "done" || item.status.category === "canceled";
  // The first choice chip's colour marks the card's left edge, unless
  // lateness does; badges (ADR-0105) never do.
  const accent = !level ? chips.find((c) => c.color && !c.badge)?.color : undefined;
  return (
    <div
      ref={ref}
      data-testid="calendar-item"
      data-overdue={item.overdue || undefined}
      data-accent={accent ?? undefined}
      {...rest}
      style={accent ? { ...style, "--accent": accent } as CSSProperties : style}
      className={cn(
        "flex min-w-0 rounded-md px-1.5 text-left text-xs shadow-xs transition-shadow hover:shadow-sm focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none",
        "flex-col justify-center gap-0.5 py-0.5",
        // A late card is filled like the strips of its late days.
        level ? LATE_CHIP[level] : entry?.state === "paid" ? cn("border", TONE.paid.head, TONE.paid.border) : "bg-white ring-1 ring-zinc-200 hover:ring-zinc-300 dark:bg-zinc-900 dark:ring-zinc-700",
        accent && "border-l-[3px] border-l-(--accent)",
        done && !entry && "opacity-85",
        className,
      )}
    >
      <span className="flex min-w-0 items-start gap-1.5">
        {/* The status colour, or how late the item is (ADR-0057 bands). */}
        <span aria-hidden data-testid="calendar-dot" data-late={dot || undefined} title={item.status.name} className={cn("mt-0.5 size-2 shrink-0 rounded-full", dot ? LATE_DOT[dot] : STATUS_DOT[item.status.category])} />
        {!entry && <span className={cn("shrink-0 font-mono text-2xs", !level && "text-zinc-600 dark:text-zinc-300")}>{item.key}</span>}
        <span className={cn("min-w-0 flex-1 leading-tight font-medium wrap-break-word", entry && "font-semibold", item.status.category === "done" && !entry && "text-zinc-600 line-through dark:text-zinc-300")}>{item.title}</span>
        <span className="sr-only">{item.status.name}</span>
        {item.overdue && <span className="sr-only">{t.overdue}</span>}
        {name && <Avatar name={name} />}
      </span>
      {(amount || entry) && (
        <span className={cn("flex flex-wrap justify-between gap-x-2", !level && entry?.state !== "paid" && "text-zinc-600 dark:text-zinc-400")}>
          {entry && <span>{stateText(entry)}</span>}
          {amount && <span data-testid="calendar-amount" className="font-semibold tabular-nums">{amount}</span>}
        </span>
      )}
      {entry && (
        <span className="-mx-1.5 -mb-0.5 block rounded-b-md bg-white px-1.5 py-1 font-normal empty:hidden dark:bg-zinc-900" data-testid="calendar-detail">
          <Facts
            money={entry.state === "paid" || (debt === null && entry.paid === 0) ? [] : [
              ...(entry.plan === entry.rest && debt?.total === entry.rest ? [] : [[tc.weekRest, formatDecimal(entry.rest)] as const]),
              ...(entry.paid > 0 ? [[tc.weekPaidOne, formatDecimal(entry.paid)] as const] : []),
            ]}
            values={values}
            flags={flags.map((f) => [f.name, item.fields[f.key] === true])}
          />
        </span>
      )}
      {chips.length > 0 && (
        <span className="flex min-w-0 flex-wrap items-center gap-1" data-testid="calendar-chips">
          {chips.map((c) => (c.badge
            ? (
              <span key={c.key} title={c.title} data-testid="calendar-badge" className="max-w-full truncate rounded bg-emerald-600 px-1 text-2xs font-medium text-white dark:bg-emerald-500 dark:text-emerald-950">
                {c.title ? <><span aria-hidden>{c.label}</span><span className="sr-only">{c.title}</span></> : c.label}
              </span>
            )
            : c.color
            ? <ChoiceChip key={c.key} color={c.color} text={c.label} className="max-w-full truncate px-1 py-0 text-2xs" />
            : <span key={c.key} className="max-w-full truncate rounded bg-zinc-100 px-1 text-2xs text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300">{c.label}</span>))}
        </span>
      )}
    </div>
  );
}

function AgendaRow({ item, members, onOpen }: { item: Item; members: Map<string, Member>; onOpen: (n: number) => void }) {
  return (
    <button type="button" onClick={() => { onOpen(item.number); }} className="block w-full px-3 py-1.5 text-left">
      <CardBody item={item} members={members} className="min-h-11 text-sm" />
    </button>
  );
}
