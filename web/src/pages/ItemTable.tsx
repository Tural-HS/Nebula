import { useVirtualizer } from "@tanstack/react-virtual";
import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";

import type { FieldDefinition, FieldSums, Item, Member, Status } from "../api/types";
import { SignalCell, StatusText } from "../components/Signals";
import { PassiveBadge } from "../components/PassiveBadge";
import { PickMark } from "../components/PickMark";
import { isPhoneField, phoneText, telHref } from "../lib/phone";
import { tc } from "../i18n-calendar";
import { cellHref, inlineKind, lockedKind, type InlineEdit } from "../lib/inline";
import { CellSheet } from "./CellSheet";
import { InlineCell } from "./InlineCell";
import { useLongPress } from "../lib/useLongPress";
import { Avatar, DueChip } from "../components/ui";
import { t } from "../i18n";
import { tv } from "../i18n-views";
import { cn } from "../lib/cn";
import { formatDateTime, formatRelative } from "../lib/format";
import { displayColumns, FINE_POINTER, useCompact, useMediaQuery } from "../lib/responsive";
import { amountText, columnHeader, fieldKey, formatFieldValue, isFieldColumn, withUnit } from "../lib/views";
import { isAmount, isFormula, isSortable, valueType } from "../lib/formula";
import { choicesValue, filterKind, pickedChoices } from "../lib/columnFilter";
import { clampWidth, MAX_WIDTH, MIN_WIDTH, useColumnWidths } from "../lib/columnWidths";
import type { Density } from "../lib/density";
import { ColumnMenu } from "../components/ColumnMenu";
import type { ItemSort } from "../api/hooks";
import { formatMoneyTotals } from "../lib/money";
import { tm } from "../i18n-money";
import { tf } from "../i18n-formulas";
import { tlg } from "../i18n-ledger";
import { ROW_STRIPE, rowSignal } from "../lib/queues";
import { ChoiceChip } from "../components/ChoiceChip";
import { tickedTitle } from "../lib/cardChips";
import { BandChip } from "../components/BandChip";
import { bandOf } from "../lib/bands";
import { groupIds, pickedGroups, statusGroups } from "../lib/statusNames";
import { DebtHint } from "../components/DebtHint";
import { tdb } from "../i18n-debt";
import { beyondBalance, debtOf, type DebtFields } from "../lib/debt";
import { DUE_TODAY_CELL, isDueToday, itemLateLevel, LATE_CELL, renewalMark, type RenewalWatch } from "../lib/overdue";

// ---------------------------------------------------------------------------
// Table: virtualized, so only visible rows are in the DOM (100k rows stay
// smooth). Columns come from the page state (built-ins and custom fields);
// one scroll container moves both ways, with a sticky header, key column and
// totals row, so many columns stay usable on a phone. On narrow screens the
// title is pinned instead, with the key folded into it (lib/responsive).
// ---------------------------------------------------------------------------

// Dense rows for a mouse (ADR-0035); touch keeps 44 px targets (ADR-0019).
const ROW_HEIGHT = 28; // dense, like a spreadsheet (ADR-0047)
const COMPACT_ROW_HEIGHT = 24; // "Sıx" density (ADR-0048)
const TOUCH_ROW_HEIGHT = 44;
/** Not a user column: always right after the title (ADR-0035). */
// overflow-clip (not hidden): the column lines below are cut at the row edge
// without making the row a scroll container, which would break sticky cells.
// grid-rows-[100%]: the one row track is exactly the row height. Without it a
// cell taller than the row (the 32px inline editor) grew the track, so every
// cell was centred lower than the row and its bottom clipped.
const ROW = "grid grid-rows-[100%] items-center gap-1.5 overflow-clip px-2";
// A column line in the middle of the gap left of a cell (ADR-0047): spreadsheet-
// like ledgers need columns that read as columns. Taller than any row, clipped.
const COL_LINE = "relative before:pointer-events-none before:absolute before:-inset-y-10 before:-left-[3px] before:w-px before:bg-zinc-400 dark:before:bg-zinc-600";
// The pinned title starts in the gap (TITLE_PIN bleed): its line sits inside it.
const COL_LINE_PINNED = "relative before:pointer-events-none before:absolute before:-inset-y-10 before:left-[3px] before:w-px before:bg-zinc-400 dark:before:bg-zinc-600";
// Sticky cells need an opaque background: the page's.
const STICKY_LEFT = "sticky left-0 z-[1] bg-zinc-100 group-hover:bg-brand-50 dark:bg-zinc-950 dark:group-hover:bg-zinc-900";
const PINNED_FILL = "flex items-center self-stretch";
const STICKY_LEFT_HEAD = "sticky left-0 z-[2] bg-brand-50 dark:bg-zinc-900";
// On phones the pinned title gets a hairline so scrolled cells do not
// seem to run into it.
const STICKY_EDGE = "max-md:shadow-[1px_0_0_var(--color-zinc-200)] max-md:dark:shadow-[1px_0_0_var(--color-zinc-800)]";
// The pinned title beside the key (wide tables on desktop): the hairline on
// every screen, and a left bleed over the grid gap so cells never show through.
const TITLE_PIN = "-ml-1.5 pl-1.5 shadow-[1px_0_0_var(--color-zinc-400)] dark:shadow-[1px_0_0_var(--color-zinc-600)]";
const STICKY_LEFT_TOTAL = "sticky left-0 z-[1] bg-zinc-200 dark:bg-zinc-900";

/** Grid track and minimum width (rem) of a column. */
function track(col: string, def: FieldDefinition | undefined, compact: boolean): [string, number] {
  switch (col) {
    case "key":
      return ["4.5rem", 4.5];
    case "doc_number":
      return ["5.5rem", 5.5];
    case "title":
      // Pinned on phones: leave about half of a 375 px screen for the rest.
      // Desktop: wide enough for full person and company names (ledgers).
      return compact ? ["minmax(10.5rem,1fr)", 10.5] : ["minmax(14rem,1fr)", 14];
    case "type":
      return ["7rem", 7];
    case "status":
      return ["7rem", 7];
    case "assignee":
      return ["8.5rem", 8.5];
    case "due_date":
      // Fits an overdue chip ("⏰ 25 noy 2026 · 123", ru "25 сент. 2026 г. · 12");
      // at 6.5rem it spilled into the next column.
      return ["9rem", 9];
    case "created_at":
    case "updated_at":
      return ["6.5rem", 6.5];
  }
  switch (def?.type) {
    case "number":
      return ["5.5rem", 5.5];
    case "date":
      return ["6rem", 6];
    case "boolean":
      return ["5rem", 5]; // a check mark; the header (with its filter button) wraps to two lines
    case "text":
      return ["7.5rem", 7.5];
    case "select":
      return ["6.5rem", 6.5];
    case "long_text":
    case "multi_select":
      return ["14rem", 14];
    default:
      return ["11rem", 11];
  }
}

/** Row selection for bulk edits (ADR-0023). */
export interface TableSelection {
  selected: ReadonlySet<number>;
  toggle: (n: number) => void;
  /** "all" when every loaded row is selected, "some", or "none". */
  state: "all" | "some" | "none";
  toggleAll: () => void;
  /**
   * Touch screens (ADR-0154): whether rows are being picked, so a tap ticks
   * instead of opening, and how a held row starts it.
   */
  picking?: boolean;
  start?: (n: number) => void;
}

/** A column group (ADR-0083): one period year's columns, or the narrow
 * strip a closed year leaves behind. */
export interface ColumnGroup {
  key: string;
  label: string;
  open: boolean;
  /** A tinted background, to tell the group apart from its neighbours. */
  tint: boolean;
}

export interface ColumnAlias {
  /** The column a copy shows: cells, editing and width. */
  base: (col: string) => string;
  /** The visible header, short (the group band names the year). */
  header: (col: string) => string | undefined;
  /** The full name, for screen readers and edit buttons. */
  label: (col: string) => string | undefined;
  group: (col: string) => ColumnGroup | undefined;
  onToggle: (key: string) => void;
  /** Adds a group (one more year), shown at the end of the last group. */
  onAdd?: (() => void) | undefined;
  addLabel?: string | undefined;
}

/** A tinted group cell fills its row height and the column gap. */
const GROUP_TINT = "-mx-[3px] flex items-center self-stretch bg-violet-50 px-[3px] dark:bg-violet-950/40";
const COL_LINE_TINT = "relative before:pointer-events-none before:absolute before:-inset-y-10 before:left-0 before:w-px before:bg-zinc-400 dark:before:bg-zinc-600";
const GROUP_EDGE = "border-l-2 border-violet-300 dark:border-violet-700";

/** A grouped cell's classes: the group's first column carries the edge
 * line (with room before the text); a tinted group fills the gaps. */
function groupCell(start: boolean, tint: boolean): string {
  if (start) return cn("flex items-center self-stretch pl-[5px]", GROUP_EDGE, tint ? "-mx-[3px] bg-violet-50 pr-[3px] dark:bg-violet-950/40" : "-ml-[3px]");
  // Inside a group the usual column line stays; a tinted cell is widened
  // over the gap, so its line sits on its own left edge.
  return tint ? cn(GROUP_TINT, COL_LINE_TINT) : COL_LINE;
}

/** A row's checkbox takes clicks around it too: a near miss must not open the card. */
const PICK = "-m-1.5 flex shrink-0 cursor-pointer p-1.5";

export function ItemTable({ items, columns: chosen, fields, members, sums, count, hasMore, loadingMore, loadMore, onOpen, selection, inline, filters, onFilter, statuses, statusFilter, onStatusFilter, lateFields, debts, renewals, overlay, alias, sort, onSort, density = "normal", widthScope, footer, onReorder }: {
  items: Item[];
  columns: string[];
  fields: ReadonlyMap<string, FieldDefinition>;
  members: Map<string, Member>;
  /** Totals of the number columns; undefined while loading or when there are none. */
  sums: FieldSums | undefined;
  /** Items matching the filters (all pages); shown in the footer. */
  count?: number | undefined;
  hasMore: boolean;
  loadingMore: boolean;
  loadMore: () => void;
  /** Where dragged column widths are remembered (e.g. "ws/PROJECT"); none: not resizable. */
  widthScope?: string;
  onOpen: (n: number) => void;
  selection?: TableSelection | undefined;
  /** Inline cell editing; absent for read-only users. */
  inline?: InlineEdit | undefined;
  /** Field filters of the list (?field.<key>=) and their setter: column header menus (ADR-0048). */
  filters?: Readonly<Record<string, string>> | undefined;
  onFilter?: ((key: string, value: string) => void) | undefined;
  /** The Status column's header filter: the statuses to offer, the chosen ones and their setter. */
  statuses?: readonly Status[] | undefined;
  statusFilter?: readonly string[] | undefined;
  onStatusFilter?: ((ids: string[]) => void) | undefined;
  /** Field keys whose cells, like the title, take an overdue item's band colour (ADR-0061). */
  lateFields?: ReadonlySet<string> | undefined;
  /** Adds up a late customer's unpaid months in the balance column (ADR-0157). */
  debts?: DebtFields | null | undefined;
  /** Reminder date fields with a renewal status (ADR-0072), by date field key. */
  renewals?: ReadonlyMap<string, RenewalWatch> | undefined;
  /** Shown after the last row once all rows are loaded: the add row. */
  footer?: ReactNode;
  /** Cells shown in place of a column's own value (ADR-0077: year overlay). */
  overlay?: ((it: Item, col: string) => ReactNode) | undefined;
  /** Copies of columns (ADR-0083: a column group per period year): the
   * column a copy shows (cells, editing, width) and its header. A copy has
   * no filter menu and no total. */
  alias?: ColumnAlias | undefined;
  sort?: ItemSort | undefined;
  onSort?: ((s: ItemSort) => void) | undefined;
  /** Row height and text size, chosen per browser (lib/density). */
  density?: Density;
  /** Header drag and drop (admins, mouse only): move `col` before or after `target`. */
  onReorder?: ((col: string, target: string, after: boolean) => void) | undefined;
}) {
  const compact = useCompact();
  // Touch screens have no room for checkboxes and inline editors: a tapped
  // cell opens its editor as a sheet, and rows are ticked in a mode of their
  // own (ADR-0154). A mouse or trackpad (also on a touch laptop) gets both.
  const fine = useMediaQuery(FINE_POINTER);
  const plainRows = compact || !fine;
  const select = plainRows ? undefined : selection;
  const edit = plainRows ? undefined : inline;
  const picking = plainRows && selection?.picking === true;
  const touchEdit = plainRows && !picking ? inline : undefined;
  const hold = useLongPress(plainRows && !picking ? selection?.start : undefined);
  const [sheet, setSheet] = useState<{ n: number; col: string } | null>(null);
  // Only the chosen columns (ADR-0088): signals sit beside the title.
  // On a phone the number to call comes right after the name, in reach without
  // scrolling sideways.
  const { columns, keyInTitle } = useMemo(() => {
    const shown = displayColumns(chosen, compact);
    if (!compact || shown.columns[0] !== "title") return shown;
    const isPhone = (c: string) => isFieldColumn(c) && isPhoneField(fields.get(fieldKey(c)));
    const rest = shown.columns.slice(1);
    return { ...shown, columns: ["title", ...rest.filter(isPhone), ...rest.filter((c) => !isPhone(c))] };
  }, [chosen, compact, fields]);
  // Header drag and drop: only the chosen columns move (not year copies or
  // the pinned key), and only with a mouse on a wide screen.
  const [dragCol, setDragCol] = useState<string | null>(null);
  const [dropAt, setDropAt] = useState<{ col: string; after: boolean } | null>(null);
  const movable = (c: string) => onReorder !== undefined && !plainRows && c !== "key" && chosen.includes(c);
  const endDrag = () => { setDragCol(null); setDropAt(null); };
  const dense = density === "compact";
  // Phones: no third line of facts under the title (it repeated the amounts of
  // the columns beside it and cost a third of the rows, ADR-0154).
  const rowHeight = plainRows ? TOUCH_ROW_HEIGHT : dense ? COMPACT_ROW_HEIGHT : ROW_HEIGHT;
  const rowText = dense ? "text-xs" : "text-[0.8125rem]";
  const scrollRef = useRef<HTMLDivElement>(null);
  // eslint-disable-next-line react-hooks/incompatible-library -- TanStack Virtual is designed for this usage
  const virtualizer = useVirtualizer({
    count: hasMore ? items.length + 1 : items.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 12,
  });
  const rows = virtualizer.getVirtualItems();
  const lastIndex = rows.at(-1)?.index ?? 0;

  useEffect(() => {
    if (hasMore && !loadingMore && lastIndex >= items.length - 1) loadMore();
  }, [hasMore, loadingMore, lastIndex, items.length, loadMore]);

  // Dragged widths (desktop only; phones keep the fitted layout).
  const resizable = widthScope !== undefined && !compact;
  const [widths, setWidth] = useColumnWidths(resizable ? widthScope : undefined);
  const baseOf = useCallback((c: string) => alias?.base(c) ?? c, [alias]);
  const owing = debts && items.some((it) => { const d = debtOf(it, debts); return d && beyondBalance(d); }) ? debts.remaining : null;
  const { grid, firstWidth, colWidths } = useMemo(() => {
    const tracks = columns.map((c): [string, number] => {
      if (alias?.group(c)?.open === false) return ["2rem", 2] as [string, number];
      const w = resizable ? widths[c] : undefined;
      // A dragged width is the width, the title's too: as a minimum the
      // title kept filling the free room and could not be made narrower.
      if (w !== undefined && c !== columns[0]) return [`${String(w)}rem`, w];
      // Room for what is overdue beside the balance (ADR-0159).
      if (owing && baseOf(c) === "field." + owing) return ["9.5rem", 9.5];
      return track(baseOf(c), isFieldColumn(baseOf(c)) ? fields.get(fieldKey(baseOf(c))) : undefined, compact);
    });
    const base = tracks.map(([, w]) => w);
    // The first column also holds the row checkbox: 2 rem wider.
    const first = tracks[0];
    if (select && first) {
      const [g, w] = first;
      tracks[0] = [g.startsWith("minmax(") ? g.replace(/^minmax\(([\d.]+)rem/, (_m, n: string) => `minmax(${String(Number(n) + 1.5)}rem`) : `${String(w + 1.5)}rem`, w + 1.5];
    }
    const rem = tracks.reduce((n, [, w]) => n + w, 0) + 0.375 * (tracks.length - 1) + 1; // gaps and padding
    const g: CSSProperties = { gridTemplateColumns: tracks.map(([t]) => t).join(" "), minWidth: `${String(rem)}rem` };
    return { grid: g, firstWidth: tracks[0]?.[1] ?? 0, colWidths: base };
  }, [columns, fields, compact, select, resizable, widths, baseOf, alias, owing]);
  // Desktop: the key and the title both stay while the table scrolls sideways
  // (phones already pin the title, which carries the key).
  const pinTitle = columns[0] === "key" && columns[1] === "title";
  const pin = (i: number, sticky: string = STICKY_LEFT): { className: string | false; style: CSSProperties | undefined } =>
    // Pinned cells fill the row height (self-stretch), so their background
    // covers taller cells (two-line headers) scrolling underneath.
    i === 0
      ? { className: cn(sticky, PINNED_FILL, !pinTitle && STICKY_EDGE), style: undefined }
      : pinTitle && i === 1
        ? { className: cn(sticky, PINNED_FILL, TITLE_PIN), style: { left: `${String(firstWidth)}rem` } }
        : { className: false, style: undefined };
  const line = (i: number) => (i === 0 ? false : pinTitle && i === 1 ? COL_LINE_PINNED : COL_LINE);
  const header = (c: string) => (alias?.header(c) ?? columnHeader(baseOf(c), fields));
  const fullHeader = (c: string) => alias?.label(c) ?? header(c);
  // Column groups (ADR-0083): a band above the headers, one span per group.
  const groupOf = (c: string) => alias?.group(c);
  const hasGroups = alias !== undefined && columns.some((c) => groupOf(c) !== undefined);
  const groupStart = (i: number) => {
    const g = groupOf(columns[i] ?? "");
    return g !== undefined && (i === 0 || groupOf(columns[i - 1] ?? "")?.key !== g.key);
  };
  const tintOf = (c: string) => groupOf(c)?.tint === true;
  // Number and money columns: right-aligned tabular figures with a total.
  const numeric = (c: string) => isFieldColumn(c) && isAmount(fields.get(fieldKey(c)));
  const isBoolCol = (c: string) => isFieldColumn(c) && valueType(fields.get(fieldKey(c))) === "boolean";
  const isMoneyCol = (c: string) => isFieldColumn(c) && fields.get(fieldKey(c))?.type === "money";
  // Formula columns are computed and read-only (ADR-0030): marked with ƒ.
  const formulaDef = (c: string) => {
    const def = isFieldColumn(c) ? fields.get(fieldKey(c)) : undefined;
    return isFormula(def) ? def : undefined;
  };
  const hasSums = columns.some(numeric);
  const labelAt = Math.max(0, columns.findIndex((c) => !numeric(c)));

  const cell = (it: Item, col: string): ReactNode => {
    switch (col) {
      case "key":
        return <span className="text-xs text-zinc-500 dark:text-zinc-400 tabular-nums">{it.key}</span>;
      case "doc_number":
        return it.doc_number ? <span className="font-medium tabular-nums">{it.doc_number}</span> : null;
      case "title": {
        const title = (
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate font-medium" title={it.title}>{it.title}</span>
            {it.passive && <PassiveBadge />}
            {!keyInTitle && <SignalCell item={it} withDue={false} inline />}
          </span>
        );
        return keyInTitle ? (
          <span className="flex min-w-0 flex-col leading-tight">
            <span className="flex min-w-0 items-center gap-1.5 overflow-hidden text-2xs text-zinc-600 dark:text-zinc-300 tabular-nums">
              <span className="shrink-0">{it.key}</span>
              <SignalCell item={it} withDue inline /* the due column is off-screen on phones */ />
            </span>
            {title}
          </span>
        ) : title;
      }
      case "type":
        return <span className="block truncate text-zinc-600 dark:text-zinc-400" title={it.type.name}>{it.type.name}</span>;
      case "status":
        return <StatusText name={it.status.name} category={it.status.category} />;
      case "assignee":
        return (
          <span className="flex min-w-0 items-center gap-2">
            <AssigneeCell id={it.assignee_id} members={members} />
          </span>
        );
      case "due_date":
        return it.due_date ? <DueChip date={it.due_date} overdue={it.overdue} /> : null;
      case "created_at":
      case "updated_at": {
        const v = col === "created_at" ? it.created_at : it.updated_at;
        return <span className="text-xs text-zinc-500 dark:text-zinc-400" title={formatDateTime(v)}>{formatRelative(v)}</span>;
      }
    }
    const def = fields.get(fieldKey(col));
    const raw = it.fields[fieldKey(col)];
    // Yes/no columns: a check mark, like the "ok" of the Boards tables; no is blank.
    if (valueType(def) === "boolean" && typeof raw === "boolean") {
      // When it was ticked, from the audit log (ADR-0105).
      const ticked = raw && def ? tickedTitle(it, def.key, def.name) : undefined;
      return raw ? (
        <span className="flex justify-center">
          <span role="img" aria-label={ticked ?? t.yes} title={ticked ?? t.yes} className="inline-flex size-4 items-center justify-center rounded-full bg-emerald-600 text-2xs leading-none font-bold text-white dark:bg-emerald-500 dark:text-emerald-950">✓</span>
        </span>
      ) : (
        <span className="sr-only">{t.no}</span>
      );
    }
    const debt = debts && def?.key === debts.remaining ? debtOf(it, debts) : null;
    if (debt && beyondBalance(debt)) {
      // The balance stays the current month's, so the column adds up to the
      // plan on the first day; what is overdue stands beside it (ADR-0159).
      const money = (n: number) => withUnit(amountText(n, def), def);
      return (
        <DebtHint debt={debt} money={money} data-testid="cell-debt" className="flex min-w-0 flex-1 items-center justify-end gap-1 text-right tabular-nums">
          {/* A narrow column drops the months first, never a digit of the amount. */}
          <span className="flex gap-1 rounded bg-red-700 px-1 text-2xs font-medium text-white dark:bg-red-300 dark:text-red-950">
            <span className="whitespace-nowrap"><span className="sr-only">{tdb.late}: </span>{amountText(debt.total, def)}</span>
            <span className="min-w-0 overflow-hidden whitespace-nowrap">· {tdb.months(debt.months.length)}</span>
          </span>
          <span className="shrink-0">{formatFieldValue(def, raw, members)}</span>
        </DebtHint>
      );
    }
    const text = formatFieldValue(def, raw, members);
    // A choice with a colour shows as a tinted chip (ADR-0072).
    const color = def?.type === "select" && typeof raw === "string" ? def.options.choices?.find((ch) => ch.id === raw)?.color : undefined;
    if (color) {
      return (
        <span className="block min-w-0 flex-1 truncate" title={text}>
          <ChoiceChip color={color} text={text} />
        </span>
      );
    }
    // Tap to call where cells do not edit in place (touch, read-only); a link
    // inside the inline editor's button would be invalid and unclickable.
    const tel = !edit && isPhoneField(def) ? telHref(raw) : null;
    // URL and e-mail cells open the link; with inline editing, InlineCell
    // puts the link beside its pencil instead (a link inside its button
    // would not be clickable).
    const link = !edit ? cellHref(def, raw) : null;
    if (link) {
      const web = link.startsWith("http");
      return (
        <a href={link} target={web ? "_blank" : undefined} rel={web ? "noopener noreferrer" : undefined}
          className="block min-w-0 truncate text-brand-700 underline-offset-2 hover:underline dark:text-brand-300" title={link}>
          {text}
        </a>
      );
    }
    if (tel) {
      return (
        <a href={tel} className="block min-w-0 truncate text-brand-700 tabular-nums hover:underline dark:text-brand-300" title={text}>
          {phoneText(raw, text)}
        </a>
      );
    }
    const expr = isFormula(def) ? def?.options.formula?.expression : undefined;
    const band = bandOf(def, raw);
    if (band) {
      return (
        <span className="block min-w-0 flex-1 truncate text-right" title={expr !== undefined ? `${text}\n${tf.title(expr)}` : text} data-formula="">
          <BandChip band={band} text={text} />
        </span>
      );
    }
    return (
      <span
        className={cn("block min-w-0 flex-1 truncate", numeric(col) && "text-right tabular-nums", expr !== undefined && "text-zinc-700 dark:text-zinc-300")}
        title={expr !== undefined ? `${text}\n${tf.title(expr)}` : text}
        data-formula={expr !== undefined ? "" : undefined}
      >
        {isPhoneField(def) ? phoneText(raw, text) : text}
      </span>
    );
  };

  /** What a touch cell edits: nothing while its value is a link to follow. */
  const touchKind = (it: Item, col: string) => {
    const base = baseOf(col);
    const kind = touchEdit && lockedKind(it, inlineKind(base, fields));
    if (!kind) return null;
    if (!isFieldColumn(base)) return kind;
    const def = fields.get(fieldKey(base));
    const raw = it.fields[fieldKey(base)];
    return cellHref(def, raw) !== null || (isPhoneField(def) && telHref(raw) !== null) ? null : kind;
  };
  const sheetAt = sheet ? items.findIndex((it) => it.number === sheet.n) : -1;
  const sheetItem = items[sheetAt];
  const sheetKind = sheet && sheetItem ? lockedKind(sheetItem, inlineKind(baseOf(sheet.col), fields)) : null;
  const nextRow = sheet && sheetAt >= 0 ? items.slice(sheetAt + 1).find((it) => overlay?.(it, sheet.col) === undefined && touchKind(it, sheet.col) !== null) : undefined;

  // ↑/↓ on a row's title moves to the row above/below (UI audit): the list
  // is virtualized, so scroll the row in first, then focus its title.
  const moveFocus = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const at = (e.target as HTMLElement).dataset.row;
    if (at === undefined) return;
    e.preventDefault();
    const next = Number(at) + (e.key === "ArrowDown" ? 1 : -1);
    if (next < 0) return;
    if (next >= items.length) {
      if (hasMore && !loadingMore) loadMore();
      return;
    }
    virtualizer.scrollToIndex(next, { align: "auto" });
    const focus = (tries: number) => {
      const el = scrollRef.current?.querySelector<HTMLElement>(`[data-row="${String(next)}"]`);
      if (el) el.focus();
      else if (tries > 0) requestAnimationFrame(() => { focus(tries - 1); });
    };
    requestAnimationFrame(() => { focus(5); });
  };

  // Overdue rows: the title and the project's late fields fill with the band
  // colour (ADR-0061); the due column already shows a coloured chip. Items
  // due today glow green in the same cells and in the due column (ADR-0067).
  const lateCell = (it: Item, c: string, node: ReactNode): ReactNode => {
    const watch = isFieldColumn(c) ? renewals?.get(fieldKey(c)) : undefined;
    if (watch) {
      // A renewal date (ADR-0072) is marked by its own date, not the item's due date.
      const mark = renewalMark(it, fieldKey(c), watch);
      const wrap = "-mx-1 flex min-w-0 flex-1 items-center self-stretch rounded px-1";
      if (mark === "today") return <span data-due-today className={cn(wrap, DUE_TODAY_CELL)}>{node}</span>;
      if (mark) return <span data-late={mark} className={cn(wrap, LATE_CELL[mark])}>{node}</span>;
      return node;
    }
    const marked = c === "title" || (isFieldColumn(c) && lateFields?.has(fieldKey(c)) === true);
    if (!marked && c !== "due_date") return node;
    const wrap = "-mx-1 flex min-w-0 flex-1 items-center self-stretch rounded px-1";
    if (isDueToday(it)) return <span data-due-today className={cn(wrap, DUE_TODAY_CELL)}>{node}</span>;
    const level = marked ? itemLateLevel(it) : 0;
    if (!level) return node;
    return <span data-late={level} className={cn(wrap, LATE_CELL[level])}>{node}</span>;
  };

  // The Status column filters like a choice field: one choice per status.
  // One choice per status name (its first id stands for all of them): item
  // types have their own workflows, so a name can mean several statuses.
  const statusNameGroups = statusGroups(statuses ?? []);
  const statusDef: FieldDefinition | undefined = statusNameGroups.length > 0
    ? { id: "status", key: "__status", name: t.status, type: "select", archived: false, options: { choices: statusNameGroups.map((g) => ({ id: g.ids[0] ?? "", label: g.name })) } }
    : undefined;

  return (
    <div ref={scrollRef} className={cn("h-full scroll-pb-10 overflow-auto", hasGroups ? "scroll-pt-[4.25rem]" : "scroll-pt-10")} role="table" aria-rowcount={items.length} onKeyDown={moveFocus}>
      {hasGroups && (
        <div role="row" style={grid} className={cn(ROW, "sticky top-0 z-[2] h-7 pointer-coarse:h-11 bg-brand-50 text-xs font-semibold text-zinc-700 dark:bg-zinc-900 dark:text-zinc-200")}>
          {columns.map((c, i) => {
            const g = groupOf(c);
            if (g && !groupStart(i)) return null;
            if (!g) return <span key={c} role="columnheader" aria-hidden style={pin(i, STICKY_LEFT_HEAD).style} className={cn("self-stretch", pin(i, STICKY_LEFT_HEAD).className)} />;
            let span = 1;
            while (groupOf(columns[i + span] ?? "")?.key === g.key) span++;
            return (
              <span key={c} role="columnheader" aria-colspan={span} style={{ gridColumn: `span ${String(span)}` }}
                className={cn("-mx-[3px] flex items-center self-stretch border-b-2 px-[3px]", g.tint ? "border-violet-300 bg-violet-100 dark:border-violet-700 dark:bg-violet-950/60" : "border-brand-300 dark:border-brand-700", GROUP_EDGE)}>
                <button type="button" aria-expanded={g.open} onClick={() => { alias.onToggle(g.key); }}
                  title={g.open ? tlg.closeYear(g.label) : tlg.openYear(g.label)}
                  className="flex min-w-0 items-center gap-1 rounded px-1 hover:bg-white/70 focus-visible:outline-2 focus-visible:outline-brand-500 pointer-coarse:min-h-11 dark:hover:bg-zinc-800">
                  <span aria-hidden className="w-3 shrink-0 text-center">{g.open ? "▾" : "▸"}</span>
                  <span className={cn(g.open ? "truncate" : "sr-only")}>{g.label}</span>
                </button>
                {alias.onAdd && !columns.slice(i + span).some((x) => groupOf(x) !== undefined) && (
                  <button type="button" onClick={alias.onAdd} title={alias.addLabel} aria-label={alias.addLabel}
                    className="ml-auto flex shrink-0 items-center gap-0.5 rounded px-1.5 font-medium text-brand-700 hover:bg-white/70 focus-visible:outline-2 focus-visible:outline-brand-500 pointer-coarse:min-h-11 dark:text-brand-300 dark:hover:bg-zinc-800">
                    <span aria-hidden>+</span>
                    {g.open && <span>{tlg.yearShort}</span>}
                  </button>
                )}
              </span>
            );
          })}
        </div>
      )}
      <div role="row" style={grid} className={cn(ROW, "sticky z-[2] h-10 border-b border-zinc-400 bg-brand-50 text-2xs font-semibold text-zinc-600 dark:border-zinc-700 dark:bg-zinc-900 dark:text-zinc-300", hasGroups ? "top-7 pointer-coarse:top-11" : "top-0")}>
        {columns.map((c, i) => {
          const grp = groupOf(c);
          if (grp && !grp.open) {
            return (
              <span key={c} role="columnheader" aria-label={grp.label}
                className={cn("-mx-[3px] flex items-center justify-center self-stretch px-[3px] text-zinc-500 tabular-nums dark:text-zinc-400", grp.tint && "bg-violet-50 dark:bg-violet-950/40", GROUP_EDGE)}>
                {grp.key}
              </span>
            );
          }
          const def = isFieldColumn(c) ? fields.get(fieldKey(c)) : undefined;
          const menu = def && onFilter && (filterKind(def) || (onSort && isSortable(def))) ? def : undefined;
          // The label clamps inside its own span; the header cell stays
          // overflow-visible so its resize handle and column line are whole
          // (UI audit), and a filter button sits beside the label, not under it.
          const pinned = Boolean(pin(i, STICKY_LEFT_HEAD).className);
          const clamp = cn(pinned ? "truncate" : "line-clamp-2 leading-tight [overflow-wrap:break-word]", numeric(c) && "text-right", isBoolCol(c) && "text-center");
          return (
          <span key={c} role="columnheader" aria-label={grp ? fullHeader(c) : undefined} title={fullHeader(c)} style={pin(i, STICKY_LEFT_HEAD).style}
            data-column={c}
            draggable={movable(c) || undefined}
            onDragStart={movable(c) ? (e) => {
              // A drag that starts on the resize handle or a menu is theirs.
              if ((e.target as HTMLElement).closest("button, input, [data-resizer]")) { e.preventDefault(); return; }
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("text/plain", c);
              setDragCol(c);
            } : undefined}
            onDragEnd={dragCol ? endDrag : undefined}
            onDragOver={dragCol && movable(c) ? (e) => {
              e.preventDefault();
              const r = e.currentTarget.getBoundingClientRect();
              setDropAt({ col: c, after: e.clientX > r.left + r.width / 2 });
            } : undefined}
            onDrop={dragCol && movable(c) ? (e) => {
              e.preventDefault();
              if (dropAt && dragCol !== dropAt.col) onReorder?.(dragCol, dropAt.col, dropAt.after);
              endDrag();
            } : undefined}
            className={cn("flex items-center gap-1", pin(i, STICKY_LEFT_HEAD).className, grp ? groupCell(groupStart(i), grp.tint) : line(i), i === 0 && select && "gap-2",
              movable(c) && "cursor-grab active:cursor-grabbing", dragCol === c && "opacity-50",
              dropAt?.col === c && dragCol !== c && (dropAt.after ? "shadow-[inset_-3px_0_0_var(--color-brand-500)]" : "shadow-[inset_3px_0_0_var(--color-brand-500)]"))}>
            {i === 0 && select && (
              <label className={PICK}><input
                type="checkbox"
                aria-label={tc.selectAll}
                className="size-4 accent-brand-600"
                checked={select.state === "all"}
                ref={(el) => { if (el) el.indeterminate = select.state === "some"; }}
                onChange={select.toggleAll}
              /></label>
            )}
            {formulaDef(c) && <span className="mr-1 font-serif italic" title={`${tf.readOnly}\n${tf.title(formulaDef(c)?.options.formula?.expression ?? "")}`}>ƒ</span>}
            {c === "status" && statusDef && onStatusFilter ? (
              <>
                <span className={cn("min-w-0 flex-1", clamp)}>{header(c)}</span>
                <ColumnMenu
                  def={statusDef}
                  label={header(c)}
                  value={choicesValue(pickedGroups(statusNameGroups, statusFilter ?? []).map((g) => g.ids[0] ?? ""))}
                  onFilter={(v) => {
                    const picked = new Set(pickedChoices(v));
                    onStatusFilter(groupIds(statusNameGroups.filter((g) => picked.has(g.ids[0] ?? ""))));
                  }}
                />
              </>
            ) : menu && onFilter ? (
              <>
                <span className={cn("min-w-0 flex-1", clamp)}>{header(c)}</span>
                <ColumnMenu
                  def={menu}
                  label={header(c)}
                  value={filters?.[menu.key]}
                  onFilter={(v) => { onFilter(menu.key, v); }}
                  sort={sort}
                  onSort={onSort && isSortable(menu) ? onSort : undefined}
                />
              </>
            ) : (
              <span className={cn("min-w-0 flex-1", clamp)}>{c === "title" && keyInTitle ? `${columnHeader("key", fields)} / ${header(c)}` : header(c)}</span>
            )}
            {resizable && i > 0 && (
              <ColumnResizer label={fullHeader(c)} width={colWidths[i] ?? MIN_WIDTH} onChange={(w) => { setWidth(c, w); }} />
            )}
          </span>
          );
        })}
      </div>
      <div style={{ height: virtualizer.getTotalSize(), position: "relative", minWidth: grid.minWidth }}>
        {rows.map((row) => {
          const it = items[row.index];
          const signal = it ? rowSignal(it) : null;
          return (
            <div
              key={row.key}
              role="row"
              style={{ position: "absolute", top: 0, left: 0, right: 0, height: row.size, transform: `translateY(${String(row.start)}px)` }}
            >
              {/* The row's most urgent signal on its left edge; sticky, so it stays while the row scrolls sideways. */}
              {signal && (
                <span aria-hidden className="pointer-events-none sticky left-0 z-[3] block size-0">
                  <span className={cn("absolute top-0 left-0 w-[3px]", ROW_STRIPE[signal])} style={{ height: row.size }} />
                </span>
              )}
              {it && plainRows ? (
                // Touch and compact rows: the cells stay cells (a button's
                // children are presentational, which flattened the table into
                // one long name). The title is the keyboard's button; a tap
                // anywhere else on the row opens the item too.
                <div
                  style={grid}
                  {...hold(it.number)}
                  onClick={(e) => {
                    if (picking) {
                      e.preventDefault(); // a link in the row: this tap only ticks
                      selection.toggle(it.number);
                    } else if (!(e.target as HTMLElement).closest("button, a")) onOpen(it.number);
                  }}
                  data-selected={(picking && selection.selected.has(it.number)) || undefined}
                  className={cn(ROW, rowText, "group h-full w-full cursor-pointer border-b border-zinc-300 text-left tabular-nums hover:bg-brand-50/80 dark:border-zinc-700 dark:hover:bg-zinc-800/60",
                    selection?.start && "select-none [-webkit-touch-callout:none]",
                    picking && selection.selected.has(it.number) && "bg-brand-100 dark:bg-brand-950")}
                >
                  {columns.map((c, i) => groupOf(c)?.open === false ? (
                    <span key={c} role="cell" className={cn(groupOf(c)?.tint && GROUP_TINT, GROUP_EDGE)} />
                  ) : (
                    <span key={c} role="cell" style={pin(i).style} className={cn("min-w-0", pin(i).className, groupOf(c) ? groupCell(groupStart(i), tintOf(c)) : line(i))}>
                      {c === "title" && picking ? (
                        // The row takes the tap; this is the keyboard's and the screen reader's way in.
                        <button type="button" role="checkbox" aria-checked={selection.selected.has(it.number)} aria-label={tc.select(it.key)} className="flex min-w-0 flex-1 items-center gap-2 self-stretch text-left">
                          <PickMark on={selection.selected.has(it.number)} />
                          <span className="min-w-0 flex-1">{lateCell(it, c, cell(it, c))}</span>
                        </button>
                      ) : c === "title" ? (
                        <button type="button" data-row={row.index} className="flex min-w-0 max-w-full flex-1 self-stretch text-left" onClick={() => { onOpen(it.number); }}>
                          {lateCell(it, c, cell(it, c))}
                        </button>
                      ) : (
                        overlay?.(it, c) ?? (touchKind(it, c) ? (
                          // The whole cell is the target, up to its column lines.
                          <button type="button" onClick={() => { setSheet({ n: it.number, col: c }); }}
                            className="-mx-[3px] flex min-h-11 w-[calc(100%+6px)] min-w-0 items-center self-stretch px-[3px] text-left focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none focus-visible:ring-inset">
                            {lateCell(it, baseOf(c), cell(it, baseOf(c)))}
                            <span className="sr-only">, {tc.edit(fullHeader(c), it.key)}</span>
                          </button>
                        ) : lateCell(it, baseOf(c), cell(it, baseOf(c))))
                      )}
                    </span>
                  ))}
                </div>
              ) : it ? (
                // Desktop: the title opens the item (a button, so the
                // keyboard reaches it), editable cells edit in place, and a
                // click anywhere else on the row opens the item as well.
                <div
                  style={grid}
                  onClick={(e) => {
                    if (!(e.target as HTMLElement).closest("button, input, select, textarea, a, label")) onOpen(it.number);
                  }}
                  data-selected={select?.selected.has(it.number) || undefined}
                  className={cn(
                    ROW,
                    rowText,
                    "group h-full w-full cursor-pointer border-b border-zinc-300 text-left tabular-nums hover:bg-brand-50/80 dark:border-zinc-700 dark:hover:bg-zinc-800/60",
                    select?.selected.has(it.number) && "bg-brand-50/70 dark:bg-brand-950/30",
                  )}
                >
                  {columns.map((c, i) => {
                    if (groupOf(c)?.open === false) return <span key={c} role="cell" className={cn(tintOf(c) && GROUP_TINT, GROUP_EDGE)} />;
                    const over = c === "title" ? undefined : overlay?.(it, c);
                    const kind = edit && over === undefined ? lockedKind(it, inlineKind(baseOf(c), fields)) : null;
                    return (
                      <span key={c} role="cell" style={pin(i).style} className={cn("min-w-0", pin(i).className, groupOf(c) ? groupCell(groupStart(i), tintOf(c)) : line(i), i === 0 && select && "flex items-center gap-2")}>
                        {i === 0 && select && (
                          <label className={PICK}><input
                            type="checkbox"
                            aria-label={tc.select(it.key)}
                            className="size-4 shrink-0 accent-brand-600"
                            checked={select.selected.has(it.number)}
                            onChange={() => { select.toggle(it.number); }}
                          /></label>
                        )}
                        {c === "title" ? (
                          <button type="button" data-row={row.index} className="flex w-full min-w-0 flex-1 text-left hover:underline" onClick={() => { onOpen(it.number); }}>
                            {lateCell(it, c, cell(it, c))}
                          </button>
                        ) : over !== undefined ? (
                          over
                        ) : kind && edit ? (
                          <InlineCell item={it} col={baseOf(c)} kind={kind} label={fullHeader(c)} edit={edit} fields={fields}
                            href={isFieldColumn(baseOf(c)) ? cellHref(fields.get(fieldKey(baseOf(c))), it.fields[fieldKey(baseOf(c))]) : null}>
                            {lateCell(it, baseOf(c), cell(it, baseOf(c)))}
                          </InlineCell>
                        ) : (
                          lateCell(it, baseOf(c), cell(it, baseOf(c)))
                        )}
                      </span>
                    );
                  })}
                </div>
              ) : (
                <div className="px-4 py-3 text-sm text-zinc-500 dark:text-zinc-400">{t.loadingMore}</div>
              )}
            </div>
          );
        })}
      </div>
      {footer && !hasMore && (
        <div role="row" className="border-b border-zinc-200 dark:border-zinc-800" style={{ minWidth: grid.minWidth }}>
          <div role="cell">{footer}</div>
        </div>
      )}
      {(hasSums || count !== undefined) && (
        <div
          role="row"
          aria-label={tv.total}
          style={grid}
          className={cn(ROW, "sticky bottom-0 z-[2] h-8 border-t border-zinc-300 bg-zinc-200 text-[0.8125rem] font-semibold dark:border-zinc-700 dark:bg-zinc-900")}
        >
          {columns.map((c, i) => {
            const s = numeric(c) ? sums?.[fieldKey(c)] : undefined;
            // Money: one total per currency, never added together (ADR-0044).
            const money = isMoneyCol(c) && s ? formatMoneyTotals(s.currencies ?? []) : undefined;
            return (
              <span
                key={c}
                role="cell"
                style={pin(i, STICKY_LEFT_TOTAL).style}
                className={cn("truncate", numeric(c) && "text-right tabular-nums", pin(i, STICKY_LEFT_TOTAL).className, line(i))}
                title={s ? (money !== undefined ? `${tm.totalsLabel(money)}\n${tm.noFx}\n${tv.totalHint(s.count)}` : tv.totalHint(s.count)) : undefined}
                data-money-total={money !== undefined ? "" : undefined}
              >
                {numeric(c) ? (s ? (money ?? withUnit(amountText(s.sum ?? "0", fields.get(fieldKey(c))), fields.get(fieldKey(c)))) : "…") : i === labelAt ? (count !== undefined ? tv.totalCount(count) : tv.total) : ""}
              </span>
            );
          })}
        </div>
      )}
      {sheet && sheetItem && sheetKind && inline && (
        <CellSheet key={`${String(sheet.n)} ${sheet.col}`} item={sheetItem} col={baseOf(sheet.col)} kind={sheetKind} label={fullHeader(sheet.col)} edit={inline} fields={fields}
          onClose={() => { setSheet(null); }}
          onNext={nextRow ? () => { setSheet({ n: nextRow.number, col: sheet.col }); } : undefined} />
      )}
    </div>
  );
}

function AssigneeCell({ id, members }: { id: string | null; members: Map<string, Member> }) {
  if (!id) return <span className="text-zinc-500 dark:text-zinc-400">{t.unassigned}</span>;
  const name = members.get(id)?.display_name ?? "…";
  return (
    <>
      <Avatar name={name} />
      <span className="truncate" title={name}>{name}</span>
    </>
  );
}

/**
 * Drag handle on a header's right edge: pointer drag, ←/→ by half a rem,
 * Home or a double click for the default width. A separator with a value,
 * so screen readers announce the width (WAI-ARIA window splitter pattern).
 */
function ColumnResizer({ label, width, onChange }: { label: string; width: number; onChange: (w: number | null) => void }) {
  const start = useRef<{ x: number; w: number } | null>(null);
  const remPx = () => Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  // From the width on screen: a flexible column (the title) is wider than
  // its nominal width, and a drag must start where its edge is.
  const shown = (el: HTMLElement) => {
    const px = el.parentElement?.getBoundingClientRect().width ?? 0;
    return px > 0 ? clampWidth(px / remPx()) : width;
  };
  return (
    <span
      data-resizer
      role="separator"
      aria-orientation="vertical"
      aria-label={tlg.resizeColumn(label)}
      aria-valuenow={width}
      aria-valuemin={MIN_WIDTH}
      aria-valuemax={MAX_WIDTH}
      tabIndex={0}
      className="absolute top-0 -right-[9px] z-[1] h-full w-3 cursor-col-resize touch-none outline-none select-none after:absolute after:inset-y-1.5 after:left-1/2 after:w-0.5 after:-translate-x-1/2 after:rounded-full hover:after:bg-brand-500 focus-visible:after:bg-brand-600 focus-visible:after:w-1"
      onPointerDown={(e) => {
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        start.current = { x: e.clientX, w: shown(e.currentTarget) };
      }}
      onPointerMove={(e) => {
        if (start.current) onChange(clampWidth(start.current.w + (e.clientX - start.current.x) / remPx()));
      }}
      onPointerUp={() => { start.current = null; }}
      onPointerCancel={() => { start.current = null; }}
      onDoubleClick={() => { onChange(null); }}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
          e.preventDefault();
          onChange(clampWidth(shown(e.currentTarget) + (e.key === "ArrowRight" ? 0.5 : -0.5)));
        } else if (e.key === "Home") {
          e.preventDefault();
          onChange(null);
        }
      }}
    />
  );
}
