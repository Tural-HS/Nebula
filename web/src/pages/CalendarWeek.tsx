import { useState } from "react";

import type { FieldDefinition, Member } from "../api/types";
import { DebtHint } from "../components/DebtHint";
import { tc } from "../i18n-calendar";
import { tdb } from "../i18n-debt";
import { weekday } from "../lib/calendar";
import { sumEntries, type PayKeys, type PayState, type WeekEntry } from "../lib/calendarWeek";
import { cn } from "../lib/cn";
import { formatDate } from "../lib/format";
import { formatDecimal, formatFieldValue } from "../lib/views";
import type { DayInfo } from "../lib/workdays";

/** Customers of a day shown in full; the rest are two lines until opened. */
const FULL = 2;

const TONE: Record<PayState, { head: string; border: string }> = {
  paid: { head: "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-200", border: "border-emerald-300 dark:border-emerald-800" },
  partly: { head: "bg-amber-100 text-amber-900 dark:bg-amber-950 dark:text-amber-200", border: "border-amber-400 dark:border-amber-700" },
  late: { head: "bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-200", border: "border-red-300 dark:border-red-800" },
  unpaid: { head: "bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-200", border: "border-red-300 dark:border-red-800" },
  expected: { head: "bg-zinc-100 text-zinc-800 dark:bg-zinc-800 dark:text-zinc-200", border: "border-zinc-300 dark:border-zinc-700" },
  none: { head: "bg-zinc-100 text-zinc-800 dark:bg-zinc-800 dark:text-zinc-200", border: "border-zinc-300 dark:border-zinc-700" },
};

function stateText(e: WeekEntry): string {
  const late = e.days > 0 ? tc.weekLate(e.days) : "";
  switch (e.state) {
    case "late": return late;
    case "partly": return late ? `${tc.weekState.partly}, ${late}` : tc.weekState.partly;
    case "none": return late ? `${e.status}, ${late}` : e.status;
    default: return tc.weekState[e.state];
  }
}

/**
 * Seven days side by side (on a phone, below each other), each customer with
 * the payment and the view's columns (ADR-0161).
 */
export function CalendarWeek({ days, entries, today, compact, fields, keys, members, info, note, onOpen }: {
  days: readonly string[];
  entries: ReadonlyMap<string, WeekEntry[]>;
  today: string;
  compact: boolean;
  /** The view's columns, in order. */
  fields: readonly FieldDefinition[];
  keys: PayKeys | null;
  members: ReadonlyMap<string, Member>;
  info: (day: string) => DayInfo;
  /** What to know about the shown month, e.g. that it is closed. */
  note: string | null;
  onOpen: (n: number) => void;
}) {
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const all = sumEntries([...entries.values()].flat());
  const shown = compact ? days.filter((d) => (entries.get(d) ?? []).length > 0) : days;
  const rest = fields.filter((f) => !keys || (f.key !== keys.plan && f.key !== keys.remaining && f.key !== keys.paid));
  const flags = rest.filter((f) => f.type === "boolean");
  const rows = rest.filter((f) => f.type !== "boolean");
  return (
    <div data-testid="calendar-week" className="flex min-h-0 flex-1 flex-col">
      <PaySums sum={keys && all} note={note} />
      <div className={cn("min-h-0 flex-1 overflow-auto", !compact && "grid grid-cols-[repeat(7,minmax(10.5rem,1fr))]")}>
        {compact && shown.length === 0 && <p className="px-4 py-6 text-center text-sm text-zinc-600 dark:text-zinc-400">{tc.weekEmpty}</p>}
        {shown.map((d) => {
          const list = entries.get(d) ?? [];
          const sum = sumEntries(list);
          const day = info(d);
          const open = compact || opened.has(d);
          const full = open ? list : list.slice(0, FULL);
          const short = open ? [] : list.slice(FULL);
          return (
            <section
              key={d}
              data-day={d}
              aria-label={`${tc.weekdaysLong[weekday(d)] ?? ""}, ${formatDate(d)}`}
              className={cn("flex min-w-0 flex-col gap-2 border-zinc-200 p-2 dark:border-zinc-800", compact ? "border-b" : "border-r", !day.working && "bg-zinc-100/60 dark:bg-zinc-900/60")}
            >
              <h3 className="flex items-baseline justify-between gap-2">
                <span className={cn("text-base font-semibold tabular-nums", d === today && "rounded-full bg-brand-600 px-2 text-white")}>{Number(d.slice(8))}</span>
                <span className="truncate text-xs font-medium text-zinc-600 dark:text-zinc-400">{day.name ?? tc.weekdaysLong[weekday(d)]}</span>
              </h3>
              {/* Keeps its line on an empty day, so the first cards are level. */}
              <p className="text-xs text-zinc-600 tabular-nums dark:text-zinc-400">
                {list.length === 0 ? tc.weekNobody : keys ? `${tc.weekCount(list.length)}, ${formatDecimal(sum.paid)} / ${formatDecimal(sum.plan)}` : tc.weekCount(list.length)}
              </p>
              {full.map((e) => <FullCard key={e.number} entry={e} rows={rows} flags={flags} keys={keys} members={members} onOpen={onOpen} />)}
              {short.map((e) => <ShortCard key={e.number} entry={e} onOpen={onOpen} />)}
              {!compact && list.length > FULL && (
                <button
                  type="button"
                  aria-expanded={open}
                  onClick={() => { setOpened((s) => { const n = new Set(s); if (!n.delete(d)) n.add(d); return n; }); }}
                  className="rounded-md border border-brand-300 bg-brand-100 px-2 py-1 text-xs font-semibold text-brand-800 hover:bg-brand-200 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:border-brand-800 dark:bg-brand-950 dark:text-brand-200"
                >
                  {open ? tc.weekLess : tc.weekAll}
                </button>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}

/** The plan, what came in and what is left, with a note on the month. */
export function PaySums({ sum, note }: { sum: { plan: number; paid: number; rest: number } | null; note: string | null }) {
  if (!sum && !note) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-1 border-b border-zinc-200 px-3 py-2 text-sm dark:border-zinc-800 md:px-4">
      {sum && (
        <p data-testid="calendar-week-sum" className="flex flex-wrap gap-x-5 tabular-nums">
          <span>{tc.weekPlan} <b>{formatDecimal(sum.plan)}</b></span>
          <span>{tc.weekPaid} <b className="text-emerald-800 dark:text-emerald-300">{formatDecimal(sum.paid)}</b></span>
          <span>{tc.weekRest} <b className="text-red-800 dark:text-red-300">{formatDecimal(sum.rest)}</b></span>
        </p>
      )}
      {note && <p role="status" className="text-zinc-600 dark:text-zinc-400">{note}</p>}
    </div>
  );
}

/** Shape beside the colour, so the state does not hang on colour alone. */
const MARK: Record<PayState, string> = { paid: "✓", partly: "½", late: "!", unpaid: "!", expected: "", none: "" };

/** A closed month's customer as one line of a day cell (ADR-0162). */
export function ClosedLine({ entry: e, onOpen }: { entry: WeekEntry; onOpen: (n: number) => void }) {
  const amount = formatDecimal(e.state === "paid" ? e.plan : e.rest);
  return (
    <DebtHint debt={e.debt} money={formatDecimal} className="block min-w-0">
      <button
        type="button"
        data-testid="calendar-closed"
        data-state={e.state}
        title={e.debt ? undefined : `${e.title}. ${stateText(e)}: ${amount}`}
        aria-label={`${e.title}. ${stateText(e)}: ${amount}`}
        onClick={() => { onOpen(e.number); }}
        className={cn("flex h-[1.375rem] w-full min-w-0 shrink-0 items-center gap-1.5 rounded-md border px-1.5 text-left text-xs font-medium focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none", TONE[e.state].head, TONE[e.state].border)}
      >
        <span aria-hidden className="w-2.5 shrink-0 text-center font-bold">{MARK[e.state]}</span>
        <span className="min-w-0 flex-1 truncate">{e.title}</span>
        <span className="shrink-0 tabular-nums">{amount}</span>
      </button>
    </DebtHint>
  );
}

const cardClass = "block w-full min-w-0 shrink-0 cursor-pointer overflow-hidden rounded-lg border text-left hover:shadow-sm focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none";

function FullCard({ entry: e, rows, flags, keys, members, onOpen }: {
  entry: WeekEntry; rows: readonly FieldDefinition[]; flags: readonly FieldDefinition[]; keys: PayKeys | null; members: ReadonlyMap<string, Member>; onOpen: (n: number) => void;
}) {
  const values = rows.map((f) => [f.key, f.name, formatFieldValue(f, e.fields[f.key], members)] as const).filter(([, , v]) => v !== "");
  return (
    <DebtHint debt={e.debt} money={formatDecimal} className="block min-w-0">
      <button type="button" data-testid="week-card" data-state={e.state} onClick={() => { onOpen(e.number); }} className={cn(cardClass, "bg-white dark:bg-zinc-900", TONE[e.state].border)}>
        <span className={cn("block px-2 py-1", TONE[e.state].head)}>
          <span className="block text-[0.8125rem] leading-tight font-semibold wrap-break-word">{e.title}</span>
          <span className="block text-xs font-medium">{stateText(e)}</span>
        </span>
        <span className="block px-2 py-1.5 text-xs leading-5">
          {keys && e.state !== "none" && (
            <>
              <Row name={tc.weekMonthly} value={formatDecimal(e.plan)} />
              {e.state !== "expected" && <Row name={tc.weekPaidOne} value={formatDecimal(e.paid)} />}
              <Row name={tc.weekRest} value={formatDecimal(e.rest)} strong />
              {e.debt && <Row name={`${tdb.total}, ${tdb.months(e.debt.months.length)}`} value={formatDecimal(e.debt.total)} strong />}
            </>
          )}
          {values.map(([k, name, v]) => <Row key={k} name={name} value={v} />)}
          {flags.length > 0 && <span className="mt-1 flex flex-wrap gap-1">{flags.map((f) => <Flag key={f.key} name={f.name} on={e.fields[f.key] === true} />)}</span>}
        </span>
      </button>
    </DebtHint>
  );
}

function Row({ name, value, strong = false }: { name: string; value: string; strong?: boolean }) {
  return (
    <span className="flex flex-wrap justify-between gap-x-2">
      <span className="text-zinc-600 dark:text-zinc-400">{name}</span>{" "}
      <span title={value} className={cn("ml-auto line-clamp-3 min-w-0 text-right wrap-break-word text-zinc-900 tabular-nums dark:text-zinc-100", strong && "font-semibold")}>{value}</span>
    </span>
  );
}

function Flag({ name, on }: { name: string; on: boolean }) {
  return (
    <span className={cn("rounded px-1 text-2xs leading-4 font-medium", on ? "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-200" : "bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-400")}>
      {name} <span aria-hidden>{on ? "✓" : "–"}</span><span className="sr-only">{on ? tc.weekYes : tc.weekNo}</span>
    </span>
  );
}

export function ShortCard({ entry: e, onOpen }: { entry: WeekEntry; onOpen: (n: number) => void }) {
  return (
    <DebtHint debt={e.debt} money={formatDecimal} className="block min-w-0">
      <button type="button" data-testid="week-card" data-state={e.state} onClick={() => { onOpen(e.number); }} className={cn(cardClass, TONE[e.state].border, TONE[e.state].head, "px-2 py-1 text-xs")}>
        <span title={e.title} className="block truncate font-semibold">{e.title}</span>
        <span className="flex justify-between gap-2">
          <span className="min-w-0 truncate">{stateText(e)}</span>
          {e.state !== "none" && <span className="shrink-0 font-semibold tabular-nums">{formatDecimal(e.state === "paid" ? e.plan : e.rest)}</span>}
        </span>
        {e.debt && (
          <span data-testid="week-debt" className="flex justify-between gap-2">
            <span className="min-w-0 truncate">{tdb.total}, {tdb.months(e.debt.months.length)}</span>
            <span className="shrink-0 font-semibold tabular-nums">{formatDecimal(e.debt.total)}</span>
          </span>
        )}
      </button>
    </DebtHint>
  );
}
