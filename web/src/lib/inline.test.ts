import { describe, expect, it } from "vitest";

import type { FieldDefinition } from "../api/types";
import { canAddChoice, cellHref, draftOf, inlineKind, lockedKind, parseDraft, type InlineEdit } from "./inline";

const def = (key: string, type: FieldDefinition["type"], archived = false): FieldDefinition => ({ id: key, key, name: key, type, options: {}, archived });
const fields = new Map([
  ["plan", def("plan", "select")],
  ["points", def("points", "number")],
  ["notes", def("notes", "long_text")],
  ["tags", def("tags", "multi_select")],
  ["paid", def("paid", "boolean")],
  ["old", def("old", "text", true)],
]);

describe("inline editing", () => {
  it("edits only the supported columns", () => {
    expect(inlineKind("status", fields)).toBe("status");
    expect(inlineKind("assignee", fields)).toBe("assignee");
    expect(inlineKind("due_date", fields)).toBe("due_date");
    expect(inlineKind("field.plan", fields)).toBe("select");
    expect(inlineKind("field.points", fields)).toBe("number");
    expect(inlineKind("field.paid", fields)).toBe("boolean");
    expect(inlineKind("field.tags", fields)).toBe("multi_select");
    expect(inlineKind("field.notes", fields)).toBe("long_text");
    for (const c of ["key", "title", "type", "created_at", "field.old", "field.missing"]) expect(inlineKind(c, fields)).toBeNull();
  });

  it("parses drafts", () => {
    expect(parseDraft("number", "1,5")).toBe(1.5);
    expect(parseDraft("number", " 42 ")).toBe(42);
    expect(parseDraft("number", "many")).toBeUndefined();
    expect(parseDraft("number", "")).toBeNull();
    expect(parseDraft("text", "  hi ")).toBe("hi");
    expect(draftOf(null)).toBe("");
    expect(draftOf(3)).toBe("3");
  });
});

describe("locked items and new choices", () => {
  const pending = { approval: { id: "r", to_status: { id: "s", name: "Done", category: "done" as const }, requested_by: "u", approvals: 0, min_approvals: 1 } };

  it("leaves only assignee and due date editable while an approval is pending", () => {
    expect(lockedKind(pending, "select")).toBeNull();
    expect(lockedKind(pending, "status")).toBeNull();
    expect(lockedKind(pending, "boolean")).toBeNull();
    expect(lockedKind(pending, "assignee")).toBe("assignee");
    expect(lockedKind(pending, "due_date")).toBe("due_date");
    expect(lockedKind({ approval: null }, "select")).toBe("select");
    expect(lockedKind({}, null)).toBeNull();
  });

  it("offers a new choice to admins, or where the field allows members", () => {
    const base: InlineEdit = { ws: "w", project: "P", today: "2026-12-08", assignable: [], commit: () => undefined, addChoice: () => Promise.resolve("c") };
    const open = { ...def("tags", "multi_select"), options: { member_choices: true } };
    const shut = def("plan", "select");
    expect(canAddChoice({ ...base, isAdmin: false }, open)).toBe(true);
    expect(canAddChoice({ ...base, isAdmin: false }, shut)).toBe(false);
    expect(canAddChoice({ ...base, isAdmin: true }, shut)).toBe(true);
    expect(canAddChoice({ ...base, isAdmin: true }, def("old", "select", true))).toBe(false);
    expect(canAddChoice({ ...base, isAdmin: true, addChoice: undefined }, shut)).toBe(false);
    expect(canAddChoice({ ...base, isAdmin: true }, undefined)).toBe(false);
  });
});

describe("link cells", () => {
  const url = { type: "url" as const };
  const email = { type: "email" as const };

  it("links web addresses and e-mails only", () => {
    expect(cellHref(url, "https://example.com/a?b=1")).toBe("https://example.com/a?b=1");
    expect(cellHref(url, " http://example.com ")).toBe("http://example.com/");
    expect(cellHref(email, "a@example.com")).toBe("mailto:a@example.com");
    expect(cellHref({ type: "text" }, "https://example.com")).toBeNull();
    expect(cellHref(url, "")).toBeNull();
    expect(cellHref(url, null)).toBeNull();
  });

  it("never links a script or data URL", () => {
    expect(cellHref(url, "javascript:alert(1)")).toBeNull();
    expect(cellHref(url, "JaVaScRiPt:alert(1)")).toBeNull();
    expect(cellHref(url, "data:text/html,<b>x</b>")).toBeNull();
    expect(cellHref(url, "not a url")).toBeNull();
    expect(cellHref(email, "javascript:a@b.c")).toBeNull();
    expect(cellHref(email, "a@b.c?cc=x")).toBeNull(); // no extra mailto headers
  });
});
