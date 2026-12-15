// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { DeletedItem } from "../api/deleted";
import { t } from "../i18n";
import { ConfirmProvider } from "./confirm";
import { DeletedArchive } from "./DeletedArchive";
import { ToastProvider } from "./toast";

// ADR-0132: the deleted archive of a non-strict project. Synthetic items.
const row = (number: number, by: string | null): DeletedItem => ({
  number, key: `QA-${number}`, title: `Item ${number}`,
  type: { id: "t", key: "task", name: "Task" },
  status: { id: "s", name: "Open", category: "todo" },
  deleted_at: "2026-12-14T10:00:00Z", deleted_by_id: by ? "u" : null, deleted_by: by,
});

let pages: Record<string, { items: DeletedItem[]; next: string }> = {};
let calls: { method: string; url: string }[] = [];
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  calls = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    calls.push({ method, url });
    if (method === "GET" && url.includes("/items/deleted")) {
      const after = new URL(url, "http://x").searchParams.get("after") ?? "";
      return Promise.resolve(json(pages[after] ?? { items: [], next: "" }));
    }
    if (method === "POST" && url.endsWith("/items/2/restore")) return Promise.resolve(json({ number: 2, key: "QA-2" }));
    return Promise.resolve(json({ error: { code: "not_found", message: "not found" } }, 404));
  }));
});

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function renderArchive() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}><ToastProvider><ConfirmProvider>
      <DeletedArchive ws="acme" project="QA" />
    </ConfirmProvider></ToastProvider></QueryClientProvider>,
  );
}

describe("DeletedArchive", () => {
  it("says when nothing was deleted", async () => {
    pages = {};
    renderArchive();
    expect(await screen.findByText(t.trash.empty)).toBeTruthy();
  });

  it("lists who deleted what and pages on", async () => {
    pages = { "": { items: [row(2, "Carol"), row(1, null)], next: "1" }, "1": { items: [row(0, "Dave")], next: "" } };
    renderArchive();
    const rows = await screen.findAllByTestId("deleted-row");
    const [first, second] = rows;
    if (!first || !second) throw new Error(`expected 2 rows, got ${String(rows.length)}`);
    expect(within(first).getByText("QA-2")).toBeTruthy();
    expect(within(first).getByText("Carol")).toBeTruthy();
    expect(within(second).getByText(t.trash.unknown)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t.trash.more }));
    await waitFor(() => { expect(screen.getAllByTestId("deleted-row")).toHaveLength(3); });
    expect(screen.queryByRole("button", { name: t.trash.more })).toBeNull();
  });

  it("restores only after confirmation", async () => {
    pages = { "": { items: [row(2, "Carol")], next: "" } };
    renderArchive();
    fireEvent.click(await screen.findByRole("button", { name: `${t.trash.restore} QA-2` }));
    const dialog = await screen.findByRole("dialog", { name: t.trash.restoreTitle("QA-2") });
    fireEvent.click(within(dialog).getByRole("button", { name: t.cancel }));
    await waitFor(() => { expect(screen.queryByRole("dialog")).toBeNull(); });
    expect(calls.some((c) => c.method === "POST")).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: `${t.trash.restore} QA-2` }));
    const again = await screen.findByRole("dialog", { name: t.trash.restoreTitle("QA-2") });
    fireEvent.click(within(again).getByRole("button", { name: t.trash.restore }));
    expect(await screen.findByText(t.trash.restored("QA-2"))).toBeTruthy();
    expect(calls.filter((c) => c.method === "POST").map((c) => c.url)).toEqual(["/api/v1/workspaces/acme/projects/QA/items/2/restore"]);
  });
});
