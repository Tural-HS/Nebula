import { useEffect, useRef, useState, type ReactNode } from "react";

import { ApiError } from "../api/client";
import type { FieldDefinition, SavedView, Status } from "../api/types";
import { useViewMutations } from "../api/views";
import { useToast } from "../components/toast-context";
import { Button, Dialog, FieldError, Input, Label, Select } from "../components/ui";
import { t } from "../i18n";
import { tv } from "../i18n-views";
import { canShowOnCard } from "../lib/cardChips";
import { cn } from "../lib/cn";
import { FILTER_EMPTY, FILTER_SET } from "../lib/columnFilter";
import { filterValueText } from "../lib/filterChips";
import { valueType } from "../lib/formula";
import { statusGroups } from "../lib/statusNames";
import { BUILTIN_COLUMNS, columnHeader, DEFAULT_COLUMNS, MAX_COLUMNS, moveColumn, placeColumn, viewFromState, type PageState } from "../lib/views";
import { useConfirm } from "../components/confirm-context";

/**
 * A small disclosure panel that closes on outside click and Escape. Inline,
 * it is a plain titled group instead (inside the phone filter sheet, where a
 * panel inside a panel would be hard to use).
 */
export function Popover({ label, children, align = "left", inline = false, plain = false, primary = false, summaryLabel }: {
  label: ReactNode; children: ReactNode; align?: "left" | "right"; inline?: boolean;
  /** A borderless toggle, like the header's icon buttons (search, bell). */
  plain?: boolean;
  /** Filled, like the page's main button. */
  primary?: boolean;
  /** Accessible name of the toggle when the label is only a symbol. */
  summaryLabel?: string;
}) {
  const ref = useRef<HTMLDetailsElement>(null);
  // Content is rendered only while open, so closed panels add no duplicate
  // labels ("Son tarix", "İcraçı") to the page.
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const close = (e: Event) => {
      const d = ref.current;
      if (!d?.open || !(e instanceof KeyboardEvent ? e.key === "Escape" : !d.contains(e.target as Node))) return;
      // Esc from inside: the content unmounts, so focus goes back to the toggle
      // instead of falling to <body> (WCAG 2.4.3).
      const inside = d.contains(document.activeElement);
      d.open = false;
      // Handled: the item panel's Esc (window listener) must not close too.
      if (e instanceof KeyboardEvent) e.preventDefault();
      if (inside && e instanceof KeyboardEvent) d.querySelector("summary")?.focus();
    };
    document.addEventListener("pointerdown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("pointerdown", close);
      document.removeEventListener("keydown", close);
    };
  }, []);
  if (inline) {
    return (
      <section className="rounded-lg p-3 text-sm ring-1 ring-zinc-200 dark:ring-zinc-700">
        <h3 className="mb-2 font-medium">{label}</h3>
        {children}
      </section>
    );
  }
  return (
    <details ref={ref} className="relative" onToggle={(e) => { setOpen(e.currentTarget.open); }}>
      <summary
        aria-label={summaryLabel}
        className={cn(
          "inline-flex cursor-pointer list-none items-center justify-center gap-1 rounded-md pointer-coarse:min-h-11 pointer-coarse:min-w-11 text-sm font-medium whitespace-nowrap text-zinc-800 dark:text-zinc-100 [&::-webkit-details-marker]:hidden",
          plain
            ? "px-1.5 py-1 hover:bg-zinc-100 dark:hover:bg-zinc-800"
            : primary
              ? "bg-brand-600 px-3 py-1.5 text-white hover:bg-brand-700 dark:text-white"
              : "bg-white px-3 py-1.5 ring-1 ring-zinc-300 hover:bg-zinc-50 dark:bg-zinc-900 dark:ring-zinc-700 dark:hover:bg-zinc-800",
        )}
      >
        {label}
      </summary>
      {open && <div
        className={cn(
          "absolute z-20 mt-1 max-h-[70vh] w-72 max-w-[calc(100vw-2rem)] max-sm:fixed max-sm:inset-x-2 max-sm:top-auto max-sm:w-auto max-sm:max-w-none overflow-y-auto rounded-lg bg-white p-3 text-sm shadow-lg ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-700",
          align === "right" ? "right-0" : "left-0",
        )}
      >
        {children}
      </div>}
    </details>
  );
}

const errText = (err: unknown) => (err instanceof ApiError ? err.message : t.errorGeneric);

// ---------------------------------------------------------------------------
// View switcher: "Hamısı" plus personal and shared views; save, rename,
// share and delete where allowed (the server decides, can_edit mirrors it).
// ---------------------------------------------------------------------------

export function ViewSwitcher({ ws, project, views, active, dirty, state, isAdmin, onSelect, defaultViewId = null, onSetDefault }: {
  ws: string;
  project: string;
  views: SavedView[];
  active: SavedView | undefined;
  dirty: boolean;
  state: PageState;
  isAdmin: boolean;
  onSelect: (v: SavedView | null) => void;
  /** The project's default view (it opens with it) and, for admins, how to change it. */
  defaultViewId?: string | null;
  onSetDefault?: (id: string | null) => Promise<unknown>;
}) {
  const confirm = useConfirm();
  const toast = useToast();
  const m = useViewMutations(ws, project);
  const [dialog, setDialog] = useState<"create" | "rename" | null>(null);
  const [name, setName] = useState("");
  const [shared, setShared] = useState(false);
  const personal = views.filter((v) => !v.shared);
  const common = views.filter((v) => v.shared);

  const submit = async () => {
    try {
      if (dialog === "create") {
        const v = await m.create.mutateAsync({ name, shared, ...viewFromState(state) });
        toast("success", tv.savedView(v.name));
        onSelect(v);
      } else if (dialog === "rename" && active) {
        await m.update.mutateAsync({ id: active.id, body: { name } });
      }
      setDialog(null);
    } catch {
      // shown in the dialog
    }
  };
  const run = async (p: Promise<unknown>, ok?: string) => {
    try {
      await p;
      if (ok) toast("success", ok);
    } catch (err) {
      toast("error", errText(err));
    }
  };

  return (
    <div className="flex shrink-0 items-center gap-2">
      <Select
        aria-label={tv.views}
        value={active?.id ?? ""}
        onChange={(e) => { onSelect(views.find((v) => v.id === e.target.value) ?? null); }}
        // As wide as the chosen view's name ("Əsas cədvəl · standart" was cut at 12rem), capped.
        className="w-auto max-w-64 field-sizing-content"
      >
        <option value="">{tv.allItems}</option>
        {personal.length > 0 && (
          <optgroup label={tv.personal}>
            {personal.map((v) => <option key={v.id} value={v.id}>{v.name}</option>)}
          </optgroup>
        )}
        {common.length > 0 && (
          <optgroup label={tv.shared}>
            {common.map((v) => <option key={v.id} value={v.id}>{v.id === defaultViewId ? `${v.name} · ${tv.defaultMark}` : v.name}</option>)}
          </optgroup>
        )}
      </Select>
      {active && dirty && <span className="text-xs whitespace-nowrap text-amber-700 dark:text-amber-400">{tv.modified}</span>}
      {active?.can_edit && dirty && (
        <Button
          variant="primary"
          disabled={m.update.isPending}
          onClick={() => void run(m.update.mutateAsync({ id: active.id, body: viewFromState(state) }), t.saved)}
        >
          {tv.saveChanges}
        </Button>
      )}
      <Button
        title={tv.saveAs}
        onClick={() => {
          setName("");
          setShared(false);
          m.create.reset();
          setDialog("create");
        }}
      >
        {/* Up to 1536 px a "+" keeps the toolbar one row (ADR-0035; at 1280 px the label wrapped it); the name stays for screen readers. */}
        <span aria-hidden className="hidden md:max-2xl:inline">＋</span>
        <span className="md:max-2xl:sr-only">{tv.saveAs}</span>
      </Button>
      {active?.can_edit && (
        <Popover label={<span aria-hidden>⋯</span>} summaryLabel={tv.viewMenu}>
          <div className="flex flex-col items-stretch gap-1">
            <Button variant="ghost" className="justify-start" onClick={() => { setName(active.name); m.update.reset(); setDialog("rename"); }}>
              {tv.rename}
            </Button>
            {(active.shared || isAdmin) && (
              <Button
                variant="ghost"
                className="justify-start"
                onClick={() => void run(m.update.mutateAsync({ id: active.id, body: { shared: !active.shared } }), t.saved)}
              >
                {active.shared ? tv.unshare : tv.share}
              </Button>
            )}
            {active.shared && isAdmin && onSetDefault && (
              <Button
                variant="ghost"
                className="justify-start"
                onClick={() => void run(onSetDefault(active.id === defaultViewId ? null : active.id), t.saved)}
              >
                {active.id === defaultViewId ? tv.unsetDefault : tv.makeDefault}
              </Button>
            )}
            <Button
              variant="ghost"
              className="justify-start text-red-700 dark:text-red-400"
              onClick={() => {
                void confirm({ title: tv.confirmDelete(active.name), action: t.delete, danger: true }).then((ok) => {
                  if (ok) void run(m.remove.mutateAsync(active.id).then(() => { onSelect(null); }), t.deleted);
                });
              }}
            >
              {tv.remove}
            </Button>
          </div>
        </Popover>
      )}

      <Dialog open={dialog !== null} onClose={() => { setDialog(null); }} title={dialog === "rename" ? tv.renameTitle : tv.newViewTitle}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <Label htmlFor="view-name">{tv.viewName}</Label>
          <Input id="view-name" required maxLength={100} value={name} onChange={(e) => { setName(e.target.value); }} autoFocus />
          {dialog === "create" && isAdmin && (
            <label className="mt-3 flex items-start gap-2 text-sm">
              <input type="checkbox" className="mt-0.5" checked={shared} onChange={(e) => { setShared(e.target.checked); }} />
              <span>
                {tv.share}
                <span className="block text-xs text-zinc-500 dark:text-zinc-400">{tv.shareHint}</span>
              </span>
            </label>
          )}
          <FieldError error={dialog === "create" ? m.create.error : m.update.error} />
          <div className="mt-4 flex justify-end gap-2">
            <Button onClick={() => { setDialog(null); }}>{t.cancel}</Button>
            <Button type="submit" variant="primary" disabled={m.create.isPending || m.update.isPending || !name.trim()}>
              {t.save}
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Column picker: built-ins and active custom fields, toggled and reordered.
// ---------------------------------------------------------------------------

export function ColumnPicker({ columns, fields, onChange, inline, canReorder = true }: {
  columns: string[];
  fields: ReadonlyMap<string, FieldDefinition>;
  onChange: (columns: string[]) => void;
  inline?: boolean;
  /** Reordering (drag handles and arrows) is admin-only; others only toggle. */
  canReorder?: boolean;
}) {
  const fieldCols = [...fields.values()].filter((f) => !f.archived).map((f) => "field." + f.key);
  const all = [...BUILTIN_COLUMNS, ...fieldCols];
  const hidden = all.filter((c) => !columns.includes(c));
  const [query, setQuery] = useState("");
  const [dragging, setDragging] = useState<string | null>(null);
  const [drop, setDrop] = useState<{ col: string; after: boolean } | null>(null);
  const toggle = (c: string, on: boolean) => {
    onChange(on ? [...columns, c] : columns.filter((x) => x !== c));
  };
  const labelOf = (c: string) => (c === "key" ? "#" : columnHeader(c, fields));
  const q = query.trim().toLocaleLowerCase();
  const rows = [...columns.filter((c) => all.includes(c)), ...hidden].filter((c) => !q || labelOf(c).toLocaleLowerCase().includes(q));
  const endDrag = () => { setDragging(null); setDrop(null); };
  return (
    <Popover label={tv.columns} inline={inline}>
      <p className="mb-2 text-xs text-zinc-500 dark:text-zinc-400">{canReorder ? tv.columnsDragHint : tv.columnsHint}</p>
      {all.length > 8 && (
        <input
          type="search"
          value={query}
          onChange={(e) => { setQuery(e.target.value); }}
          placeholder={tv.columnsSearch}
          aria-label={tv.columnsSearch}
          className="mb-2 w-full rounded-md border border-zinc-300 bg-white px-2 py-1 text-sm dark:border-zinc-700 dark:bg-zinc-900"
        />
      )}
      <ul className="flex flex-col gap-1">
        {rows.map((c) => {
          const on = columns.includes(c);
          const label = columnHeader(c, fields);
          const movable = canReorder && on;
          const mark = drop?.col === c && dragging !== c ? (drop.after ? "border-b-2 border-b-brand-500" : "border-t-2 border-t-brand-500") : "border-y-2 border-y-transparent";
          return (
            <li
              key={c}
              data-column={c}
              className={cn("flex items-center gap-2 rounded", mark, dragging === c && "opacity-50")}
              onDragOver={movable && dragging ? (e) => {
                e.preventDefault();
                const r = e.currentTarget.getBoundingClientRect();
                setDrop({ col: c, after: e.clientY > r.top + r.height / 2 });
              } : undefined}
              onDrop={movable && dragging ? (e) => {
                e.preventDefault();
                if (drop) onChange(placeColumn(columns, dragging, drop.col, drop.after));
                endDrag();
              } : undefined}
            >
              {movable && (
                <span
                  draggable
                  role="img"
                  aria-label={`${label}: ${tv.dragToMove}`}
                  title={tv.dragToMove}
                  className="cursor-grab select-none px-0.5 text-zinc-400 active:cursor-grabbing dark:text-zinc-500"
                  onDragStart={(e) => { e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", c); setDragging(c); }}
                  onDragEnd={endDrag}
                >
                  ⠿
                </span>
              )}
              <label className="flex min-w-0 flex-1 items-center gap-2 pointer-coarse:min-h-11">
                <input
                  type="checkbox"
                  checked={on}
                  disabled={c === "title" || (!on && columns.length >= MAX_COLUMNS)}
                  onChange={(e) => { toggle(c, e.target.checked); }}
                />
                <span className="truncate" title={c === "key" ? undefined : label}>{labelOf(c)}</span>
              </label>
              {movable && (
                <span className="flex shrink-0 gap-0.5">
                  <button type="button" className={MOVE_BUTTON} aria-label={`${label}: ${tv.moveLeft}`} onClick={() => { onChange(moveColumn(columns, c, -1)); }}>
                    ↑
                  </button>
                  <button type="button" className={MOVE_BUTTON} aria-label={`${label}: ${tv.moveRight}`} onClick={() => { onChange(moveColumn(columns, c, 1)); }}>
                    ↓
                  </button>
                </span>
              )}
            </li>
          );
        })}
      </ul>
      {canReorder && (
        <Button variant="ghost" className="mt-2 w-full" onClick={() => { onChange([...DEFAULT_COLUMNS]); }}>
          {tv.resetColumns}
        </Button>
      )}
    </Popover>
  );
}

/**
 * Which select fields calendar cards show as chips (ADR-0087), and which
 * yes/no badge fields (ADR-0105). They are kept in the view's columns, so a
 * saved view remembers them; turning one on adds the column at the end,
 * which the table shows too.
 */
export function CardFieldsPicker({ columns, fields, onChange, inline }: {
  columns: string[];
  fields: ReadonlyMap<string, FieldDefinition>;
  onChange: (columns: string[]) => void;
  inline?: boolean;
}) {
  // Yes/no fields marked as card badges (ADR-0105) can be picked too.
  const selects = [...fields.values()].filter(canShowOnCard);
  if (selects.length === 0) return null;
  return (
    <Popover label={tv.cardFields} inline={inline}>
      <p className="mb-2 text-xs text-zinc-500 dark:text-zinc-400">{tv.cardFieldsHint}</p>
      <ul className="flex flex-col gap-1">
        {selects.map((f) => {
          const c = "field." + f.key;
          const on = columns.includes(c);
          return (
            <li key={f.key}>
              <label className="flex min-w-0 items-center gap-2 pointer-coarse:min-h-11">
                <input
                  type="checkbox"
                  checked={on}
                  disabled={!on && columns.length >= MAX_COLUMNS}
                  onChange={(e) => { onChange(e.target.checked ? [...columns, c] : columns.filter((x) => x !== c)); }}
                />
                <span className="truncate" title={f.name}>{f.name}</span>
              </label>
            </li>
          );
        })}
      </ul>
    </Popover>
  );
}

// ---------------------------------------------------------------------------
// More filters: statuses and select / boolean custom fields.
// ---------------------------------------------------------------------------

const MOVE_BUTTON = "rounded px-1.5 text-zinc-500 dark:text-zinc-400 hover:bg-zinc-100 pointer-coarse:min-h-11 pointer-coarse:min-w-11 dark:hover:bg-zinc-800";

const isListValue = (v: string | undefined) => v !== undefined && (v === FILTER_EMPTY || v === FILTER_SET || v.startsWith("in:"));

export function FilterPicker({ statuses, fields, status, values, onStatus, onField, onClear, inline }: {
  statuses: Status[];
  fields: ReadonlyMap<string, FieldDefinition>;
  status: string[];
  values: Record<string, string>;
  onStatus: (ids: string[]) => void;
  onField: (key: string, value: string) => void;
  onClear: () => void;
  inline?: boolean;
}) {
  const filterable = [...fields.values()].filter((f) => !f.archived && (f.type === "select" || f.type === "multi_select" || f.type === "money" || valueType(f) === "boolean"));
  const active = status.length + Object.keys(values).length;
  return (
    <Popover label={inline ? tv.statusFilter : active > 0 ? tv.activeFilters(active) : tv.filters} inline={inline}>
      <fieldset>
        <legend className={cn("mb-1 text-xs font-medium text-zinc-600 dark:text-zinc-400", inline && "sr-only")}>{tv.statusFilter}</legend>
        <ul className="flex flex-col gap-1">
          {/* One box per status name: item types have their own workflows,
              so a name can stand for several statuses, all ticked together. */}
          {statusGroups(statuses).map((g) => (
            <li key={g.ids[0]}>
              <label className="flex items-center gap-2 pointer-coarse:min-h-11">
                <input
                  type="checkbox"
                  checked={g.ids.some((id) => status.includes(id))}
                  onChange={(e) => {
                    const rest = status.filter((x) => !g.ids.includes(x));
                    onStatus(e.target.checked ? [...rest, ...g.ids] : rest);
                  }}
                />
                {g.name}
              </label>
            </li>
          ))}
        </ul>
      </fieldset>
      {filterable.map((f) => (
        <div key={f.key} className="mt-3">
          <Label htmlFor={`filter-${f.key}`}>{tv.fieldFilter(f.name)}</Label>
          <Select id={`filter-${f.key}`} value={values[f.key] ?? ""} onChange={(e) => { onField(f.key, e.target.value); }}>
            <option value="">{tv.anyValue}</option>
            {/* Set in the column's own menu (several choices, empty, set): shown, not lost as "any". */}
            {isListValue(values[f.key]) && <option value={values[f.key]}>{filterValueText(f, values[f.key] ?? "")}</option>}
            {valueType(f) === "boolean" ? (
              <>
                <option value="true">{t.yes}</option>
                <option value="false">{t.no}</option>
              </>
            ) : f.type === "money" ? (
              // Money filters by currency (ADR-0044).
              (f.options.money?.currencies ?? []).map((c) => <option key={c} value={c}>{c}</option>)
            ) : (
              (f.options.choices ?? []).map((c) => <option key={c.id} value={c.id}>{c.label}</option>)
            )}
          </Select>
        </div>
      ))}
      {active > 0 && (
        <Button variant="ghost" className="mt-3 w-full" onClick={onClear}>
          {tv.clearFilters}
        </Button>
      )}
    </Popover>
  );
}
