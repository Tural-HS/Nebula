// The geometry of a letter's sheet (ADR-0115). The server renders the
// letterhead with three markers where the text goes: two lines of one
// paragraph, then a second paragraph. Their places in the PDF say where the
// text starts, its line pitch, the gap between paragraphs, its left edge and
// first-line indent; the page is cut around them. Lengths are in points,
// measured down from the page's top edge.

import type { LetterLayout } from "../api/documents";

/** A text item of the PDF page: its string, the baseline's x and y (PDF
 * space, y up) and the font size. */
export interface SheetText {
  str: string;
  x: number;
  y: number;
  size: number;
}

export interface SheetGeometry {
  pageWidth: number;
  pageHeight: number;
  /** The top of the text's first line box. */
  top: number;
  /** The height the markers took: what the text area is cut out of. */
  markerHeight: number;
  pitch: number;
  /** Extra space between two paragraphs. */
  gap: number;
  size: number;
  left: number;
  firstLine: number;
  right: number;
  /** Where the list items' text starts (the server indents them 36 pt from
   * the page margin). */
  listLeft: number;
  align: LetterLayout["align"];
  font: string;
}

// Typical ascent and descent of the fonts letterheads use (Arial, Times New
// Roman, Calibri), as a fraction of the size: where the baseline sits in a
// line box of the measured pitch.
const ASCENT = 0.9;
const DESCENT = 0.21;

/** Finds the markers and measures the text area; null when they are missing. */
export function measureSheet(texts: SheetText[], markers: readonly [string, string, string], pageWidth: number, pageHeight: number,
  layout: LetterLayout): SheetGeometry | null {
  const find = (m: string) => texts.find((t) => t.str.trim() === m);
  const [a, b, c] = markers.map(find);
  if (!a || !b || !c) return null;
  // Down from the top edge.
  const ya = pageHeight - a.y;
  const yb = pageHeight - b.y;
  const yc = pageHeight - c.y;
  const pitch = yb - ya;
  if (!(pitch > 0) || !(yc > yb)) return null;
  const size = a.size || layout.size_pt || 12;
  const top = ya - (pitch - (ASCENT + DESCENT) * size) / 2 - ASCENT * size;
  const left = b.x;
  const right = layout.right_pt > left ? layout.right_pt : pageWidth - left;
  return {
    pageWidth, pageHeight, top,
    markerHeight: yc - ya + pitch,
    pitch, gap: Math.max(0, yc - yb - pitch), size, left,
    firstLine: a.x - b.x, right,
    listLeft: (layout.margin_left_pt || left) + 36,
    align: layout.align, font: layout.font,
  };
}

/** The longest run of blank rows in [from, to): the empty space between the
 * signature block and the footer, which the letter's text fills before the
 * page grows. Rows are in any unit; the result is in the same. */
export function findStretch(blank: (row: number) => boolean, from: number, to: number, minRun: number): { start: number; end: number } | null {
  let best: { start: number; end: number } | null = null;
  let run = -1;
  for (let r = from; r <= to; r++) {
    const isBlank = r < to && blank(r);
    if (isBlank && run < 0) run = r;
    if (!isBlank && run >= 0) {
      if (r - run >= minRun && (!best || r - run > best.end - best.start)) best = { start: run, end: r };
      run = -1;
    }
  }
  return best;
}

/** A CSS font stack for the letterhead's font, with its metric twins (the
 * converter prints Arial as Liberation Sans, Times as Liberation Serif). */
export function fontStack(font: string): string {
  const twins: Record<string, string[]> = {
    arial: ["Arial", "Liberation Sans", "Arimo", "Helvetica", "sans-serif"],
    "times new roman": ["Times New Roman", "Liberation Serif", "Tinos", "Times", "serif"],
    calibri: ["Calibri", "Carlito", "sans-serif"],
    cambria: ["Cambria", "Caladea", "serif"],
  };
  // Generic families bare; names quoted, without anything that could end the quote.
  const quoted = (f: string) => (f === "serif" || f === "sans-serif" ? f : `"${f.replace(/["\\;{}<>]/g, "")}"`);
  const list = twins[font.trim().toLowerCase()] ?? (font.trim() ? [font.trim(), "serif"] : ["Times New Roman", "Liberation Serif", "serif"]);
  return list.map(quoted).join(", ");
}

/** Decodes the sheet's base64 PDF. */
export function pdfBytes(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}
