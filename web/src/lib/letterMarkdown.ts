// A letter's text (ADR-0111, ADR-0115): the item's description in a small
// Markdown subset — paragraphs, line breaks, **bold**, *italic*, bullet and
// numbered lists, a lone "\" for an empty paragraph, and a block's alignment
// mark "{align=center} " (ADR-0137), which may hold its font size too:
// "{align=center size=14} ", "{size=14} " (ADR-0156). parseLetterMarkdown
// is the TypeScript twin of the server's doctemplate.ParseMarkdown (the cases
// in web/src/lib/letter-markdown-cases.json hold both to the same
// result), so the sheet shows what the export prints. The editor's DOM is
// built with createElement/textContent only and read back through a
// whitelist: no HTML is ever parsed or stored.

export type BlockKind = "p" | "bullet" | "numbered";

/** A paragraph's alignment (ADR-0137); unset keeps the letterhead's. */
export type Align = "left" | "center" | "right" | "justify";
export const ALIGNS: readonly Align[] = ["left", "center", "right", "justify"];

export interface Span {
  text: string;
  bold?: boolean;
  italic?: boolean;
}

export interface Block {
  kind: BlockKind;
  /** numbered: the item's number. */
  number?: number;
  align?: Align;
  /** The font size in points (ADR-0156); unset keeps the letterhead's. */
  size?: number;
  spans: Span[];
}

const bulletRe = /^ {0,3}[-*+][ \t]+(.*)$/;
const numberedRe = /^ {0,3}(\d{1,9})[.)][ \t]+(.*)$/;
const headingRe = /^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$/;
const ruleRe = /^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$/;
const fenceRe = /^ {0,3}(?:```|~~~)/;
const markRe = /^ {0,3}\{(?:align=(left|center|right|justify)(?: size=([89]|[12]\d|3[0-6]))?|size=([89]|[12]\d|3[0-6]))\}[ \t]*(.*)$/;

/** Takes a block's alignment and size mark off the start of its first line. */
function cutMark(line: string): { align?: Align; size?: number; rest: string } {
  const m = markRe.exec(line);
  if (!m) return { rest: line };
  const size = m[2] ?? m[3];
  return { align: m[1] as Align | undefined, size: size ? Number(size) : undefined, rest: m[4] ?? "" };
}

/** Go's strings.TrimSpace: Unicode white space. */
const isBlank = (s: string) => /^[\s\u0085]*$/u.test(s);

/** Turns letter Markdown into paragraphs, as the server does. */
export function parseLetterMarkdown(src: string): Block[] {
  src = src.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  interface Raw { kind: BlockKind; number: number; align?: Align; size?: number; heading: boolean; lines: string[] }
  const blocks: Raw[] = [];
  let open = false; // the last block takes continuation lines
  let next = 0; // the number the next item of a numbered list gets
  for (const line of src.split("\n")) {
    let m: RegExpExecArray | null;
    if (isBlank(line) || ruleRe.test(line) || fenceRe.test(line)) {
      open = false;
    } else if (line.trim() === "\\") {
      blocks.push({ kind: "p", number: 0, heading: false, lines: [] });
      open = false;
      next = 0;
    } else if (markRe.test(line)) {
      // A marked paragraph: the mark starts a new one; what follows it is
      // text, never a list item or a heading.
      const { align, size, rest } = cutMark(line);
      const empty = rest.trim() === "\\";
      blocks.push({ kind: "p", number: 0, align, size, heading: false, lines: empty ? [] : [unquote(rest)] });
      open = !empty;
      next = 0;
    } else if ((m = bulletRe.exec(line))) {
      const { align, size, rest } = cutMark(m[1] ?? "");
      blocks.push({ kind: "bullet", number: 0, align, size, heading: false, lines: [rest] });
      open = true;
      next = 0;
    } else if ((m = numberedRe.exec(line))) {
      const n = next === 0 ? Number(m[1]) : next;
      const { align, size, rest } = cutMark(m[2] ?? "");
      blocks.push({ kind: "numbered", number: n, align, size, heading: false, lines: [rest] });
      open = true;
      next = n + 1;
    } else if ((m = headingRe.exec(line))) {
      blocks.push({ kind: "p", number: 0, heading: true, lines: [m[1] ?? ""] });
      open = false;
      next = 0;
    } else if (open) {
      blocks[blocks.length - 1]?.lines.push(unquote(line));
    } else {
      blocks.push({ kind: "p", number: 0, heading: false, lines: [unquote(line)] });
      open = true;
      next = 0;
    }
  }
  return blocks.map((b) => {
    const spans = inline(b.lines.join("\n"));
    if (b.heading) for (const s of spans) s.bold = true;
    const out: Block = { kind: b.kind, spans };
    if (b.kind === "numbered") out.number = b.number;
    if (b.align) out.align = b.align;
    if (b.size) out.size = b.size;
    return out;
  });
}

function unquote(line: string): string {
  line = line.replace(/^[ \t]+/, "");
  if (line.startsWith(">")) line = line.slice(1).replace(/^[ \t]+/, "");
  return line;
}

const ESCAPABLE = "\\*_`[]()#+-.!>~{";
const ESCAPE_BASE = 0xf0000;
const escapedRe = /\\([\\*_`[\]()#+\-.!>~{])/g;
const imageRe = /!\[([^\]]*)\]\([^)]*\)/g;
const linkRe = /\[([^\]]*)\]\([^)]*\)/g;
const codeRe = /`+([^`]*)`+/g;
const wordRe = /[\p{L}\p{N}_]/u;

/** Splits text into spans by its emphasis, as the server's inline. */
function inline(s: string): Span[] {
  s = s.replace(escapedRe, (_, c: string) => String.fromCodePoint(ESCAPE_BASE + ESCAPABLE.indexOf(c)));
  s = s.replace(imageRe, "$1").replace(linkRe, "$1").replace(codeRe, "$1");
  const r = Array.from(s);
  interface Delim { pos: number; ch: string; size: number }
  const text: string[] = [];
  const marks: Delim[] = [];
  for (let i = 0; i < r.length; i++) {
    const c = r[i] ?? "";
    const cp = c.codePointAt(0) ?? 0;
    if (cp >= ESCAPE_BASE && cp < ESCAPE_BASE + ESCAPABLE.length) {
      text.push(ESCAPABLE[cp - ESCAPE_BASE] ?? "");
      continue;
    }
    if (c !== "*" && c !== "_") {
      text.push(c);
      continue;
    }
    let j = i;
    while (j < r.length && r[j] === c) j++;
    let n = j - i;
    if (c === "_" && i > 0 && j < r.length && wordRe.test(r[i - 1] ?? "") && wordRe.test(r[j] ?? "")) {
      text.push(...r.slice(i, j)); // snake_case
      i = j - 1;
      continue;
    }
    while (n > 0) {
      const size = n === 3 ? 1 : Math.min(n, 2); // *** = italic + bold, italic outside
      marks.push({ pos: text.length, ch: c, size });
      text.push("\0"); // the marker's place, dropped below
      n -= size;
    }
    i = j - 1;
  }
  // Pair openers with closers of the same character and size; an unpaired
  // one is shown as typed.
  const toggle = new Set<number>();
  for (let a = 0; a < marks.length; a++) {
    if (toggle.has(a)) continue;
    const ma = marks[a];
    if (!ma) continue;
    for (let b = a + 1; b < marks.length; b++) {
      const mb = marks[b];
      if (!mb || toggle.has(b) || mb.ch !== ma.ch || mb.size !== ma.size || mb.pos === ma.pos + 1) continue;
      toggle.add(a).add(b);
      break;
    }
  }
  const out: Span[] = [];
  let bold = false;
  let italic = false;
  let buf = "";
  const flush = () => {
    if (buf === "") return;
    const span: Span = { text: buf };
    if (bold) span.bold = true;
    if (italic) span.italic = true;
    out.push(span);
    buf = "";
  };
  let m = 0;
  text.forEach((c, i) => {
    const d = marks[m];
    if (d && d.pos === i) {
      if (toggle.has(m)) {
        flush();
        if (d.size === 2) bold = !bold;
        else italic = !italic;
      } else {
        buf += d.ch.repeat(d.size);
      }
      m++;
      return;
    }
    buf += c;
  });
  flush();
  return out;
}

// ---------------------------------------------------------------------------
// Blocks → Markdown
// ---------------------------------------------------------------------------

/** Characters that are Markdown anywhere in a line. */
const escapeInline = (s: string) => s.replace(/[\\*_`[\]]/g, "\\$&");

/** Escapes what would make a line a list item, heading, quote, fence or
 * alignment mark. */
function escapeLineStart(line: string): string {
  const m = /^(\d{1,9})([.)])/.exec(line);
  if (m) return `${m[1] ?? ""}\\${line.slice((m[1] ?? "").length)}`;
  return /^[-+#>~{]/.test(line) ? `\\${line}` : line;
}

/** Normalizes spans: drops empty ones, merges neighbours alike, keeps
 * emphasis off white space only (it would read as a rule: "** **"). */
export function normalizeSpans(spans: Span[]): Span[] {
  const out: Span[] = [];
  for (const s of spans) {
    if (s.text === "") continue;
    const plain = s.text.trim() === "";
    const span: Span = { text: s.text };
    if (s.bold && !plain) span.bold = true;
    if (s.italic && !plain) span.italic = true;
    const last = out[out.length - 1];
    if (last && Boolean(last.bold) === Boolean(span.bold) && Boolean(last.italic) === Boolean(span.italic)) {
      last.text += span.text;
    } else {
      out.push(span);
    }
  }
  return out;
}

/** One block's text: emphasis as toggles (** for bold, * for italic), so
 * the server pairs each mark with the next of its kind. A line's leading
 * white space is dropped (the server would drop it too). */
function blockText(spans: Span[]): string {
  let out = "";
  let bold = false;
  let italic = false;
  let lineStart = true;
  const toggles = (b: boolean, i: boolean) => {
    let t = "";
    if (bold !== b) t += "**";
    if (italic !== i) t += "*";
    bold = b;
    italic = i;
    return t;
  };
  for (const s of normalizeSpans(spans)) {
    const lines = s.text.replace(/\u00a0/g, " ").split("\n");
    lines.forEach((raw, li) => {
      if (li > 0) {
        out += toggles(false, false) + "\n";
        lineStart = true;
      }
      let line = raw;
      if (lineStart) line = line.replace(/^[ \t]+/, "");
      if (line === "") return;
      const body = escapeInline(line);
      out += toggles(Boolean(s.bold), Boolean(s.italic)) + (lineStart ? escapeLineStart(body) : body);
      lineStart = false;
    });
  }
  return out + toggles(false, false);
}

/** Writes paragraphs as letter Markdown; parseLetterMarkdown reads them back. */
export function blocksToMarkdown(blocks: Block[]): string {
  const parts: string[] = [];
  let prev: BlockKind | null = null;
  let number = 0;
  const content = blocks.some((b) => b.spans.some((s) => s.text.trim() !== ""));
  if (!content) return "";
  for (const b of blocks) {
    const text = blockText(b.spans);
    const marks = [b.align && `align=${b.align}`, b.size && `size=${b.size}`].filter(Boolean).join(" ");
    const mark = marks === "" ? "" : `{${marks}}`;
    let md: string;
    if (b.kind === "p") {
      md = text === "" ? `${mark}\\` : mark === "" ? text : `${mark} ${text}`;
    } else {
      let lead = "-";
      if (b.kind === "numbered") {
        number = prev === "numbered" ? number + 1 : (b.number ?? 1);
        lead = `${number}.`;
      }
      md = `${lead} ${mark === "" ? "" : `${mark} `}${text}`;
    }
    // List items of one list on consecutive lines; a blank line otherwise.
    if (parts.length > 0) parts.push(prev === b.kind && b.kind !== "p" ? "\n" : "\n\n");
    parts.push(md);
    prev = b.kind;
  }
  return parts.join("");
}

// ---------------------------------------------------------------------------
// Blocks ↔ the editor's DOM
// ---------------------------------------------------------------------------

/** Fills root with the blocks: p, ul/ol of li; strong, em, br. */
export function renderBlocks(root: HTMLElement, blocks: Block[]): void {
  const doc = root.ownerDocument;
  root.replaceChildren();
  if (blocks.length === 0) blocks = [{ kind: "p", spans: [] }];
  let list = null as HTMLElement | null;
  for (const b of blocks) {
    let target: HTMLElement;
    if (b.kind === "p") {
      list = null;
      target = doc.createElement("p");
      root.append(target);
    } else {
      const tag = b.kind === "bullet" ? "UL" : "OL";
      if (list?.tagName !== tag) {
        list = doc.createElement(tag.toLowerCase());
        if (b.kind === "numbered" && b.number !== undefined && b.number !== 1) list.setAttribute("start", String(b.number));
        root.append(list);
      }
      target = doc.createElement("li");
      list.append(target);
    }
    // Through the CSSOM, not a style attribute: the CSP allows no inline
    // style markup.
    if (b.align) target.style.textAlign = b.align;
    if (b.size) setSize(target, b.size);
    for (const s of b.spans) {
      let parent: HTMLElement = target;
      if (s.bold) {
        const el = doc.createElement("strong");
        parent.append(el);
        parent = el;
      }
      if (s.italic) {
        const el = doc.createElement("em");
        parent.append(el);
        parent = el;
      }
      s.text.split("\n").forEach((piece, i) => {
        if (i > 0) parent.append(doc.createElement("br"));
        if (piece !== "") parent.append(doc.createTextNode(piece));
      });
    }
    // An empty paragraph needs a line box to be seen and typed in.
    if (target.childNodes.length === 0 || target.lastChild?.nodeName === "BR") target.append(doc.createElement("br"));
  }
}

const BLOCK_TAGS = new Set(["P", "DIV", "H1", "H2", "H3", "H4", "H5", "H6", "BLOCKQUOTE", "PRE", "SECTION", "ARTICLE", "HEADER", "FOOTER", "TABLE", "TR"]);
const SKIP_TAGS = new Set(["SCRIPT", "STYLE", "TEMPLATE", "NOSCRIPT", "IFRAME", "OBJECT", "SVG", "IMG", "VIDEO", "AUDIO", "CANVAS", "INPUT", "TEXTAREA", "SELECT", "BUTTON"]);

interface Style { bold: boolean; italic: boolean }

/** An element's own alignment: its text-align or, from older markup, its
 * align attribute. */
function ownAlign(el: Element): Align | undefined {
  const raw = ((el as Partial<HTMLElement>).style?.textAlign || el.getAttribute("align") || "").toLowerCase();
  switch (raw) {
    case "left": case "start": return "left";
    case "center": case "-webkit-center": case "middle": return "center";
    case "right": case "end": return "right";
    case "justify": return "justify";
    default: return undefined;
  }
}

/** The alignment el's text has in the editor, as CSS inherits it: the
 * nearest one set on el or an element between it and root. Unset is the
 * letterhead's. */
export function alignWithin(root: Element, el: Element): Align | undefined {
  for (let at: Element | null = el; at && at !== root; at = at.parentElement) {
    const a = ownAlign(at);
    if (a) return a;
  }
  return undefined;
}

/** The font size, in points, set on el or an element between it and root
 * (ADR-0156). Unset is the letterhead's. */
export function sizeWithin(root: Element, el: Element): number | undefined {
  for (let at: Element | null = el; at && at !== root; at = at.parentElement) {
    const n = Number(at.getAttribute("data-size"));
    if (n >= MIN_SIZE && n <= MAX_SIZE) return n;
  }
  return undefined;
}

/** Sets a paragraph's font size: the attribute is what is read back, the
 * style scales with the page (--sheet-pt is a point on screen). */
function setSize(el: HTMLElement, size: number | undefined): void {
  if (size === undefined) {
    el.removeAttribute("data-size");
    el.style.removeProperty("font-size");
    return;
  }
  el.setAttribute("data-size", String(size));
  el.style.setProperty("font-size", `calc(var(--sheet-pt, 1pt) * ${size})`);
}

function styleOf(el: Element, inherited: Style): Style {
  let { bold, italic } = inherited;
  const tag = el.tagName;
  if (tag === "B" || tag === "STRONG") bold = true;
  if (tag === "I" || tag === "EM") italic = true;
  const style = (el as Partial<HTMLElement>).style;
  if (style) {
    const w = style.fontWeight;
    if (w === "bold" || w === "bolder" || Number(w) >= 600) bold = true;
    else if (w === "normal" || w === "lighter" || (w !== "" && Number(w) < 600)) bold = false;
    const st = style.fontStyle;
    if (st === "italic" || st === "oblique") italic = true;
    else if (st === "normal") italic = false;
  }
  return { bold, italic };
}

/** Reads the editor's DOM back as blocks, through a whitelist: anything not
 * a paragraph, list, line break, bold or italic contributes only its text. */
export function blocksFromDOM(root: HTMLElement): Block[] {
  const blocks: Block[] = [];
  let cur = null as Block | null;
  // The element a new block starts in: its alignment is the block's.
  let ctx: Element = root;
  const within = (el: Element, walk: () => void) => {
    const saved = ctx;
    ctx = el;
    walk();
    ctx = saved;
  };
  const begin = (kind: BlockKind, number?: number) => {
    cur = { kind, spans: [] };
    if (number !== undefined) cur.number = number;
    const align = alignWithin(root, ctx);
    if (align) cur.align = align;
    const size = sizeWithin(root, ctx);
    if (size) cur.size = size;
    blocks.push(cur);
    return cur;
  };
  const end = () => { cur = null; };
  const add = (text: string, st: Style) => {
    const b: Block = cur ?? begin("p");
    b.spans.push({ text, bold: st.bold, italic: st.italic });
  };

  const walkInline = (node: Node, st: Style, inItem: boolean) => {
    if (node.nodeType === 3) {
      // A text node in a pre-wrap editor may hold its own line breaks.
      add((node.nodeValue ?? "").replace(/\u00a0/g, " ").replace(/\r\n?/g, "\n"), st);
      return;
    }
    if (node.nodeType !== 1) return;
    const el = node as Element;
    const tag = el.tagName;
    if (SKIP_TAGS.has(tag)) return;
    if (tag === "BR") {
      add("\n", st);
      return;
    }
    if (tag === "UL" || tag === "OL") {
      walkList(el);
      return;
    }
    if (BLOCK_TAGS.has(tag) || tag === "LI") {
      // A block inside a paragraph or a list item: a new paragraph, or a
      // line of the same item.
      if (inItem && cur) {
        const b: Block = cur;
        if (b.spans.length > 0) add("\n", st);
        el.childNodes.forEach((c) => { walkInline(c, styleOf(el, st), true); });
        return;
      }
      end();
      within(el, () => { walkBlockChildren(el, styleOf(el, st)); });
      end();
      return;
    }
    const inner = styleOf(el, st);
    el.childNodes.forEach((c) => { walkInline(c, inner, inItem); });
  };

  const walkList = (list: Element) => {
    end();
    const numbered = list.tagName === "OL";
    let n = numbered ? Number(list.getAttribute("start") ?? "1") || 1 : 0;
    for (const child of Array.from(list.children)) {
      if (child.tagName === "UL" || child.tagName === "OL") {
        walkList(child);
        continue;
      }
      within(child, () => {
        begin(numbered ? "numbered" : "bullet", numbered ? n++ : undefined);
        child.childNodes.forEach((c) => { walkInline(c, styleOf(child, { bold: false, italic: false }), true); });
      });
      end();
    }
    end();
  };

  const walkBlockChildren = (el: Element, st: Style) => {
    el.childNodes.forEach((c) => {
      if (c.nodeType === 1) {
        const tag = (c as Element).tagName;
        if (tag === "UL" || tag === "OL") {
          walkList(c as Element);
          return;
        }
        if (BLOCK_TAGS.has(tag)) {
          end();
          within(c as Element, () => { walkBlockChildren(c as Element, styleOf(c as Element, st)); });
          end();
          return;
        }
      }
      walkInline(c, st, false);
    });
    // An empty paragraph still counts.
    if (!cur && (el.tagName === "P" || el.tagName === "DIV") && el !== root && el.childNodes.length > 0 && !el.textContent) within(el, () => begin("p"));
  };

  walkBlockChildren(root, { bold: false, italic: false });
  // A trailing break is the browser's placeholder for the caret, not text.
  return blocks.map((b) => {
    const spans = normalizeSpans(b.spans);
    const last = spans[spans.length - 1];
    if (last?.text.endsWith("\n")) {
      last.text = last.text.slice(0, -1);
      if (last.text === "") spans.pop();
    }
    const out: Block = { kind: b.kind, spans: normalizeSpans(spans) };
    if (b.number !== undefined) out.number = b.number;
    if (b.align) out.align = b.align;
    if (b.size) out.size = b.size;
    return out;
  });
}

/** The editor's text as letter Markdown. */
export const domToMarkdown = (root: HTMLElement) => blocksToMarkdown(blocksFromDOM(root));

// ---------------------------------------------------------------------------
// Alignment (ADR-0137)
// ---------------------------------------------------------------------------

const PARAGRAPH_TAGS = new Set([...BLOCK_TAGS, "LI"]);

/** The editor's paragraphs: the block elements that hold no other block
 * (a list item counts even with a list inside it). */
function paragraphsOf(root: HTMLElement): HTMLElement[] {
  const out: HTMLElement[] = [];
  root.querySelectorAll<HTMLElement>("*").forEach((el) => {
    if (!PARAGRAPH_TAGS.has(el.tagName)) return;
    if (el.tagName === "LI" || !Array.from(el.querySelectorAll("*")).some((d) => BLOCK_TAGS.has(d.tagName))) out.push(el);
  });
  return out;
}

/** Wraps text and inline elements lying straight in root in paragraphs, so
 * each line of text has an element to carry its alignment; reports whether
 * any was. */
function wrapLoose(root: HTMLElement): boolean {
  const doc = root.ownerDocument;
  let wrapped = false;
  let run: Node[] = [];
  const flush = () => {
    if (run.length > 0 && run.some((n) => n.nodeType === 1 || (n.nodeValue ?? "") !== "")) {
      const p = doc.createElement("p");
      run[0]?.parentNode?.insertBefore(p, run[0]);
      p.append(...run);
      wrapped = true;
    }
    run = [];
  };
  for (const n of Array.from(root.childNodes)) {
    const block = n.nodeType === 1 && (PARAGRAPH_TAGS.has((n as Element).tagName) || ["UL", "OL"].includes((n as Element).tagName));
    if (block) flush();
    else run.push(n);
  }
  flush();
  return wrapped;
}

/** The paragraphs a selection range touches; for a caret, the one it is in. */
export function paragraphsInRange(root: HTMLElement, range: Range): HTMLElement[] {
  const all = paragraphsOf(root);
  const hit = all.filter((el) => range.intersectsNode(el) && !endsBefore(range, el));
  if (hit.length > 0) {
    // A list item holding a list is hit by a selection in the inner list
    // alone; it is only chosen when its own text is.
    return hit.filter((el) => el.tagName !== "LI" || !all.some((o) => o !== el && el.contains(o) && hit.includes(o)) || ownTextHit(el, range));
  }
  // A caret between two paragraphs: the one after it.
  const at = range.startContainer.childNodes[range.startOffset] ?? range.startContainer;
  const el = at.nodeType === 1 ? at as Element : at.parentElement;
  const p = el?.closest("p, div, li, h1, h2, h3, h4, h5, h6, blockquote, pre");
  return p && p !== root && root.contains(p) ? [p as HTMLElement] : [];
}

/** Whether a selection only reaches the very start of el: a triple click
 * selects a paragraph up to the start of the next one. */
function endsBefore(range: Range, el: HTMLElement): boolean {
  if (range.collapsed || el.contains(range.startContainer)) return false;
  const start = el.ownerDocument.createRange();
  start.setStart(el, 0);
  start.setEnd(range.endContainer, range.endOffset);
  return el.contains(range.endContainer) && start.toString() === "" && !start.cloneContents().querySelector("br");
}

function ownTextHit(li: HTMLElement, range: Range): boolean {
  return Array.from(li.childNodes).some((n) => !(n.nodeType === 1 && ["UL", "OL"].includes((n as Element).tagName)) && range.intersectsNode(n));
}

/** The paragraphs the selection touches, none when it is not in root. */
function selectedParagraphs(root: HTMLElement): HTMLElement[] {
  const sel = root.ownerDocument.getSelection();
  if (!sel || sel.rangeCount === 0) return [];
  let range = sel.getRangeAt(0);
  if (!root.contains(range.commonAncestorContainer)) return [];
  // Moving loose text into a paragraph would drop the selection: put it
  // back where it was (the text nodes are the same ones).
  const { startContainer, startOffset, endContainer, endOffset } = range;
  if (wrapLoose(root) && startContainer !== root && endContainer !== root) {
    range = root.ownerDocument.createRange();
    range.setStart(startContainer, startOffset);
    range.setEnd(endContainer, endOffset);
    sel.removeAllRanges();
    sel.addRange(range);
  }
  return paragraphsInRange(root, range);
}

/** Aligns the paragraphs the selection touches; reports whether any was. */
export function alignSelection(root: HTMLElement, align: Align): boolean {
  const targets = selectedParagraphs(root);
  for (const el of targets) {
    el.style.textAlign = align;
    el.removeAttribute("align");
  }
  return targets.length > 0;
}

/** The alignment of the paragraph the selection starts in; unset is the
 * letterhead's (fallback). */
export function selectionAlign(root: HTMLElement, fallback: Align): Align {
  const sel = root.ownerDocument.getSelection();
  const node = sel?.anchorNode;
  if (!node || !root.contains(node)) return fallback;
  const el = node.nodeType === 1 ? node as Element : node.parentElement;
  return (el && alignWithin(root, el)) ?? fallback;
}

// ---------------------------------------------------------------------------
// Font size (ADR-0156)
// ---------------------------------------------------------------------------

/** The sizes a paragraph may have, in points; the server reads the same. */
export const MIN_SIZE = 8;
export const MAX_SIZE = 36;

/** Makes the selected paragraphs' text larger or smaller by step points;
 * without selected text, the whole letter's. Paragraphs of different sizes
 * keep their difference. base is the letterhead's size: a paragraph back at
 * it needs no mark. Reports whether anything changed. */
export function resizeSelection(root: HTMLElement, step: number, base: number): boolean {
  const sel = root.ownerDocument.getSelection();
  const some = sel !== null && !sel.isCollapsed ? selectedParagraphs(root) : [];
  if (some.length === 0) wrapLoose(root);
  const all = some.length > 0 ? some : paragraphsOf(root);
  // A browser may put a list inside the paragraph it was made from: its
  // items are the paragraphs then. Sizes are read before any is changed.
  const targets = all.filter((el) => el.tagName === "LI" || !all.some((o) => o !== el && el.contains(o)))
    .map((el) => ({ el, now: sizeWithin(root, el) ?? base }));
  let changed = false;
  for (const { el, now } of targets) {
    const next = Math.min(MAX_SIZE, Math.max(MIN_SIZE, now + step));
    if (next === now) continue;
    setSize(el, undefined);
    // No mark at the letterhead's size, unless an element around has another.
    if ((sizeWithin(root, el) ?? base) !== next) setSize(el, next);
    changed = true;
  }
  return changed;
}

/** The size of the paragraph the selection starts in, or the first one's;
 * unset is the letterhead's (base). */
export function selectionSize(root: HTMLElement, base: number): number {
  const node = root.ownerDocument.getSelection()?.anchorNode;
  let el: Element | null | undefined = paragraphsOf(root)[0];
  if (node && node !== root && root.contains(node)) el = node.nodeType === 1 ? node as Element : node.parentElement;
  return (el && sizeWithin(root, el)) ?? base;
}

/** The browser writes the look of moved text (a joined paragraph, a new
 * list) into spans with a font size of their own: the size is the
 * paragraph's alone, so what is shown stays what is saved. */
export function dropInlineSizes(root: HTMLElement): void {
  root.querySelectorAll<HTMLElement>("[style]").forEach((el) => {
    if (PARAGRAPH_TAGS.has(el.tagName) || el.style.fontSize === "") return;
    el.style.removeProperty("font-size");
    el.style.removeProperty("line-height");
  });
}

/** Runs a command that rebuilds the selected paragraphs (into a list and
 * back) and gives each its size again. */
export function keepingSizes(root: HTMLElement, run: () => void): void {
  const sizes = selectedParagraphs(root).map((el) => sizeWithin(root, el));
  run();
  liftLists(root);
  selectedParagraphs(root).forEach((el, i) => { setSize(el, sizes[Math.min(i, sizes.length - 1)]); });
  dropInlineSizes(root);
}

/** A browser makes a list inside the paragraph it came from, and text taken
 * out of the list stays there too: lists and paragraphs side by side again,
 * each with the look it had from the paragraph around it. */
function liftLists(root: HTMLElement): void {
  const around = Array.from(root.querySelectorAll<HTMLElement>("p, div")).filter((el) =>
    Array.from(el.children).some((c) => c.tagName === "UL" || c.tagName === "OL"));
  if (around.length === 0) return;
  const sel = root.ownerDocument.getSelection();
  const at = sel && sel.rangeCount > 0 ? sel.getRangeAt(0) : null;
  const caret = at && { from: at.startContainer, a: at.startOffset, to: at.endContainer, b: at.endOffset };
  for (const p of around) {
    const align = ownAlign(p);
    const size = sizeWithin(root, p);
    wrapLoose(p);
    for (const child of Array.from(p.children)) {
      const inner = child.tagName === "UL" || child.tagName === "OL" ? Array.from(child.children) : [child];
      for (const el of inner as HTMLElement[]) {
        if (align && !ownAlign(el)) el.style.textAlign = align;
        if (size && !el.hasAttribute("data-size")) setSize(el, size);
      }
    }
    p.replaceWith(...Array.from(p.childNodes));
  }
  // Moving nodes drops the selection: back to the same nodes.
  if (!sel || !caret || !root.contains(caret.from) || !root.contains(caret.to)) return;
  const range = root.ownerDocument.createRange();
  range.setStart(caret.from, caret.a);
  range.setEnd(caret.to, caret.b);
  sel.removeAllRanges();
  sel.addRange(range);
}
