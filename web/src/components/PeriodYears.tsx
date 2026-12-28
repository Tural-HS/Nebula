// Year tabs above a project's table (ADR-0075): one tab per year of the
// linked period items (e.g. a lease's KASKO and MTPL policies). With a
// column map (ADR-0077) the row table keeps its layout and only the mapped
// cells show (and edit) that year's period values; without one, a year tab
// lists the rows with the period fields grouped by kind. A period cell edits
// its period item in place (ADR-0076).
import { Fragment, useId, useState } from "react";
import { Link, useSearchParams } from "react-router";

import type { PeriodCell, PeriodsConfig, ProjectRules } from "../api/hooks";
import { FieldEditor } from "./FieldEditor";
import { usePeriodSave } from "./usePeriodSave";
import { renewalWatches } from "../lib/periods";
import type { FieldDefinition, FieldValue, Item, Member } from "../api/types";
import { tlg } from "../i18n-ledger";
import { cn } from "../lib/cn";
import { isAmount } from "../lib/formula";
import { DUE_TODAY_CELL, LATE_CELL, renewalMark, type RenewalWatch } from "../lib/overdue";
import { formatFieldValue } from "../lib/views";
import { ChoiceChip } from "./ChoiceChip";

export function YearTabs({ years, year, main }: { years: number; year: number; main: boolean }) {
  const [params] = useSearchParams();
  const href = (y: number) => {
    const p = new URLSearchParams(params);
    if (y > (main ? 0 : 1)) p.set("year", String(y));
    else p.delete("year");
    p.delete("item");
    return `?${p.toString()}`;
  };
  const tabs = [...(main ? [0] : []), ...Array.from({ length: Math.max(years, 1) }, (_, i) => i + 1)];
  return (
    <nav aria-label={tlg.yearTabs} className="flex flex-wrap gap-1 px-1 pb-2">
      {tabs.map((y) => (
        <Link key={y} to={href(y)} aria-current={y === year ? "page" : undefined}
          className={cn(
            "rounded-md px-3 py-1.5 text-sm ring-1 pointer-coarse:min-h-11 pointer-coarse:content-center",
            y === year
              ? "bg-brand-600 font-medium text-white ring-brand-600 dark:bg-brand-500 dark:text-zinc-950 dark:ring-brand-500"
              : "text-zinc-700 ring-zinc-300 hover:bg-zinc-50 dark:text-zinc-200 dark:ring-zinc-700 dark:hover:bg-zinc-800",
          )}>
          {y === 0 ? tlg.mainTable : tlg.yearTab(y)}
        </Link>
      ))}
    </nav>
  );
}

/** Year cells line up with the row's own cells: numbers to the right, and as wide as an editable cell. */
const cellClass = (def: FieldDefinition | undefined) =>
  cn("-mx-1 block w-[calc(100%+0.5rem)] min-w-0 truncate rounded px-1", isAmount(def) ? "text-right tabular-nums" : "text-left");

/** One period field: its value (with renewal colours), editable in place. */
export function PeriodValue({ c, fieldKey, fields, members, canEdit, watch, onSave, label }: {
  c: PeriodCell | undefined;
  fieldKey: string;
  fields: ReadonlyMap<string, FieldDefinition>;
  members: ReadonlyMap<string, Member>;
  canEdit: boolean;
  watch: RenewalWatch | undefined;
  onSave: (c: PeriodCell, key: string, v: FieldValue) => void;
  /** The column's name, for the edit button (defaults to the field's). */
  label?: string | undefined;
}) {
  const editorId = useId();
  const [editing, setEditing] = useState(false);
  const def = fields.get(fieldKey);
  if (!c) return <span className={cn(cellClass(def), "text-zinc-400 dark:text-zinc-500")}>—</span>;
  const raw = c.fields[fieldKey];
  const editable = canEdit && def !== undefined && !def.archived && def.type !== "formula" && def.next_number == null;
  if (editable && editing) {
    return (
      <div className="min-w-40" onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); setEditing(false); } }}
        onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setEditing(false); }}
        ref={(el) => { if (el && !el.contains(document.activeElement)) el.querySelector<HTMLElement>("input, select, textarea")?.focus(); }}>
        <FieldEditor id={editorId} def={def} value={raw} members={[...members.values()]} onCommit={(v) => { setEditing(false); onSave(c, fieldKey, v); }} />
      </div>
    );
  }
  const text = raw === undefined || raw === null || raw === "" ? "" : formatFieldValue(def, raw, members);
  const color = def?.type === "select" && typeof raw === "string" ? def.options.choices?.find((ch) => ch.id === raw)?.color : undefined;
  const body = color ? <ChoiceChip color={color} text={text} /> : text;
  const mark = watch ? renewalMark({ fields: c.fields, status: { category: c.category } }, fieldKey, watch) : 0;
  const fill = mark === "today" ? DUE_TODAY_CELL : mark ? LATE_CELL[mark] : "";
  const shown = body || <span className="text-zinc-400 dark:text-zinc-500">·</span>;
  const common = {
    "data-late": mark && mark !== "today" ? mark : undefined,
    "data-due-today": mark === "today" ? "" : undefined,
    "data-period": `${c.project_key}-${String(c.number)}`,
    className: cn(cellClass(def), fill),
  };
  if (!editable) return <span {...common} title={text}>{shown}</span>;
  return (
    <button type="button" {...common} className={cn(common.className, "hover:ring-1 hover:ring-zinc-300 dark:hover:ring-zinc-600")}
      aria-label={`${label ?? def.name}: ${text || "—"}`} title={`${c.project_key}-${String(c.number)}`} onClick={() => { setEditing(true); }}>
      {shown}
    </button>
  );
}

/**
 * An empty cell in the year after a group's newest period (ADR-0086): typing
 * a value starts that year. A later empty year only explains itself.
 */
export function NextPeriodValue({ def, members, canStart, label, onStart }: {
  def: FieldDefinition | undefined;
  members: ReadonlyMap<string, Member>;
  /** False when an earlier year is still missing. */
  canStart: boolean;
  label?: string | undefined;
  onStart: (v: FieldValue) => void;
}) {
  const editorId = useId();
  const [editing, setEditing] = useState(false);
  const editable = canStart && def !== undefined && !def.archived && def.type !== "formula" && def.next_number == null;
  if (!editable) {
    return <span className={cn(cellClass(def), "text-zinc-400 dark:text-zinc-500")} title={canStart ? undefined : tlg.noYearYet}>—</span>;
  }
  if (editing) {
    return (
      <div className="min-w-40" onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); setEditing(false); } }}
        onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setEditing(false); }}
        ref={(el) => { if (el && !el.contains(document.activeElement)) el.querySelector<HTMLElement>("input, select, textarea")?.focus(); }}>
        <FieldEditor id={editorId} def={def} value={null} members={[...members.values()]} onCommit={(v) => { setEditing(false); onStart(v); }} />
      </div>
    );
  }
  return (
    <button type="button" title={tlg.startYear} aria-label={`${label ?? def.name}: — (${tlg.startYear})`}
      className={cn(cellClass(def), "text-zinc-400 hover:ring-1 hover:ring-zinc-300 dark:text-zinc-500 dark:hover:ring-zinc-600")}
      onClick={() => { setEditing(true); }}>
      —
    </button>
  );
}

export function PeriodYearTable({ ws, project, rows, cells, year, config, fields, members, periodRules, periodProjectKey, canEdit, hasMore, loadMore, onOpen }: {
  ws: string;
  project: string;
  rows: Item[];
  cells: PeriodCell[];
  year: number;
  config: PeriodsConfig;
  fields: ReadonlyMap<string, FieldDefinition>;
  members: ReadonlyMap<string, Member>;
  periodRules: ProjectRules | undefined;
  periodProjectKey: string;
  canEdit: boolean;
  hasMore: boolean;
  loadMore: () => void;
  onOpen: (n: number) => void;
}) {
  const save = usePeriodSave(ws, project, periodProjectKey);
  const group = fields.get(config.group_field);
  const byRow = new Map<number, Map<string, PeriodCell>>();
  for (const c of cells) {
    if (c.year !== year) continue;
    const m = byRow.get(c.row) ?? new Map<string, PeriodCell>();
    m.set(c.group, c); // the newest of a year wins (cells come oldest first)
    byRow.set(c.row, m);
  }
  const seen = new Set(cells.map((c) => c.group));
  const groups = (group?.options.choices ?? []).filter((ch) => !ch.archived || seen.has(ch.id)).map((ch) => ({ id: ch.id, label: ch.label }));
  if (seen.has("")) groups.push({ id: "", label: "—" });
  const watches = renewalWatches(periodRules);
  const cell = (c: PeriodCell | undefined, key: string) => (
    <PeriodValue c={c} fieldKey={key} fields={fields} members={members} canEdit={canEdit} watch={watches.get(key)} onSave={save} />
  );

  const th = "border-b border-zinc-200 px-2 py-1.5 text-left text-xs font-medium whitespace-nowrap text-zinc-600 dark:border-zinc-800 dark:text-zinc-300";
  const td = "max-w-48 border-b border-zinc-100 px-2 py-1.5 whitespace-nowrap dark:border-zinc-800/60";
  return (
    <div className="h-full overflow-auto rounded-lg ring-1 ring-zinc-200 dark:ring-zinc-800" data-year-table={year}>
      <table className="min-w-full border-separate border-spacing-0 text-sm">
        <caption className="sr-only">{tlg.yearTab(year)} — {periodProjectKey}</caption>
        <thead className="sticky top-0 z-10 bg-white dark:bg-zinc-900">
          <tr>
            <th scope="col" rowSpan={2} className={th}>{tlg.keyColumn}</th>
            <th scope="col" rowSpan={2} className={th}>{tlg.titleColumn}</th>
            {groups.map((g) => (
              <th key={g.id} scope="colgroup" colSpan={config.columns.length + 1} className={cn(th, "border-l text-center")}>{g.label}</th>
            ))}
          </tr>
          <tr>
            {groups.map((g) => (
              <Fragment key={g.id}>
                <th scope="col" className={cn(th, "border-l")}><span className="sr-only">{tlg.openPeriod}</span></th>
                {config.columns.map((k) => (
                  <th key={`${g.id}:${k}`} scope="col" className={cn(th, isAmount(fields.get(k)) && "text-right")}>{fields.get(k)?.name ?? k}</th>
                ))}
              </Fragment>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((it) => {
            const m = byRow.get(it.number);
            return (
              <tr key={it.id} className="hover:bg-zinc-50 dark:hover:bg-zinc-800/40">
                <td className={cn(td, "text-zinc-500 tabular-nums dark:text-zinc-400")}>{it.key}</td>
                <td className={td}>
                  <button type="button" className="max-w-64 truncate text-left hover:underline" onClick={() => { onOpen(it.number); }}>{it.title}</button>
                </td>
                {groups.map((g) => {
                  const c = m?.get(g.id);
                  return (
                    <Fragment key={g.id}>
                      <td className={cn(td, "border-l border-l-zinc-200 px-1 dark:border-l-zinc-800")}>
                        {c && (
                          <Link to={`/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(c.project_key)}?item=${String(c.number)}`}
                            aria-label={`${tlg.openPeriod}: ${c.project_key}-${String(c.number)}`} title={`${c.project_key}-${String(c.number)}`}
                            className="inline-flex size-6 items-center justify-center rounded text-zinc-500 hover:bg-zinc-100 hover:text-zinc-800 dark:text-zinc-400 dark:hover:bg-zinc-800 dark:hover:text-zinc-100">
                            <span aria-hidden>↗</span>
                          </Link>
                        )}
                      </td>
                      {config.columns.map((k) => <td key={k} className={td}>{cell(c, k)}</td>)}
                    </Fragment>
                  );
                })}
              </tr>
            );
          })}
        </tbody>
      </table>
      {hasMore && (
        <div className="p-2 text-center">
          <button type="button" className="text-sm text-brand-700 hover:underline dark:text-brand-300" onClick={loadMore}>{tlg.loadMore}</button>
        </div>
      )}
    </div>
  );
}
