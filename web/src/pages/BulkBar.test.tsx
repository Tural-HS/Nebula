// @vitest-environment jsdom
// Strict "Sil" in the bulk bar (ADR-0123): tick rows, "Sil", confirm; each
// item is removed with its own PATCH and a refused one is listed with why.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Item, ItemType, Status } from "../api/types";
import { ToastProvider } from "../components/toast";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tm } from "../i18n-mobile";
import { tps } from "../i18n-passive";
import { BulkBar } from "./BulkBar";

const open: Status = { id: "s-open", name: "Hazırlanır", category: "todo" };
const gone: Status = { id: "s-gone", name: "Silindi", category: "canceled" };

const item = (n: number, today = true): Item => ({
  id: `i${String(n)}`, key: `ETB-${String(n)}`, number: n, project_id: "p", type: { id: "t1", key: "doc", name: "Sənəd" },
  status: open, title: `Sənəd ${String(n)}`, description: null, assignee_id: null, reporter_id: null, fields: {}, due_date: null,
  overdue: false, version: 10 + n, created_at: today ? "2026-12-14T08:00:00Z" : "2026-12-01T08:00:00Z", updated_at: "2026-12-14T08:00:00Z",
});
const docType: ItemType = { id: "t1", key: "doc", name: "Sənəd", icon: null, workflow_id: "w1", fields: [], card_only: false,
  statuses: [open, { id: "s-active", name: "Aktiv", category: "in_progress" }, gone] };
const driverType: ItemType = { id: "t2", key: "surucu", name: "Sürücü", icon: null, workflow_id: "w2", fields: [], card_only: true,
  statuses: [{ id: "d-active", name: "Aktiv", category: "todo" }, { id: "d-gone", name: "Getdi", category: "done" }] };
const driver = (n: number): Item => ({ ...item(n), key: `REY-${String(n)}`, type: { id: "t2", key: "surucu", name: "Sürücü" }, status: driverType.statuses[0] ?? open });
const strictRemove = (it: Item) => (it.created_at.startsWith("2026-12-14") ? gone : undefined);

let patches: { url: string; body: unknown }[] = [];
let posts: { url: string; body: unknown }[] = [];
let refuse = new Set<number>();

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  patches = [];
  posts = [];
  refuse = new Set();
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      if (init.method === "PATCH") {
        patches.push({ url, body: JSON.parse(init.body as string) as unknown });
        const n = Number(url.split("/").pop());
        if (refuse.has(n)) return Promise.resolve(json({ error: { code: "cancel_document_first", message: "entry belongs to a document" } }, 409));
        return Promise.resolve(json({ ...item(n), status: gone }));
      }
      if (init.method === "POST") {
        posts.push({ url, body: JSON.parse(init.body as string) as unknown });
        return Promise.resolve(json({ bulk_id: "b1", items: [], changed: 2, unchanged: 0 }));
      }
      return Promise.resolve(json({}));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function setup(selected: Item[], onClear = vi.fn(), strict = true, phone?: { onAll: () => void; busy: boolean }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <BulkBar ws="fintez" project="ETB" projectKey="ETB" selected={selected} types={[docType, driverType]} assignable={[]}
          fields={new Map()} isAdmin={false} strict={strict} strictRemove={strict ? strictRemove : undefined} onClear={onClear} phone={phone} />
      </ToastProvider>
    </QueryClientProvider>,
  );
  return onClear;
}

describe("BulkBar strict Sil", () => {
  it("removes every offered row with its own PATCH, names the skipped ones, and clears the selection", async () => {
    const onClear = setup([item(1), item(2), item(3, false)]);
    fireEvent.click(within(screen.getByRole("toolbar")).getByRole("button", { name: t.delete }));
    const dialog = await screen.findByRole("dialog", { name: tc.strictDeleteTitle(2) });
    expect(within(dialog).getByText(tc.strictDeleteSkipped(1))).toBeTruthy();
    expect(within(dialog).getByTestId("strict-skipped").textContent).toBe("ETB-3");

    fireEvent.click(within(dialog).getByRole("button", { name: tc.strictDeleteAction(2) }));
    await waitFor(() => { expect(onClear).toHaveBeenCalled(); });
    expect(patches).toEqual([
      { url: "/api/v1/workspaces/fintez/projects/ETB/items/1", body: { version: 11, status_id: "s-gone" } },
      { url: "/api/v1/workspaces/fintez/projects/ETB/items/2", body: { version: 12, status_id: "s-gone" } },
    ]);
    expect(await screen.findByText(tc.strictDeleted(2))).toBeTruthy();
  });

  it("keeps going past a refused row and lists it with the reason; the selection stays", async () => {
    refuse = new Set([1]);
    const onClear = setup([item(1), item(2)]);
    fireEvent.click(within(screen.getByRole("toolbar")).getByRole("button", { name: t.delete }));
    const dialog = await screen.findByRole("dialog", { name: tc.strictDeleteTitle(2) });
    fireEvent.click(within(dialog).getByRole("button", { name: tc.strictDeleteAction(2) }));

    const failed = await screen.findByRole("dialog", { name: tc.strictDeleteFailedTitle });
    expect(within(failed).getByText(tc.strictDeleteFailed(1, 1))).toBeTruthy();
    const errors = within(failed).getByTestId("strict-errors");
    expect(errors.textContent).toContain("ETB-1");
    expect(errors.textContent).not.toContain("ETB-2");
    expect(patches).toHaveLength(2);
    expect(onClear).not.toHaveBeenCalled();
  });

  it("is reached on a phone through the bottom bar, with the same question first (ADR-0154)", async () => {
    const onClear = setup([item(1), item(3, false)], vi.fn(), true, { onAll: vi.fn(), busy: false });
    fireEvent.click(screen.getByRole("button", { name: tm.pick.more }));
    fireEvent.click(await screen.findByRole("button", { name: t.delete }));
    const dialog = await screen.findByRole("dialog", { name: tc.strictDeleteTitle(1) });
    expect(patches).toEqual([]);
    fireEvent.click(within(dialog).getByRole("button", { name: tc.strictDeleteAction(1) }));
    await waitFor(() => { expect(onClear).toHaveBeenCalled(); });
    expect(patches.map((p) => p.url)).toEqual(["/api/v1/workspaces/fintez/projects/ETB/items/1"]);
  });

  it("offers nothing to confirm when no selected row can be removed", async () => {
    setup([item(3, false)]);
    fireEvent.click(within(screen.getByRole("toolbar")).getByRole("button", { name: t.delete }));
    expect(await screen.findByText(tc.strictDeleteNone)).toBeTruthy();
    expect(screen.queryByRole("button", { name: tc.strictDeleteAction(1) })).toBeNull();
    expect(patches).toHaveLength(0);
  });
});

describe("BulkBar active / passive (ADR-0131)", () => {
  it("offers each state change for the selected items not yet in it", async () => {
    const passive = { ...item(2), passive: true, passive_at: "2026-12-14T09:00:00Z" };
    setup([item(1), passive]);
    const bar = screen.getByRole("toolbar");
    fireEvent.click(within(bar).getByRole("button", { name: tps.makePassive }));
    expect(await screen.findByRole("dialog", { name: tps.titlePassive(1) })).toBeTruthy();
    cleanup();
    setup([passive]);
    expect(within(screen.getByRole("toolbar")).queryByRole("button", { name: tps.makePassive })).toBeNull();
    expect(within(screen.getByRole("toolbar")).getByRole("button", { name: tps.makeActive })).toBeTruthy();
  });
});

describe("BulkBar status by name", () => {
  const options = () => [...screen.getByRole<HTMLSelectElement>("combobox", { name: tc.setStatus }).options].map((o) => o.text);

  it("lists each status name of the selection's types once and sends each item its own type's status", async () => {
    const onClear = setup([item(1), driver(2)], vi.fn(), false);
    // Both workflows have "Aktiv": one entry, and only names both types have.
    expect(options()).toEqual([tc.setStatus, "Aktiv"]);
    fireEvent.change(screen.getByRole("combobox", { name: tc.setStatus }), { target: { value: "Aktiv" } });
    await waitFor(() => { expect(onClear).toHaveBeenCalled(); });
    expect(posts).toEqual([{
      url: "/api/v1/workspaces/fintez/projects/ETB/items/bulk",
      body: { items: [{ number: 1, version: 11, status_id: "s-active" }, { number: 2, version: 12, status_id: "d-active" }] },
    }]);
  });

  it("shows a disabled hint when the selected items share no status", () => {
    const leaseOnly: ItemType = { ...docType, id: "t3", statuses: [open] };
    const qc = new QueryClient();
    cleanup();
    render(
      <QueryClientProvider client={qc}>
        <ToastProvider>
          <BulkBar ws="fintez" project="ETB" projectKey="ETB" selected={[{ ...item(1), type: { id: "t3", key: "x", name: "X" } }, driver(2)]}
            types={[leaseOnly, driverType]} assignable={[]} fields={new Map()} isAdmin={false} onClear={vi.fn()} />
        </ToastProvider>
      </QueryClientProvider>,
    );
    const select = screen.getByRole<HTMLSelectElement>("combobox", { name: tc.setStatus });
    expect(select.disabled).toBe(true);
    expect([...select.options].map((o) => o.text)).toEqual([tc.noCommonStatus]);
  });
});
