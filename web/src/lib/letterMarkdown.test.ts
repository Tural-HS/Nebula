// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import shared from "./letter-markdown-cases.json";
import {
  alignSelection, blocksFromDOM, blocksToMarkdown, domToMarkdown, dropInlineSizes, keepingSizes, MAX_SIZE, MIN_SIZE, parseLetterMarkdown, renderBlocks,
  resizeSelection, selectionAlign, selectionSize, type Block,
} from "./letterMarkdown";

// The cases the server's ParseMarkdown is held to (ADR-0115).
interface Case { md: string; blocks: { kind: Block["kind"]; number?: number; align?: Block["align"]; size?: number; spans: { text: string; bold?: boolean; italic?: boolean }[] }[] }
const cases = (shared as { cases: Case[] }).cases;

/** Drops the unset optional keys, as the shared cases write them. */
const plain = (blocks: Block[]) => blocks.map((b) => ({
  kind: b.kind, ...(b.kind === "numbered" ? { number: b.number } : {}), ...(b.align ? { align: b.align } : {}), ...(b.size ? { size: b.size } : {}),
  spans: b.spans.map((s) => ({ text: s.text, ...(s.bold ? { bold: true } : {}), ...(s.italic ? { italic: true } : {}) })),
}));
const want = (c: Case) => c.blocks.map((b) => ({ ...b, ...(b.kind === "numbered" ? { number: b.number } : {}) }));

describe("parseLetterMarkdown", () => {
  it.each(cases.map((c) => [c.md, c] as const))("matches the server for %j", (_, c) => {
    expect(plain(parseLetterMarkdown(c.md))).toEqual(want(c));
  });
});

describe("blocksToMarkdown", () => {
  it.each(cases.map((c) => [c.md, c] as const))("round-trips %j", (_, c) => {
    const blocks = parseLetterMarkdown(c.md);
    const md = blocksToMarkdown(blocks);
    // An all-empty letter is no text at all.
    if (blocks.every((b) => b.spans.length === 0)) {
      expect(md).toBe("");
      return;
    }
    expect(plain(parseLetterMarkdown(md))).toEqual(plain(blocks));
  });

  it("escapes what would change the text's meaning", () => {
    const tricky: Block[] = [
      { kind: "p", spans: [{ text: "- tire\n1. nöqtə\n# başlıq\n> sitat\n~~~\n+ plus\n2) mötərizə" }] },
      { kind: "p", spans: [{ text: "*ulduz* _alt_ `kod` [a](b) ![c](d) \\ <b>html</b> &amp; snake_case" }] },
      { kind: "p", spans: [{ text: "---" }] },
      { kind: "bullet", spans: [{ text: "1. not a number" }] },
      { kind: "p", spans: [{ text: "***" }] },
    ];
    const md = blocksToMarkdown(tricky);
    expect(plain(parseLetterMarkdown(md))).toEqual(plain(tricky));
  });

  it("writes emphasis the server pairs back the same way", () => {
    const blocks: Block[] = [{ kind: "p", spans: [
      { text: "a", bold: true }, { text: "b", italic: true }, { text: "c", bold: true, italic: true }, { text: "d" },
      { text: "e", bold: true }, { text: "f", bold: true, italic: true }, { text: "g", italic: true },
    ] }];
    expect(plain(parseLetterMarkdown(blocksToMarkdown(blocks)))).toEqual(plain(blocks));
    // Emphasis on white space alone is dropped: "** **" would read as a rule.
    expect(blocksToMarkdown([{ kind: "p", spans: [{ text: "a" }, { text: " ", bold: true }, { text: "b" }] }])).toBe("a b");
  });

  it("keeps empty paragraphs and list numbers", () => {
    const md = blocksToMarkdown([
      { kind: "p", spans: [{ text: "Hörmətli cənab," }] },
      { kind: "p", spans: [] },
      { kind: "numbered", number: 3, spans: [{ text: "üç" }] },
      { kind: "numbered", number: 9, spans: [{ text: "dörd" }] },
      { kind: "bullet", spans: [{ text: "x" }] },
    ]);
    expect(md).toBe("Hörmətli cənab,\n\n\\\n\n3. üç\n4. dörd\n\n- x");
    expect(blocksToMarkdown([{ kind: "p", spans: [] }, { kind: "p", spans: [{ text: "  " }] }])).toBe("");
  });
});

describe("the editor's DOM", () => {
  const editor = () => document.createElement("div");

  it.each(cases.map((c) => [c.md, c] as const))("renders and reads back %j", (_, c) => {
    const root = editor();
    const blocks = parseLetterMarkdown(c.md);
    renderBlocks(root, blocks);
    const back = blocksFromDOM(root);
    if (blocks.length === 0) {
      expect(plain(back)).toEqual([{ kind: "p", spans: [] }]);
      return;
    }
    expect(plain(back)).toEqual(plain(blocks).map((b) => ({ ...b, spans: mergeAlike(b.spans) })));
  });

  it("never builds markup from text", () => {
    const root = editor();
    renderBlocks(root, parseLetterMarkdown("<img src=x onerror=alert(1)> **<script>x</script>**"));
    expect(root.querySelector("img, script")).toBeNull();
    expect(root.textContent).toBe("<img src=x onerror=alert(1)> <script>x</script>");
  });

  it("reads what browsers make of typing and pasting through a whitelist", () => {
    const root = editor();
    // What contenteditable makes in Chrome, Firefox and Safari: divs, spans
    // with inline styles, b/i, nested lists; and markup from a paste.
    const p1 = document.createElement("div");
    p1.append("Salam ");
    const b = document.createElement("b");
    b.textContent = "qalın";
    const span = document.createElement("span");
    span.style.fontStyle = "italic";
    span.textContent = " kursiv";
    const img = document.createElement("img");
    img.setAttribute("src", "x");
    const script = document.createElement("script");
    script.textContent = "alert(1)";
    const a = document.createElement("a");
    a.href = "https://example.test";
    a.textContent = " link";
    p1.append(b, span, img, script, a, document.createElement("br"));
    const empty = document.createElement("p");
    empty.append(document.createElement("br"));
    const ol = document.createElement("ol");
    for (const t of ["bir", "iki"]) {
      const li = document.createElement("li");
      li.textContent = t;
      ol.append(li);
    }
    const nested = document.createElement("ul");
    const li = document.createElement("li");
    li.textContent = "iç";
    nested.append(li);
    ol.append(nested);
    root.append(p1, empty, ol, "son\u00a0söz");
    expect(domToMarkdown(root)).toBe("Salam **qalın*** kursiv* link\n\n\\\n\n1. bir\n2. iki\n\n- iç\n\nson söz");
    expect(plain(blocksFromDOM(root))).toEqual([
      { kind: "p", spans: [{ text: "Salam " }, { text: "qalın", bold: true }, { text: " kursiv", italic: true }, { text: " link" }] },
      { kind: "p", spans: [] },
      { kind: "numbered", number: 1, spans: [{ text: "bir" }] },
      { kind: "numbered", number: 2, spans: [{ text: "iki" }] },
      { kind: "bullet", spans: [{ text: "iç" }] },
      { kind: "p", spans: [{ text: "son söz" }] },
    ]);
  });
});

function mergeAlike(spans: { text: string; bold?: boolean; italic?: boolean }[]) {
  const out: typeof spans = [];
  for (const s of spans) {
    const last = out[out.length - 1];
    if (last && Boolean(last.bold) === Boolean(s.bold) && Boolean(last.italic) === Boolean(s.italic)) last.text += s.text;
    else out.push({ ...s });
  }
  return out;
}

describe("alignment (ADR-0137)", () => {
  it("writes the mark the server reads, escaping a typed one", () => {
    const blocks: Block[] = [
      { kind: "p", align: "center", spans: [{ text: "Başlıq", bold: true }] },
      { kind: "p", spans: [{ text: "{align=right} yazılıb\n{align=left} da" }] },
      { kind: "p", align: "right", spans: [] },
      { kind: "bullet", align: "justify", spans: [{ text: "bənd" }] },
      { kind: "numbered", number: 1, spans: [{ text: "- bir" }] },
      { kind: "numbered", number: 2, align: "left", spans: [] },
    ];
    const md = blocksToMarkdown(blocks);
    expect(md).toBe("{align=center} **Başlıq**\n\n\\{align=right} yazılıb\n\\{align=left} da\n\n{align=right}\\\n\n" +
      "- {align=justify} bənd\n\n1. \\- bir\n2. {align=left} ");
    expect(plain(parseLetterMarkdown(md))).toEqual(plain(blocks));
  });

  it("keeps letters saved before it as they were", () => {
    expect(plain(parseLetterMarkdown("Hörmətli cənab,\n\n- x"))).toEqual([
      { kind: "p", spans: [{ text: "Hörmətli cənab," }] }, { kind: "bullet", spans: [{ text: "x" }] }]);
  });

  it("shows it in the editor and reads it back, as CSS inherits it", () => {
    const root = document.createElement("div");
    root.style.textAlign = "justify"; // the letterhead's, not the text's
    renderBlocks(root, parseLetterMarkdown("{align=center} a\n\nb\n\n- {align=right} c"));
    expect(root.querySelector("p")?.style.textAlign).toBe("center");
    expect(root.querySelector("li")?.style.textAlign).toBe("right");
    expect(domToMarkdown(root)).toBe("{align=center} a\n\nb\n\n- {align=right} c");
    // Older markup: an align attribute; a paragraph inside an aligned div.
    const div = document.createElement("div");
    div.setAttribute("align", "right");
    const inner = document.createElement("p");
    inner.textContent = "d";
    div.append(inner);
    root.append(div);
    expect(plain(blocksFromDOM(root)).at(-1)).toEqual({ kind: "p", align: "right", spans: [{ text: "d" }] });
  });

  it("aligns every paragraph the selection touches, and only those", () => {
    const root = document.createElement("div");
    document.body.append(root);
    renderBlocks(root, parseLetterMarkdown("bir\n\niki\n\nüç\n\n- dörd"));
    const ps = root.querySelectorAll("p");
    const range = document.createRange();
    range.setStart(ps[0]?.firstChild as Node, 1); // inside a word of the first
    range.setEnd(ps[1]?.firstChild as Node, 2); // to part of the second
    const sel = document.getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
    expect(alignSelection(root, "right")).toBe(true);
    expect(domToMarkdown(root)).toBe("{align=right} bir\n\n{align=right} iki\n\nüç\n\n- dörd");
    expect(selectionAlign(root, "justify")).toBe("right");

    // A caret in the list item: that item.
    const li = root.querySelector("li")?.firstChild as Node;
    range.setStart(li, 0);
    range.collapse(true);
    sel?.removeAllRanges();
    sel?.addRange(range);
    expect(selectionAlign(root, "justify")).toBe("justify");
    alignSelection(root, "center");
    expect(domToMarkdown(root)).toBe("{align=right} bir\n\n{align=right} iki\n\nüç\n\n- {align=center} dörd");
    root.remove();
  });

  it("gives loose text a paragraph to align", () => {
    const root = document.createElement("div");
    document.body.append(root);
    root.append("tək mətn");
    const range = document.createRange();
    range.setStart(root.firstChild as Node, 2);
    range.collapse(true);
    document.getSelection()?.removeAllRanges();
    document.getSelection()?.addRange(range);
    expect(alignSelection(root, "center")).toBe(true);
    expect(domToMarkdown(root)).toBe("{align=center} tək mətn");
    // The caret stays in the text it was in.
    expect(document.getSelection()?.anchorNode?.nodeValue).toBe("tək mətn");
    root.remove();
  });
});

describe("font size (ADR-0156)", () => {
  const open = (md: string) => {
    const root = document.createElement("div");
    document.body.append(root);
    renderBlocks(root, parseLetterMarkdown(md));
    return root;
  };
  const select = (from: Node, a: number, to: Node, b: number) => {
    const range = document.createRange();
    range.setStart(from, a);
    range.setEnd(to, b);
    document.getSelection()?.removeAllRanges();
    document.getSelection()?.addRange(range);
  };

  it("changes the selected paragraphs, and only those", () => {
    const root = open("bir\n\n{align=right} iki\n\n- üç");
    const ps = root.querySelectorAll("p");
    select(ps[0]?.firstChild as Node, 1, ps[1]?.firstChild as Node, 2);
    expect(resizeSelection(root, 2, 12)).toBe(true);
    expect(domToMarkdown(root)).toBe("{size=14} bir\n\n{align=right size=14} iki\n\n- üç");
    expect(selectionSize(root, 12)).toBe(14);
    root.remove();
  });

  it("changes the whole letter without a selection, empty lines too, and drops the mark at the letterhead's size", () => {
    const root = open("{size=14} bir\n\n\\\n\n1. iki");
    document.getSelection()?.removeAllRanges();
    expect(resizeSelection(root, -2, 12)).toBe(true);
    expect(domToMarkdown(root)).toBe("bir\n\n{size=10}\\\n\n1. {size=10} iki");
    root.remove();
  });

  it("takes a triple click's paragraph, not the next one it reaches", () => {
    const root = open("bir\n\niki");
    const ps = root.querySelectorAll("p");
    select(ps[0]?.firstChild as Node, 0, ps[1] as Node, 0);
    resizeSelection(root, 1, 12);
    expect(domToMarkdown(root)).toBe("{size=13} bir\n\niki");
    expect(alignSelection(root, "right")).toBe(true);
    expect(domToMarkdown(root)).toBe("{align=right size=13} bir\n\niki");
    root.remove();
  });

  it("changes a list inside a paragraph once, and back", () => {
    const root = open("bir");
    const p = document.createElement("p");
    const ol = document.createElement("ol");
    const li = document.createElement("li");
    li.textContent = "iki";
    ol.append(li);
    p.append(ol);
    p.setAttribute("data-size", "13");
    root.append(p);
    document.getSelection()?.removeAllRanges();
    resizeSelection(root, 1, 12);
    expect(domToMarkdown(root)).toBe("{size=13} bir\n\n1. {size=14} iki");
    resizeSelection(root, -2, 12);
    expect(domToMarkdown(root)).toBe("{size=11} bir\n\n1. {size=12} iki");
    root.remove();
  });

  it("keeps the size of a line taken out of a list, and the other lines'", () => {
    const root = open("- bir\n- {align=right size=10} iki");
    const li = root.querySelectorAll("li")[1] as HTMLElement;
    const text = li.firstChild as Node;
    select(text, 1, text, 1);
    // As Chrome does it: the list and the freed text in one paragraph.
    keepingSizes(root, () => {
      const p = document.createElement("p");
      const ul = root.querySelector("ul") as HTMLElement;
      root.append(p);
      p.append(ul, text);
      li.remove();
      select(text, 1, text, 1);
    });
    expect(domToMarkdown(root)).toBe("- bir\n\n{size=10} iki");
    expect(document.getSelection()?.anchorNode).toBe(text);
    root.remove();
  });

  it("stops at the smallest and the largest size", () => {
    const root = open(`{size=${MIN_SIZE}} bir`);
    document.getSelection()?.removeAllRanges();
    expect(resizeSelection(root, -1, 12)).toBe(false);
    expect(resizeSelection(root, 100, 12)).toBe(true);
    expect(domToMarkdown(root)).toBe(`{size=${MAX_SIZE}} bir`);
    root.remove();
  });

  it("drops the font sizes a browser puts on moved text", () => {
    const root = open("{size=14} bir");
    const span = document.createElement("span");
    span.style.fontSize = "10px";
    span.textContent = " iki";
    root.querySelector("p")?.append(span);
    dropInlineSizes(root);
    expect(span.style.fontSize).toBe("");
    expect(domToMarkdown(root)).toBe("{size=14} bir iki");
    root.remove();
  });
});
