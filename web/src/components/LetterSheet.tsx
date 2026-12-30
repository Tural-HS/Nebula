// A letter written on its sheet (ADR-0115): the letterhead as it prints —
// drawn from the server's PDF with pdf.js and cut around the text — with the
// letter's text editable in place. The text is stored as the item's
// description (letter Markdown); what is typed is what the export prints.
// Loaded lazily: pdf.js is only fetched by those who open a letter.
import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";

import { documentKeys, fetchLetterSheet, type LetterLayout, type LetterSheet as SheetData } from "../api/documents";
import type { Item } from "../api/types";
import { tdoc } from "../i18n-documents";
import { commandActive, insertText, runCommand, paragraphsAsP, type EditCommand } from "../lib/editing";
import {
  alignSelection, domToMarkdown, dropInlineSizes, keepingSizes, MAX_SIZE, MIN_SIZE, parseLetterMarkdown, renderBlocks, resizeSelection,
  selectionAlign, selectionSize, type Align,
} from "../lib/letterMarkdown";
import { findStretch, fontStack, measureSheet, pdfBytes, type SheetGeometry, type SheetText } from "../lib/letterSheet";
import { openPdf } from "../lib/pdf";

/** How sharp the page is drawn: device pixels per point at 1:1 on screen. */
const RENDER_SCALE = 2;
const SAVE_DELAY_MS = 1500;
/** A4, for the page without a letterhead. */
const A4 = { width: 595.3, height: 841.9 };

export type SaveState = "idle" | "dirty" | "saving" | "saved" | "failed";

interface Drawn {
  geometry: SheetGeometry;
  /** The page cut in three: above the text, from the text to the stretch,
   * from the stretch down (the footer). */
  slices: [HTMLCanvasElement, HTMLCanvasElement, HTMLCanvasElement];
  stretch: { start: number; end: number };
}

/** Draws the sheet's first page and cuts it; null when the markers are missing. */
async function drawSheet(data: SheetData): Promise<Drawn | null> {
  const task = await openPdf(pdfBytes(data.pdf));
  const doc = await task.promise;
  try {
    const page = await doc.getPage(1);
    const vp1 = page.getViewport({ scale: 1 });
    const content = await page.getTextContent();
    const texts: SheetText[] = [];
    for (const it of content.items) {
      if (!("str" in it)) continue;
      const [a = 0, b = 0, , , x = 0, y = 0] = it.transform as number[];
      texts.push({ str: it.str, x, y, size: Math.hypot(a, b) });
    }
    const geometry = measureSheet(texts, data.markers, vp1.width, vp1.height, data.layout);
    if (!geometry) return null;

    const vp = page.getViewport({ scale: RENDER_SCALE });
    const full = document.createElement("canvas");
    full.width = Math.ceil(vp.width);
    full.height = Math.ceil(vp.height);
    const ctx = full.getContext("2d", { willReadFrequently: true });
    if (!ctx) return null;
    await page.render({ canvas: full, canvasContext: ctx, viewport: vp, background: "#ffffff" }).promise;

    const px = (pt: number) => Math.round(pt * RENDER_SCALE);
    const top = px(geometry.top);
    const below = px(geometry.top + geometry.markerHeight);
    // The empty band between the signature block and the footer: the text
    // fills it before the page grows.
    const pixels = ctx.getImageData(0, 0, full.width, full.height).data;
    const blankRow = (row: number) => {
      for (let i = row * full.width * 4, end = i + full.width * 4; i < end; i += 4) {
        if ((pixels[i] ?? 255) < 245 || (pixels[i + 1] ?? 255) < 245 || (pixels[i + 2] ?? 255) < 245) return false;
      }
      return true;
    };
    const run = findStretch(blankRow, below, full.height, px(geometry.pitch * 2));
    // Keep a line's air on both sides of the band.
    const pad = px(geometry.pitch / 2);
    const stretch = run && run.end - run.start > 2 * pad
      ? { start: run.start + pad, end: run.end - pad }
      : { start: full.height, end: full.height };
    const slice = (from: number, to: number) => {
      const c = document.createElement("canvas");
      c.width = full.width;
      c.height = Math.max(1, to - from);
      c.getContext("2d")?.drawImage(full, 0, from, full.width, to - from, 0, 0, full.width, to - from);
      return c;
    };
    return {
      geometry,
      slices: [slice(0, top), slice(below, stretch.start), slice(stretch.end, full.height)],
      stretch: { start: stretch.start / RENDER_SCALE, end: stretch.end / RENDER_SCALE },
    };
  } finally {
    void task.destroy();
  }
}

/** The text area of a page without a letterhead: A4 with 2 cm margins. */
function plainGeometry(layout?: LetterLayout): SheetGeometry {
  const size = layout?.size_pt || 12;
  return {
    pageWidth: A4.width, pageHeight: A4.height, top: 85, markerHeight: 3 * size * 1.15 + 8,
    pitch: size * 1.15, gap: 8, size, left: 57, firstLine: 0, right: A4.width - 57, listLeft: 57 + 36,
    align: layout?.align ?? "justify", font: layout?.font ?? "",
  };
}

export default function LetterSheet({ ws, project, item, canEdit, pdf, onSave }: {
  ws: string; project: string; item: Item; canEdit: boolean; pdf: boolean;
  /** Saves the description; resolves false when it was refused. */
  onSave: (description: string | null) => Promise<boolean>;
}) {
  // The sheet changes with the letterhead's values (number, date, title),
  // not with the text.
  const sheetKey = JSON.stringify([item.title, item.fields, item.status.id]);
  const sheet = useQuery({
    queryKey: [...documentKeys.info(ws, project, item.number), "sheet", sheetKey],
    queryFn: async () => {
      const data = await fetchLetterSheet(ws, project, item.number);
      return { data, drawn: await drawSheet(data) };
    },
    enabled: pdf,
    staleTime: Infinity,
    gcTime: 10 * 60_000,
    retry: false,
  });

  const drawn = sheet.data?.drawn ?? null;
  const g = drawn?.geometry ?? plainGeometry(sheet.data?.data.layout);

  // Fit the page to the panel: CSS pixels per point.
  const frame = useRef<HTMLDivElement>(null);
  const [k, setK] = useState(1);
  useLayoutEffect(() => {
    const el = frame.current;
    if (!el) return;
    const fit = () => { setK(Math.min(96 / 72, el.clientWidth / g.pageWidth) || 1); };
    fit();
    const ro = new ResizeObserver(fit);
    ro.observe(el);
    return () => { ro.disconnect(); };
  }, [g.pageWidth]);

  const editor = useRef<HTMLDivElement>(null);
  const [editorHeight, setEditorHeight] = useState(0);
  useLayoutEffect(() => {
    const el = editor.current;
    if (!el) return;
    const measure = () => { setEditorHeight(el.offsetHeight); };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => { ro.disconnect(); };
  }, []);

  // The text: shown from the description, saved back as Markdown.
  const [state, setState] = useState<SaveState>("idle");
  const lastSaved = useRef(item.description ?? "");
  const dirty = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const focused = useRef(false);
  const saveRef = useRef(onSave);
  useEffect(() => { saveRef.current = onSave; }, [onSave]);

  // Fill the editor at first and whenever the description changes from
  // elsewhere while the person is not typing here.
  const shown = useRef<string | null>(null);
  useLayoutEffect(() => {
    const el = editor.current;
    const md = item.description ?? "";
    if (!el || shown.current === md || dirty.current || (focused.current && shown.current !== null)) return;
    renderBlocks(el, parseLetterMarkdown(md));
    shown.current = md;
    lastSaved.current = md;
  }, [item.description]);

  const typedSince = () => dirty.current;
  const flush = useCallback(async () => {
    if (timer.current) {
      clearTimeout(timer.current);
      timer.current = null;
    }
    const el = editor.current;
    if (!el || !dirty.current) return;
    const md = domToMarkdown(el);
    dirty.current = false;
    if (md === lastSaved.current) {
      setState("idle");
      return;
    }
    setState("saving");
    const ok = await saveRef.current(md === "" ? null : md);
    if (ok) {
      lastSaved.current = md;
      shown.current = md;
    }
    // A change typed meanwhile is saved by its own timer.
    if (!typedSince()) setState(ok ? "saved" : "failed");
  }, []);

  // Leaving the letter saves what was typed.
  useEffect(() => () => { void flush(); }, [flush]);

  const onInput = () => {
    if (editor.current) dropInlineSizes(editor.current);
    dirty.current = true;
    setState("dirty");
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { void flush(); }, SAVE_DELAY_MS);
  };

  // The toolbar's buttons light up for the selection's formatting.
  const [active, setActive] = useState<{ bold: boolean; italic: boolean; ol: boolean; ul: boolean; align: Align | null }>(
    { bold: false, italic: false, ol: false, ul: false, align: null });
  // A paragraph without its own alignment has the letterhead's (ADR-0137).
  const baseAlign = useRef<Align>(g.align);
  useEffect(() => { baseAlign.current = g.align; }, [g.align]);
  // The letterhead's own font size: what a paragraph without a mark has.
  const baseSize = Math.round(g.size);
  const [size, setSize] = useState<number | null>(null);
  useEffect(() => {
    const update = () => {
      const el = editor.current;
      const sel = document.getSelection();
      if (!el || !sel?.anchorNode || !el.contains(sel.anchorNode)) return;
      setActive({
        bold: commandActive("bold"), italic: commandActive("italic"),
        ol: commandActive("insertOrderedList"), ul: commandActive("insertUnorderedList"),
        align: selectionAlign(el, baseAlign.current),
      });
      setSize(selectionSize(el, baseSize));
    };
    document.addEventListener("selectionchange", update);
    return () => { document.removeEventListener("selectionchange", update); };
  }, [baseSize]);
  const shownSize = size ?? baseSize;

  const command = (name: EditCommand) => {
    const el = editor.current;
    if (!el) return;
    el.focus();
    if (name === "insertOrderedList" || name === "insertUnorderedList") keepingSizes(el, () => { runCommand(name); });
    else runCommand(name);
    onInput();
  };

  // Alignment is the paragraph's: every paragraph the selection touches
  // takes it, as in a word processor (ADR-0137).
  const align = (to: Align) => {
    const el = editor.current;
    if (!el) return;
    el.focus();
    if (!alignSelection(el, to)) return;
    setActive((a) => ({ ...a, align: to }));
    onInput();
  };

  // Font size: the selected paragraphs', or the whole letter's when no text
  // is selected (ADR-0156).
  const resize = (step: number) => {
    const el = editor.current;
    if (!el || !resizeSelection(el, step, baseSize)) return;
    setSize(selectionSize(el, baseSize));
    onInput();
  };

  // The page: what the markers took is the text area; the text fills the
  // band above the footer first, then the page grows.
  const stretch = drawn ? drawn.stretch.end - drawn.stretch.start : 0;
  const textPt = editorHeight / k;
  const spacer = Math.max(0, g.markerHeight + stretch - textPt);
  const overflow = drawn !== null && textPt > g.markerHeight + stretch + 0.5;

  const vars = {
    "--sheet-gap": `${g.gap * k}px`,
    "--sheet-indent": `${g.firstLine * k}px`,
    "--sheet-list": `${(g.listLeft - g.left) * k}px`,
    fontFamily: fontStack(g.font),
    fontSize: `${g.size * k}px`,
    // A ratio, so a paragraph of another size gets its own pitch, as Word's
    // proportional line spacing does.
    lineHeight: String(g.pitch / g.size),
    "--sheet-pt": `${k}px`,
    textAlign: g.align,
    paddingLeft: `${g.left * k}px`,
    paddingRight: `${Math.max(0, g.pageWidth - g.right) * k}px`,
    minHeight: `${g.pitch * k}px`,
    tabSize: `${36 * k}px`,
  } as CSSProperties;

  const status = { idle: "", dirty: tdoc.sheetUnsaved, saving: tdoc.sheetSaving, saved: tdoc.sheetSaved, failed: tdoc.sheetSaveFailed }[state];

  return (
    <div className="space-y-2">
      {canEdit && (
        <div role="toolbar" aria-label={tdoc.sheetToolbar} className="flex flex-wrap items-center gap-1">
          <ToolButton label={tdoc.sheetBold} pressed={active.bold} onClick={() => { command("bold"); }}><b>B</b></ToolButton>
          <ToolButton label={tdoc.sheetItalic} pressed={active.italic} onClick={() => { command("italic"); }}><i className="font-serif">I</i></ToolButton>
          <ToolButton label={tdoc.sheetNumbered} pressed={active.ol} onClick={() => { command("insertOrderedList"); }}>1.</ToolButton>
          <ToolButton label={tdoc.sheetBullets} pressed={active.ul} onClick={() => { command("insertUnorderedList"); }}>•</ToolButton>
          <span aria-hidden className="mx-1 h-5 w-px bg-zinc-200 dark:bg-zinc-700" />
          {ALIGN_BUTTONS.map(([to, label]) => (
            <ToolButton key={to} label={tdoc[label]} pressed={active.align === to} onClick={() => { align(to); }}><AlignIcon align={to} /></ToolButton>
          ))}
          <span aria-hidden className="mx-1 h-5 w-px bg-zinc-200 dark:bg-zinc-700" />
          <ToolButton label={tdoc.sheetSmaller} disabled={shownSize <= MIN_SIZE} onClick={() => { resize(-1); }}><span className="text-xs">A−</span></ToolButton>
          <output aria-label={tdoc.sheetSize} title={tdoc.sheetSize} className="min-w-6 text-center text-sm tabular-nums">{shownSize}</output>
          <ToolButton label={tdoc.sheetLarger} disabled={shownSize >= MAX_SIZE} onClick={() => { resize(1); }}><span className="text-base leading-none">A+</span></ToolButton>
          <span role="status" className={"ml-2 text-xs " + (state === "failed" ? "text-red-700 dark:text-red-300" : "text-zinc-500 dark:text-zinc-400")}>{status}</span>
        </div>
      )}
      {pdf && sheet.isPending && <p role="status" className="text-xs text-zinc-500 dark:text-zinc-400">{tdoc.sheetLoading}</p>}
      {pdf && (sheet.isError || (sheet.isSuccess && !drawn)) && (
        <p role="alert" className="text-xs text-amber-700 dark:text-amber-300">{tdoc.sheetFailed}</p>
      )}
      {overflow && <p role="status" className="text-xs text-amber-700 dark:text-amber-300">{tdoc.sheetOverflow}</p>}
      <div ref={frame} className="w-full overflow-hidden">
        <div
          data-testid="letter-sheet"
          className="relative mx-auto bg-white text-black shadow-md ring-1 ring-zinc-200 dark:ring-zinc-700"
          style={{ width: `${g.pageWidth * k}px`, minHeight: `${g.pageHeight * k}px` }}
        >
          {drawn ? <Slice canvas={drawn.slices[0]} /> : <div style={{ height: `${g.top * k}px` }} />}
          <div
            ref={editor}
            role="textbox"
            aria-multiline="true"
            aria-label={tdoc.sheetLabel}
            contentEditable={canEdit ? "true" : "false"}
            suppressContentEditableWarning
            spellCheck
            className="letter-sheet-text whitespace-pre-wrap break-words outline-none focus-visible:bg-sky-50/40"
            style={vars}
            onInput={onInput}
            onFocus={() => { focused.current = true; paragraphsAsP(); }}
            onBlur={() => { focused.current = false; void flush(); }}
            onPaste={(e) => {
              // Plain text only: no markup from other programs.
              e.preventDefault();
              const text = e.clipboardData.getData("text/plain");
              if (text) insertText(text);
            }}
            onDrop={(e) => { e.preventDefault(); }}
            onKeyDown={(e) => {
              // Ctrl/Cmd+B and +I through the same commands as the toolbar.
              if ((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === "b" || e.key === "i")) {
                e.preventDefault();
                command(e.key === "b" ? "bold" : "italic");
              }
            }}
          />
          {drawn && (
            <>
              <Slice canvas={drawn.slices[1]} />
              <div style={{ height: `${spacer * k}px` }} />
              <Slice canvas={drawn.slices[2]} />
              {overflow && (
                <div aria-hidden className="pointer-events-none absolute inset-x-0 border-t-2 border-dashed border-amber-500" style={{ top: `${drawn.stretch.end * k}px` }}>
                  <span className="absolute right-1 -top-5 rounded bg-amber-100 px-1 text-[10px] text-amber-900">{tdoc.sheetPageEnd}</span>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

const ALIGN_BUTTONS = [
  ["left", "sheetAlignLeft"], ["center", "sheetAlignCenter"], ["right", "sheetAlignRight"], ["justify", "sheetAlignJustify"],
] as const satisfies readonly (readonly [Align, keyof typeof tdoc])[];

/** Four lines set as the alignment sets text. */
function AlignIcon({ align }: { align: Align }) {
  const lines = [16, 10, 14, 8];
  return (
    <svg aria-hidden viewBox="0 0 16 16" className="mx-auto h-4 w-4" fill="none" stroke="currentColor" strokeWidth={1.5} strokeLinecap="round">
      {lines.map((w, i) => {
        const len = align === "justify" ? (i === lines.length - 1 ? 10 : 14) : w - 2;
        const x = align === "center" ? (16 - len) / 2 : align === "right" ? 15 - len : 1;
        const y = 2.5 + i * 3.7;
        return <line key={i} x1={x} y1={y} x2={x + len} y2={y} />;
      })}
    </svg>
  );
}

function ToolButton({ label, pressed, disabled, onClick, children }: { label: string; pressed?: boolean; disabled?: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      disabled={disabled}
      // Keep the selection in the text while clicking.
      onMouseDown={(e) => { e.preventDefault(); }}
      onClick={onClick}
      className={"min-w-8 rounded-md px-2 py-1 text-sm ring-1 ring-zinc-200 pointer-coarse:min-h-11 disabled:opacity-40 dark:ring-zinc-700 " +
        (pressed ? "bg-brand-100 text-brand-900 dark:bg-brand-900 dark:text-brand-100" : "hover:bg-zinc-50 dark:hover:bg-zinc-800")}
    >
      {children}
    </button>
  );
}

/** One cut of the page, drawn at RENDER_SCALE and shown at the page's width. */
function Slice({ canvas }: { canvas: HTMLCanvasElement }) {
  // A copy: the cached cut may be shown in two places at once.
  const show = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    const copy = document.createElement("canvas");
    copy.width = canvas.width;
    copy.height = canvas.height;
    copy.style.display = "block";
    copy.style.width = "100%";
    copy.style.height = "auto";
    copy.getContext("2d")?.drawImage(canvas, 0, 0);
    el.replaceChildren(copy);
  }, [canvas]);
  return <div ref={show} aria-hidden />;
}
