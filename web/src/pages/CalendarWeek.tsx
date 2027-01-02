import type { FieldDefinition, Member } from "../api/types";
import { DebtHint } from "../components/DebtHint";
import { tc } from "../i18n-calendar";
import { tdb } from "../i18n-debt";
import { weekday } from "../lib/calendar";
import { sumEntries, type PayKeys, type WeekEntry } from "../lib/calendarWeek";
import { cn } from "../lib/cn";
import { formatDate } from "../lib/format";
import { stateText, TONE } from "../lib/payState";
import { formatDecimal, formatFieldValue } from "../lib/views";
import type { DayInfo } from "../lib/workdays";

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
              {list.map((e) => <FullCard key={e.number} entry={e} rows={rows} flags={flags} keys={keys} members={members} onOpen={onOpen} />)}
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

const cardClass = "block w-full min-w-0 shrink-0 cursor-pointer overflow-hidden rounded-lg border text-left hover:shadow-sm focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none";

/** A customer with the payment and the view's columns. */
export function FullCard({ entry: e, rows, flags, keys, members, onOpen, testId = "week-card" }: {
  testId?: string; entry: WeekEntry; rows: readonly FieldDefinition[]; flags: readonly FieldDefinition[]; keys: PayKeys | null; members: ReadonlyMap<string, Member>; onOpen: (n: number) => void;
}) {
  const values = rows.map((f) => [f.key, f.name, formatFieldValue(f, e.fields[f.key], members)] as const).filter(([, , v]) => v !== "");
  return (
    <DebtHint debt={e.debt} money={formatDecimal} className="block min-w-0">
      <button type="button" data-testid={testId} data-state={e.state} onClick={() => { onOpen(e.number); }} className={cn(cardClass, "bg-white dark:bg-zinc-900", TONE[e.state].border)}>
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

export function Row({ name, value, strong = false }: { name: string; value: string; strong?: boolean }) {
  return (
    <span className="flex flex-wrap justify-between gap-x-2">
      <span className="text-zinc-600 dark:text-zinc-400">{name}</span>{" "}
      <span title={value} className={cn("ml-auto line-clamp-3 min-w-0 text-right wrap-break-word text-zinc-900 tabular-nums dark:text-zinc-100", strong && "font-semibold")}>{value}</span>
    </span>
  );
}

export function Flag({ name, on }: { name: string; on: boolean }) {
  return (
    <span className={cn("rounded px-1 text-2xs leading-4 font-medium", on ? "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-200" : "bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-400")}>
      {name} <span aria-hidden>{on ? "✓" : "–"}</span><span className="sr-only">{on ? tc.weekYes : tc.weekNo}</span>
    </span>
  );
}
