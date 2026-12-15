// @vitest-environment jsdom
// Active / passive (ADR-0131): the dialog lists the linked items of other
// projects, ticked; only the ticked ones go with the request.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Item, Status } from "../api/types";
import { tps } from "../i18n-passive";
import { PassiveDialog } from "./PassiveDialog";
import { ToastProvider } from "./toast";

const open: Status = { id: "s1", name: "Aktiv", category: "todo" };
const lease: Item = {
  id: "i2", key: "REY-2", number: 2, project_id: "p", type: { id: "t", key: "lease", name: "Lizinq" }, status: open,
  title: "Müştəri", description: null, assignee_id: null, reporter_id: null, fields: {}, due_date: null, overdue: false,
  version: 4, created_at: "2026-12-01T08:00:00Z", updated_at: "2026-12-01T08:00:00Z",
};
const candidate = (key: string, project: string) => ({
  key, number: Number(key.split("-")[1]), project_key: key.split("-")[0], project_name: project, title: "Müştəri", status: open, passive: false, version: 7,
});

let posts: { url: string; body: unknown }[] = [];
let failWith: unknown = null;

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  posts = [];
  failWith = null;
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    const body = JSON.parse((init.body as string | undefined) ?? "null") as unknown;
    posts.push({ url, body });
    if (url.endsWith("/items/passive/linked")) return Promise.resolve(json({ items: [candidate("MAH-5", "Aylıq ödənişlər"), candidate("RSK-1", "Risk")] }));
    if (failWith) return Promise.resolve(json(failWith, 409));
    return Promise.resolve(json({ bulk_id: "b", items: [{ ...lease, passive: true }], linked: [], changed: 2, unchanged: 0 }));
  }));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function setup(onDone = vi.fn(), onClose = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <PassiveDialog ws="fintez" project="REY" items={[lease]} passive open onClose={onClose} onDone={onDone} />
      </ToastProvider>
    </QueryClientProvider>,
  );
  return { onDone, onClose };
}

describe("PassiveDialog", () => {
  it("offers the linked items and sends only the ticked ones", async () => {
    const { onDone } = setup();
    const dialog = await screen.findByRole("dialog", { name: tps.titlePassive(1) });
    const list = await within(dialog).findByTestId("passive-linked");
    expect(within(list).getAllByRole("checkbox").map((c) => (c as HTMLInputElement).checked)).toEqual([true, true]);
    expect(posts[0]).toEqual({ url: "/api/v1/workspaces/fintez/projects/REY/items/passive/linked", body: { items: [2], passive: true } });

    fireEvent.click(within(list).getAllByRole("checkbox")[1] as HTMLElement); // keep the risk entry
    fireEvent.click(within(dialog).getByRole("button", { name: tps.titlePassive(2) }));
    await waitFor(() => { expect(onDone).toHaveBeenCalled(); });
    expect(posts.at(-1)).toEqual({
      url: "/api/v1/workspaces/fintez/projects/REY/items/passive",
      body: { passive: true, items: [{ number: 2, version: 4 }], linked: [{ key: "MAH-5", version: 7 }] },
    });
  });

  it("lists each refused item by key and changes nothing", async () => {
    failWith = { error: { code: "bulk_failed", message: "bulk change failed for 1 item(s); nothing was changed",
      items: [{ number: 5, key: "MAH-5", code: "version_conflict", message: "item was modified" }] } };
    const { onDone } = setup();
    const dialog = await screen.findByRole("dialog", { name: tps.titlePassive(1) });
    await within(dialog).findByTestId("passive-linked");
    fireEvent.click(within(dialog).getByRole("button", { name: tps.titlePassive(3) }));
    const errors = await within(dialog).findByTestId("passive-errors");
    expect(errors.textContent).toContain("MAH-5");
    expect(onDone).not.toHaveBeenCalled();
  });
});
