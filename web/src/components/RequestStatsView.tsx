// Shared pieces of the request performance views (ADR-0127): the period
// picker and the sortable numbers table. Admins use both in settings; a
// member sees the same table with their own row only.
import { useId, useState } from "react";

import type { RequestStats, RequestStatsRow } from "../api/requestStats";
import { tmr } from "../i18n-member-requests";
import { activeLocale } from "../i18n/locale";
import { todayIn } from "../lib/calendar";
import { cn } from "../lib/cn";
import { formatDate } from "../lib/format";
import { formatPct, periodRange, sortRows, type Period, type PeriodKind, type SortKey } from "../lib/requestStats";
import { formatWorkMinutes } from "../lib/zonedTime";
import { Input, Label, Select } from "./ui";

/** Week, month or a custom range of days. */
export function PeriodPicker({ value, onChange, tz }: { value: Period; onChange: (p: Period) => void; tz: string | undefined }) {
  const id = useId();
  const pick = (kind: PeriodKind) => {
    onChange(kind === "custom" ? { ...value, kind } : { kind, ...periodRange(kind, todayIn(tz)) });
  };
  return (
    <div className="flex flex-wrap items-end gap-3">
      <div>
        <Label htmlFor={`${id}-kind`}>{tmr.stats.period}</Label>
        <Select id={`${id}-kind`} value={value.kind} onChange={(e) => { pick(e.target.value as PeriodKind); }}>
          <option value="week">{tmr.stats.week}</option>
          <option value="month">{tmr.stats.month}</option>
          <option value="custom">{tmr.stats.custom}</option>
        </Select>
      </div>
      {value.kind === "custom" ? (
        <>
          <div>
            <Label htmlFor={`${id}-from`}>{tmr.stats.from}</Label>
            <Input id={`${id}-from`} type="date" value={value.from} max={value.to}
              onChange={(e) => { if (e.target.value) onChange({ ...value, from: e.target.value }); }} />
          </div>
          <div>
            <Label htmlFor={`${id}-to`}>{tmr.stats.to}</Label>
            <Input id={`${id}-to`} type="date" value={value.to} min={value.from}
              onChange={(e) => { if (e.target.value) onChange({ ...value, to: e.target.value }); }} />
          </div>
        </>
      ) : (
        <p className="pb-2 text-sm text-zinc-500 tabular-nums dark:text-zinc-400" data-period>{tmr.stats.fromTo(formatDate(value.from), formatDate(value.to))}</p>
      )}
    </div>
  );
}

const hm = (v: number | null) => (v == null ? "—" : formatWorkMinutes(v));

interface Column {
  key: SortKey;
  label: string;
  cell: (r: RequestStatsRow) => string;
  title?: (r: RequestStatsRow) => string;
}

const pct = (v: number | null) => formatPct(v, activeLocale());

/** "Ümumi bal" (ADR-0128): empty below the minimum resolves, with why. */
const scoreColumn = (min: number): Column => ({
  key: "score",
  label: tmr.stats.score,
  cell: (r) => (r.score == null && r.resolved < min ? tmr.stats.notEnough : pct(r.score)),
  title: (r) => r.score == null && r.resolved < min
    ? tmr.stats.notEnoughHint(min)
    : tmr.stats.scoreParts(pct(r.on_time_pct), pct(r.response_pct), pct(r.quality_pct)),
});

const pausedColumn: Column = {
  key: "paused_minutes",
  label: tmr.stats.paused,
  cell: (r) => (r.pauses === 0 ? "—" : formatWorkMinutes(r.paused_minutes)),
  title: (r) => tmr.stats.pauseCount(r.pauses),
};

const COLUMNS: Column[] = [
  { key: "received", label: tmr.stats.received, cell: (r) => String(r.received) },
  { key: "resolved", label: tmr.stats.resolved, cell: (r) => String(r.resolved) },
  { key: "open", label: tmr.stats.open, cell: (r) => String(r.open) },
  { key: "overdue_now", label: tmr.stats.overdueNow, cell: (r) => String(r.overdue_now) },
  {
    key: "on_time_pct", label: tmr.stats.onTimePct, cell: (r) => pct(r.on_time_pct),
    title: (r) => tmr.stats.onTimeBreakdown(r.on_time, r.late, r.excused),
  },
  { key: "response_median", label: tmr.stats.responseMedian, cell: (r) => hm(r.response_median) },
  { key: "response_avg", label: tmr.stats.responseAvg, cell: (r) => hm(r.response_avg) },
  { key: "resolution_median", label: tmr.stats.resolutionMedian, cell: (r) => hm(r.resolution_median) },
  { key: "resolution_avg", label: tmr.stats.resolutionAvg, cell: (r) => hm(r.resolution_avg) },
];

/** The numbers, one row per member, with a totals row; headers sort.
 * Admins also see the waits (ADR-0128). */
export function StatsTable({ stats, onPick, picked, showTotal = true, admin = false }: {
  stats: RequestStats;
  onPick?: (row: RequestStatsRow) => void;
  picked?: string;
  showTotal?: boolean;
  admin?: boolean;
}) {
  const columns = [...COLUMNS.slice(0, 5), scoreColumn(stats.min_resolved), ...COLUMNS.slice(5), ...(admin ? [pausedColumn] : [])];
  const [sort, setSort] = useState<{ key: SortKey; dir: "asc" | "desc" }>({ key: "display_name", dir: "asc" });
  const rows = sortRows(stats.rows, sort.key, sort.dir);
  const toggle = (key: SortKey) => {
    setSort((s) => (s.key === key ? { key, dir: s.dir === "asc" ? "desc" : "asc" } : { key, dir: key === "display_name" ? "asc" : "desc" }));
  };
  const ariaSort = (key: SortKey) => (sort.key === key ? (sort.dir === "asc" ? "ascending" : "descending") : "none");
  const head = (key: SortKey, label: string, cls?: string) => (
    <th key={key} scope="col" aria-sort={ariaSort(key)} className={cn("px-2 py-2 font-medium", cls)}>
      <button type="button" title={tmr.stats.sortBy(label)} onClick={() => { toggle(key); }} className="inline-flex items-center gap-1 hover:text-zinc-900 dark:hover:text-zinc-100">
        {label}
        <span aria-hidden className="text-2xs">{sort.key === key ? (sort.dir === "asc" ? "▲" : "▼") : ""}</span>
      </button>
    </th>
  );
  return (
    <div className="overflow-x-auto rounded-xl bg-white ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <table className="w-full min-w-[64rem] text-sm">
        <thead className="text-xs text-zinc-500 dark:text-zinc-400">
          <tr className="border-b border-zinc-200 text-right dark:border-zinc-800">
            {head("display_name", tmr.stats.member, "pl-4 text-left")}
            {columns.map((c) => head(c.key, c.label))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.user_id} data-member={r.user_id}
              className={cn("border-b border-zinc-100 text-right tabular-nums dark:border-zinc-800/60", picked === r.user_id && "bg-brand-50 dark:bg-brand-950/40")}>
              <th scope="row" className="py-2 pr-2 pl-4 text-left font-medium whitespace-nowrap">
                {onPick ? (
                  <button type="button" aria-pressed={picked === r.user_id} onClick={() => { onPick(r); }} className="text-brand-700 hover:underline dark:text-brand-300">
                    {r.display_name}
                  </button>
                ) : r.display_name}
              </th>
              {columns.map((c) => (
                <td key={c.key} data-col={c.key} className="px-2 py-2 whitespace-nowrap" title={c.title?.(r)}>
                  {c.cell(r)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
        {showTotal && (
          <tfoot>
            <tr data-total className="text-right font-semibold tabular-nums">
              <th scope="row" className="py-2 pr-2 pl-4 text-left">{tmr.stats.total}</th>
              {columns.map((c) => <td key={c.key} data-col={c.key} className="px-2 py-2 whitespace-nowrap" title={c.title?.(stats.total)}>{c.cell(stats.total)}</td>)}
            </tr>
          </tfoot>
        )}
      </table>
    </div>
  );
}
