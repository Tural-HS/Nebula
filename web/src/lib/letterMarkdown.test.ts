// @vitest-environment jsdom
import { describe, expect, it } from "vitest";

import shared from "./letter-markdown-cases.json";
import { blocksFromDOM, blocksToMarkdown, domToMarkdown, parseLetterMarkdown, renderBlocks, type Block } from "./letterMarkdown";

// The cases the server's ParseMarkdown is held to (ADR-0115).
interface Case { md: string; blocks: { kind: Block["kind"]; number?: number; spans: { text: string; bold?: boolean; italic?: boolean }[] }[] }
const cases = (shared as { cases: Case[] }).cases;

/** Drops the unset optional keys, as the shared cases write them. */
const plain = (blocks: Block[]) => blocks.map((b) => ({
  kind: b.kind, ...(b.kind === "numbered" ? { number: b.number } : {}),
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
