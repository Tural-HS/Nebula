// Year tabs above a project's table (ADR-0075): "Main table", then one tab
// per year of the linked period items (e.g. a lease's KASKO and MTPL
// policies). A year tab lists the same rows with that year's period fields,
// one column group per kind. A cell edits its period item in place
// (ADR-0076); the ↗ at the start of a group opens the item.
import { useQueryClient } from "@tanstack/react-query";
import { Fragment, useId, useState } from "react";
import { Link, useSearchParams } from "react-router";

import { ApiError } from "../api/client";
import { useUpdateItem, type PeriodCell, type PeriodsConfig, type ProjectRules } from "../api/hooks";
import { t } from "../i18n";
import { FieldEditor } from "./FieldEditor";
import { useToast } from "./toast-context";
import type { FieldDefinition, FieldValue, Item, Member } from "../api/types";
import { tlg } from "../i18n-ledger";
import { cn } from "../lib/cn";
import { DUE_TODAY_CELL, LATE_CELL, renewalMark, type RenewalWatch } from "../lib/overdue";
import { formatFieldValue } from "../lib/views";
import { ChoiceChip } from "./ChoiceChip";

export function YearTabs({ years, year }: { years: number; year: number }) {
  const [params] = useSearchParams();
  const href = (y: number) => {
    const p = new URLSearchParams(params);
    if (y > 0) p.set("year", String(y));
    else p.delete("year");
    p.delete("item");
    return `?${p.toString()}`;
  };
  const tabs = [0, ...Array.from({ length: Math.max(years, 1) }, (_, i) => i + 1)];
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
  const qc = useQueryClient();
  const toast = useToast();
  const update = useUpdateItem(ws, periodProjectKey);
  const editorId = useId();
  const [editing, setEditing] = useState<string | null>(null); // "<period number>:<field key>"
  const memberList = [...members.values()];
  const save = (c: PeriodCell, key: string, v: FieldValue) => {
    setEditing(null);
    if (JSON.stringify(c.fields[key] ?? null) === JSON.stringify(v ?? null)) return;
    update.mutate({ n: c.number, patch: { version: c.version, fields: { [key]: v } } }, {
      onError: (e) => { toast("error", e instanceof ApiError && e.isConflict ? t.conflict : t.errorGeneric); },
      onSettled: () => { void qc.invalidateQueries({ queryKey: ["ws", ws, "p", project, "periods"] }); },
    });
  };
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
  const watches = new Map<string, RenewalWatch>();
  for (const r of periodRules?.reminders ?? []) if (r.status_field && r.done) watches.set(r.field, { statusField: r.status_field, done: r.done });

  const cell = (c: PeriodCell | undefined, key: string) => {
    if (!c) return <span className="text-zinc-400 dark:text-zinc-500">—</span>;
    const def = fields.get(key);
    const raw = c.fields[key];
    const slot = `${String(c.number)}:${key}`;
    const editable = canEdit && def !== undefined && !def.archived && def.type !== "formula";
    if (editable && editing === slot) {
      return (
        <div className="min-w-40" onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); setEditing(null); } }}
          onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget)) setEditing(null); }}
          ref={(el) => { if (el && !el.contains(document.activeElement)) el.querySelector<HTMLElement>("input, select, textarea")?.focus(); }}>
          <FieldEditor id={`${editorId}-${slot}`} def={def} value={raw} members={memberList} onCommit={(v) => { save(c, key, v); }} />
        </div>
      );
    }
    const text = raw === undefined || raw === null || raw === "" ? "" : formatFieldValue(def, raw, members);
    const color = def?.type === "select" && typeof raw === "string" ? def.options.choices?.find((ch) => ch.id === raw)?.color : undefined;
    const body = color ? <ChoiceChip color={color} text={text} /> : text;
    const watch = watches.get(key);
    const mark = watch ? renewalMark({ fields: c.fields, status: { category: c.category } }, key, watch) : 0;
    const fill = mark === "today" ? DUE_TODAY_CELL : mark ? LATE_CELL[mark] : "";
    const shown = body || <span className="text-zinc-400 dark:text-zinc-500">·</span>;
    const common = {
      "data-late": mark && mark !== "today" ? mark : undefined,
      "data-due-today": mark === "today" ? "" : undefined,
      className: cn("-mx-1 block w-full truncate rounded px-1 text-left", fill),
    };
    if (!editable) return <span {...common} title={text}>{shown}</span>;
    return (
      <button type="button" {...common} className={cn(common.className, "hover:ring-1 hover:ring-zinc-300 dark:hover:ring-zinc-600")}
        aria-label={`${def.name}: ${text || "—"}`} onClick={() => { setEditing(slot); }}>
        {shown}
      </button>
    );
  };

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
                  <th key={`${g.id}:${k}`} scope="col" className={th}>{fields.get(k)?.name ?? k}</th>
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
