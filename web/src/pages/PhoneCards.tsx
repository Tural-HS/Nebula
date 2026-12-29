import { useVirtualizer } from "@tanstack/react-virtual";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import type { ReportConfig } from "../api/hooks";
import type { FieldDefinition, Item, Member } from "../api/types";
import { SignalCell, StatusText } from "../components/Signals";
import { useToast } from "../components/toast-context";
import { usePaymentUndo } from "../components/usePaymentUndo";
import { Button, Dialog, DueChip } from "../components/ui";
import { t } from "../i18n";
import { tm } from "../i18n-mobile";
import { PickMark } from "../components/PickMark";
import { tc } from "../i18n-calendar";
import { cn } from "../lib/cn";
import { useLongPress, type HoldHandlers } from "../lib/useLongPress";
import type { InlineEdit } from "../lib/inline";
import { itemLateLevel, LATE_CELL, type LateLevel } from "../lib/overdue";
import { callHref, cardColumns, payGroups, payTotals, type PayCard, type PayFields, type PayGroup } from "../lib/phoneCards";
import type { TableSelection } from "./ItemTable";
import { setPhoneList, usePhoneList } from "../lib/phoneList";
import { amountText, columnHeader, fieldKey, formatFieldValue, isFieldColumn, withUnit } from "../lib/views";

// ---------------------------------------------------------------------------
// The phone's list as cards (ADR-0153). A payments project (one with a report
// panel, ADR-0066) is grouped by urgency and shows how much of the month is
// in; any other project gets one plain card per item. A card slides left to
// "call" and "paid"; both are also in the item panel a tap opens.
// ---------------------------------------------------------------------------

/** More rows than this are not fetched ahead just to complete the groups. */
const EAGER_ROWS = 500;

const HINT_KEY = "nebula.cardHint";
const hintSeen = () => {
  try {
    return localStorage.getItem(HINT_KEY) === "1";
  } catch {
    return true; // storage blocked: do not repeat it on every page
  }
};

type Row =
  | { kind: "switch" }
  | { kind: "strip" }
  | { kind: "hint" }
  | { kind: "group"; group: PayGroup; count: number; remaining: number }
  | { kind: "pay"; card: PayCard }
  | { kind: "item"; item: Item };

export interface PhoneCardsProps {
  items: Item[];
  /** The view's columns: what a plain card shows when the project chose nothing. */
  columns: readonly string[];
  /** The project's card fields (at most four); empty = from the columns. */
  cardFields: readonly string[];
  fields: ReadonlyMap<string, FieldDefinition>;
  members: Map<string, Member>;
  report: ReportConfig | null;
  /** The cycle's paid checkbox; null when the project has none. */
  paidField: string | null;
  /** The list is this month's (the due filter), so its total is the month's. */
  monthList: boolean;
  /** Items matching the filters (all pages). */
  count: number | undefined;
  today: string;
  hasMore: boolean;
  loadingMore: boolean;
  loadMore: () => void;
  onOpen: (n: number) => void;
  /** Absent for read-only users: no "paid" then. */
  inline?: InlineEdit | undefined;
  /** Picking cards for a bulk change (ADR-0154); absent for read-only users. */
  selection?: TableSelection | undefined;
}

export function PhoneCards({ selection, items, columns, cardFields, fields, members, report, paidField, monthList, count, today, hasMore, loadingMore, loadMore, onOpen, inline }: PhoneCardsProps) {
  const [confirming, setConfirming] = useState<PayCard | null>(null);
  const [saving, setSaving] = useState(false);
  const [hint, setHint] = useState(() => !hintSeen());
  const toast = useToast();
  const undo = usePaymentUndo(inline?.ws ?? "", inline?.project ?? "");

  const pay = useMemo((): PayFields | null => (report ? { plan: report.plan_field, remaining: report.remaining_field, paid: paidField } : null), [report, paidField]);
  const groups = useMemo(() => (pay ? payGroups(items, pay, today) : []), [pay, items, today]);
  const totals = useMemo(() => payTotals(groups), [groups]);
  const planDef = report ? fields.get(report.plan_field) : undefined;
  const money = (n: number) => withUnit(amountText(n, planDef), planDef).replace(/[.,]00(?=\D|$)/, "");

  const picking = selection?.picking === true;
  const hold = useLongPress(picking ? undefined : selection?.start);
  // While picking, a card has one meaning: ticked or not.
  const pick = (it: Item) => (picking ? { on: selection.selected.has(it.number), label: tc.select(it.key), toggle: () => { selection.toggle(it.number); } } : undefined);

  const slides = (it: Item) => callHref(it, fields) !== null;
  const showHint = hint && items.some((it) => slides(it) || (pay !== null && inline !== undefined));
  const rows = useMemo((): Row[] => {
    // Everything above the cards scrolls away with them: a phone needs the room.
    const head: Row[] = showHint ? [{ kind: "hint" }] : [];
    if (!pay) return [{ kind: "switch" }, ...head, ...items.map((item): Row => ({ kind: "item", item }))];
    return [
      { kind: "switch" }, { kind: "strip" }, ...head,
      ...groups.flatMap((g): Row[] => [
        { kind: "group", group: g.group, count: g.cards.length, remaining: g.remaining },
        ...g.cards.map((card): Row => ({ kind: "pay", card })),
      ]),
    ];
  }, [pay, items, groups, showHint]);

  const scrollRef = useRef<HTMLDivElement>(null);
  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Virtual is designed for this usage
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: (i) => ({ switch: 52, strip: 68, hint: 40, group: 40, pay: 116, item: 104 })[rows[i]?.kind ?? "item"],
    getItemKey: (i) => {
      const r = rows[i];
      if (!r) return i;
      return r.kind === "pay" ? r.card.item.id : r.kind === "item" ? r.item.id : r.kind === "group" ? r.group : r.kind;
    },
    overscan: 6,
  });
  const visible = virtualizer.getVirtualItems();
  const atEnd = (visible.at(-1)?.index ?? 0) >= rows.length - 3;
  // A group's count and sum need every row, so a payments list is read to the
  // end; a very long one goes on page by page like the table.
  useEffect(() => {
    if (hasMore && !loadingMore && (atEnd || (pay !== null && items.length < EAGER_ROWS))) loadMore();
  }, [hasMore, loadingMore, atEnd, pay, items.length, loadMore]);

  const dismissHint = useCallback(() => {
    setHint(false);
    try {
      localStorage.setItem(HINT_KEY, "1");
    } catch {
      // Not persisted: gone for this page at least.
    }
  }, []);
  // One card is slid open at a time.
  const opened = useRef<HTMLElement | null>(null);
  const onSlide = useCallback((el: HTMLElement) => {
    if (el.scrollLeft < 24) {
      if (opened.current === el) opened.current = null;
      return;
    }
    if (opened.current && opened.current !== el) opened.current.scrollTo({ left: 0 });
    opened.current = el;
  }, []);
  const closeSlide = () => { opened.current?.scrollTo({ left: 0 }); };

  const canPay = (c: PayCard) => inline?.commitSaved !== undefined && paidField !== null && !c.pay.paid && !c.item.approval && c.item.status.category !== "canceled";
  const markPaid = async (c: PayCard) => {
    if (!inline?.commitSaved || paidField === null) return;
    setSaving(true);
    const saved = await inline.commitSaved(c.item, { fields: { [paidField]: true } }, { ...c.item, fields: { ...c.item.fields, [paidField]: true } });
    setSaving(false);
    // On a refusal the list says why (its own toast); the question stays open.
    if (!saved) return;
    setConfirming(null);
    dismissHint();
    if (!undo(saved)) toast("success", tm.list.marked(saved.key));
  };

  const facts = (it: Item, cols: readonly string[]) => cols.map((c) => {
    const def = isFieldColumn(c) ? fields.get(fieldKey(c)) : undefined;
    const value = c === "assignee" ? (members.get(it.assignee_id ?? "")?.display_name ?? "…")
      : c === "due_date" && it.due_date ? <DueChip date={it.due_date} overdue={it.overdue} />
        : formatFieldValue(def, def ? it.fields[def.key] : undefined, members);
    return value === "" ? null : (
      <span key={c} className="min-w-0 max-w-full">
        <span className="block truncate text-2xs opacity-75">{columnHeader(c, fields)}</span>
        <span className="block truncate font-medium tabular-nums">{value}</span>
      </span>
    );
  });

  const payCard = (c: PayCard) => {
    const { item, pay: p, days, level } = c;
    const when = p.paid ? tm.list.isPaid
      : days === null ? tm.list.noDate
        : days > 0 ? tm.list.daysLate(days) : days === 0 ? tm.list.today : tm.list.daysLeft(-days);
    return (
      <Slide off={picking} title={item.title} href={callHref(item, fields)} onSlide={onSlide} onPay={canPay(c) ? () => { closeSlide(); setConfirming(c); } : undefined}>
        <CardButton level={level} pick={pick(item)} hold={hold(item.number)} onOpen={() => { onOpen(item.number); }}>
          <span className="flex items-start gap-3">
            <span className="min-w-0 flex-1">
              <span className="line-clamp-2 font-semibold [overflow-wrap:anywhere]">{item.title}</span>
              <span className="mt-0.5 block text-xs opacity-80"><span className="tabular-nums">{item.key}</span> · {when}</span>
            </span>
            <span className={cn("text-xl leading-7 font-bold tabular-nums", p.paid && "text-emerald-700 dark:text-emerald-300")}>
              <span aria-hidden>{p.percent}%</span>
              <span className="sr-only">{tm.list.percent(p.percent)}</span>
            </span>
          </span>
          <Bar percent={p.percent} className="mt-2" />
          <span className="mt-1.5 flex flex-wrap justify-between gap-x-3 text-xs tabular-nums">
            <span className="opacity-80">{tm.list.paidOf(money(p.plan - p.remaining), money(p.plan))}</span>
            {p.remaining > 0 && <span className="font-semibold">{tm.list.balance(money(p.remaining))}</span>}
          </span>
          {cardFields.length > 0 && <span className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 text-xs">{facts(item, cardColumns(item, cardFields, columns, fields))}</span>}
        </CardButton>
      </Slide>
    );
  };

  const plainCard = (it: Item) => {
    const cols = cardColumns(it, cardFields, columns, fields);
    const withDue = !cols.includes("due_date") && it.due_date !== null && it.overdue;
    return (
      <Slide off={picking} title={it.title} href={callHref(it, fields)} onSlide={onSlide}>
        <CardButton level={itemLateLevel(it, today)} pick={pick(it)} hold={hold(it.number)} onOpen={() => { onOpen(it.number); }}>
          <span className="flex items-start gap-3">
            <span className="min-w-0 flex-1">
              <span className="line-clamp-2 font-semibold [overflow-wrap:anywhere]">{it.title}</span>
              <span className="mt-0.5 flex items-center gap-2 text-xs"><span className="opacity-80 tabular-nums">{it.key}</span><SignalCell item={it} withDue={withDue} inline /></span>
            </span>
            <span className="max-w-[45%] shrink-0 rounded-md bg-zinc-950/5 px-2 py-0.5 text-xs dark:bg-white/10"><StatusText name={it.status.name} category={it.status.category} /></span>
          </span>
          {cols.length > 0 && <span className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1.5 text-xs">{facts(it, cols)}</span>}
        </CardButton>
      </Slide>
    );
  };

  const render = (r: Row): ReactNode => {
    switch (r.kind) {
      case "switch":
        return <PhoneListSwitch count={count} onPick={selection && !picking ? () => { selection.start?.(0); } : undefined} />;
      case "strip":
        return (
          <div className="rounded-xl bg-white p-3 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-700" data-testid="pay-strip">
            <p className="flex flex-wrap items-baseline justify-between gap-x-3">
              <span className="text-xs text-zinc-600 dark:text-zinc-300">{monthList ? tm.list.monthIn : tm.list.collected}</span>
              <span className="text-sm font-semibold tabular-nums">{money(totals.collected)} / {money(totals.plan)} · {totals.percent}%</span>
            </p>
            <Bar percent={totals.percent} className="mt-2" />
          </div>
        );
      case "hint":
        return (
          <p className="flex items-center gap-2 text-xs text-zinc-600 dark:text-zinc-300">
            <span aria-hidden>←</span>
            <span className="min-w-0 flex-1">{pay && inline ? tm.list.hint : tm.list.hintCall}</span>
            <Button variant="ghost" aria-label={t.close} className="min-w-11" onClick={dismissHint}>✕</Button>
          </p>
        );
      case "group":
        return (
          <h2 className="flex items-baseline justify-between gap-3 px-1 pt-2 text-sm font-semibold">
            <span>{tm.list[r.group]} <span className="font-normal text-zinc-600 tabular-nums dark:text-zinc-300">{r.count}</span></span>
            {r.group !== "closed" && <span className="text-xs font-normal text-zinc-600 tabular-nums dark:text-zinc-300">{r.remaining > 0 ? tm.list.owes(money(r.remaining)) : tm.list.paidUp}</span>}
          </h2>
        );
      case "pay":
        return payCard(r.card);
      case "item":
        return plainCard(r.item);
    }
  };

  return (
    <div className="flex h-full flex-col">
      <div ref={scrollRef} data-testid="phone-cards" className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain">
        <div className="relative" style={{ height: virtualizer.getTotalSize() + 16 }}>
          {visible.map((v) => {
            const r = rows[v.index];
            return r && (
              <div key={v.key} data-index={v.index} ref={virtualizer.measureElement} className="absolute inset-x-0 top-0 px-3 pt-2" style={{ transform: `translateY(${String(v.start)}px)` }}>
                {render(r)}
              </div>
            );
          })}
        </div>
      </div>
      {pay && (
        <p className="flex shrink-0 flex-wrap justify-between gap-x-4 border-t border-zinc-200 bg-white px-4 py-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] text-sm tabular-nums dark:border-zinc-700 dark:bg-zinc-900">
          <span>{tm.list.total} <strong>{money(totals.plan)}</strong></span>
          <span>{tm.list.left} <strong>{money(totals.remaining)}</strong></span>
        </p>
      )}
      <Dialog variant="sheet" open={confirming !== null} onClose={() => { setConfirming(null); }} title={tm.list.confirmTitle}>
        {confirming && (
          <>
            <p className="font-medium [overflow-wrap:anywhere]">{confirming.item.title}</p>
            <p className="mt-1 text-sm text-zinc-600 tabular-nums dark:text-zinc-300">{confirming.item.key} · {money(confirming.pay.remaining)}</p>
            <div className="mt-5 grid grid-cols-2 gap-3">
              <Button className="min-h-12 justify-center" onClick={() => { setConfirming(null); }}>{tm.list.cancel}</Button>
              <Button variant="primary" className="min-h-12 justify-center" disabled={saving} onClick={() => { void markPaid(confirming); }}>{tm.list.confirm}</Button>
            </div>
          </>
        )}
      </Dialog>
    </div>
  );
}

/** Decorative: the percent is always written beside it. */
function Bar({ percent, className }: { percent: number; className?: string }) {
  return (
    <span aria-hidden className={cn("block h-1.5 overflow-hidden rounded-full bg-zinc-950/10 dark:bg-white/15", className)}>
      <span className={cn("block h-full rounded-full", percent >= 100 ? "bg-emerald-600 dark:bg-emerald-400" : "bg-brand-600 dark:bg-brand-300")} style={{ width: `${String(percent)}%` }} />
    </span>
  );
}

/** The whole card takes an overdue item's band colour, like the calendar. */
function CardButton({ level, onOpen, pick, hold, children }: {
  level: LateLevel; onOpen: () => void; children: ReactNode;
  pick: { on: boolean; label: string; toggle: () => void } | undefined;
  hold: HoldHandlers;
}) {
  return (
    <button type="button" {...hold} onClick={pick ? pick.toggle : onOpen} data-late={level || undefined}
      {...(pick && { role: "checkbox", "aria-checked": pick.on, "aria-label": pick.label })}
      className={cn(
        "relative block w-full rounded-xl p-3 text-left text-sm ring-1 ring-inset select-none [-webkit-touch-callout:none] focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none",
        level ? cn(LATE_CELL[level], LATE_RING[level]) : "bg-white ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-700",
        pick && "pl-12",
        pick?.on && "ring-2 ring-brand-500 dark:ring-brand-400",
      )}>
      {pick && <PickMark on={pick.on} className="absolute top-1/2 left-3 -translate-y-1/2" />}
      {children}
    </button>
  );
}

const LATE_RING: Record<Exclude<LateLevel, 0>, string> = {
  1: "ring-yellow-400 dark:ring-yellow-500/70",
  2: "ring-orange-400 dark:ring-orange-500/80",
  3: "ring-red-400 dark:ring-red-500/80",
};

/**
 * A card with its actions behind the right edge. The browser's own sideways
 * scrolling moves it (snap points), so an up-down swipe still scrolls the
 * list, and focusing an action by keyboard or screen reader brings it in.
 */
function Slide({ off, title, href, onPay, onSlide, children }: {
  off: boolean; title: string; href: string | null; onPay?: (() => void) | undefined; onSlide: (el: HTMLElement) => void; children: ReactNode;
}) {
  if (off || (!href && !onPay)) return children;
  return (
    <div role="group" aria-label={title} data-testid="card-slide" onScroll={(e) => { onSlide(e.currentTarget); }}
      className="flex snap-x snap-mandatory overflow-x-auto overscroll-x-contain rounded-xl [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <div className="w-full shrink-0 snap-start">{children}</div>
      <div className="flex shrink-0 snap-end gap-2 pl-2">
        {href && (
          <a href={href} className="flex w-20 flex-col items-center justify-center gap-1 rounded-xl bg-white text-xs font-medium ring-1 ring-zinc-300 ring-inset focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:bg-zinc-800 dark:ring-zinc-600">
            <PhoneIcon />{tm.list.call}
          </a>
        )}
        {onPay && (
          <button type="button" onClick={onPay} className="flex w-20 flex-col items-center justify-center gap-1 rounded-xl bg-brand-600 text-xs font-medium text-white focus-visible:ring-2 focus-visible:ring-brand-300 focus-visible:outline-none focus-visible:ring-inset">
            <span aria-hidden className="text-lg leading-none">✓</span>{tm.list.pay}
          </button>
        )}
      </div>
    </div>
  );
}

function PhoneIcon() {
  return (
    <svg aria-hidden viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d="M6.5 3.5h3l1.5 4-2 1.6a12 12 0 0 0 5.9 5.9l1.6-2 4 1.5v3a2 2 0 0 1-2.2 2A16.5 16.5 0 0 1 4.5 5.7a2 2 0 0 1 2-2.2Z" />
    </svg>
  );
}

/** "Cards | Table" above a phone's list, with how many items it holds. */
export function PhoneListSwitch({ count, onPick }: { count: number | undefined; onPick?: (() => void) | undefined }) {
  const mode = usePhoneList();
  return (
    <div className="flex items-center justify-between gap-3">
      <span className="text-xs text-zinc-600 tabular-nums dark:text-zinc-300">{count === undefined ? "" : tm.list.count(count)}</span>
      {onPick && <Button variant="ghost" className="ml-auto" onClick={onPick}>{tm.pick.start}</Button>}
      <div role="group" aria-label={tm.list.listMode} className="inline-flex rounded-md ring-1 ring-zinc-300 dark:ring-zinc-700">
        {(["cards", "table"] as const).map((m) => (
          <button key={m} type="button" aria-pressed={mode === m} onClick={() => { setPhoneList(m); }}
            className={cn("px-3 text-sm first:rounded-l-md last:rounded-r-md pointer-coarse:min-h-11", mode === m ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : "text-zinc-600 dark:text-zinc-300")}>
            {m === "cards" ? tm.list.cards : tm.list.table}
          </button>
        ))}
      </div>
    </div>
  );
}
