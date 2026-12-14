// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { notificationKeys, type AppNotification } from "../api/notifications";
import { NotificationBell } from "./NotificationBell";
import { ToastProvider } from "./toast";

const sounds = vi.hoisted(() => ({ chime: vi.fn(), requestChime: vi.fn() }));
vi.mock("../lib/chime", () => ({ ...sounds, soundEnabled: () => true, setSoundEnabled: vi.fn() }));

const note = (id: number, patch: Partial<AppNotification> = {}): AppNotification => ({
  id,
  kind: "mention",
  read: false,
  created_at: new Date().toISOString(),
  workspace_slug: "acme",
  workspace_name: "Acme",
  project_key: "QA",
  item_number: id,
  item_key: `QA-${String(id)}`,
  item_title: `Tapşırıq ${String(id)}`,
  actor_id: "u1",
  actor_name: "Alice",
  ...patch,
});
const request = (id: number): AppNotification =>
  note(id, { kind: "request", project_key: "", item_number: 0, item_key: "", item_title: "", request_id: `r${String(id)}`, request_excerpt: "Hesabat hazırdırmı?" });

let list: AppNotification[] = [];

function json(body: unknown) {
  return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

beforeEach(() => {
  sounds.chime.mockClear();
  sounds.requestChime.mockClear();
  list = [note(1)];
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      if (url.endsWith("/unread-count")) return Promise.resolve(json({ unread: list.filter((n) => !n.read).length, capped: false }));
      if (url.includes("/me/notifications?")) return Promise.resolve(json({ notifications: [...list].reverse(), next_cursor: null }));
      return Promise.resolve(json({ inbox_open: 0, inbox_unseen: 0, sent_unseen: 0 }));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <MemoryRouter>
          <NotificationBell />
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
  return qc;
}

describe("NotificationBell and member requests (ADR-0119)", () => {
  it("a new request plays its own sound and shows its own toast", async () => {
    const qc = setup();
    await screen.findByRole("button", { name: "Bildirişlər, 1 oxunmamış" });
    await waitFor(() => { expect(vi.mocked(fetch).mock.calls.some(([u]) => (u as string).includes("/me/notifications?"))).toBe(true); });
    // The first load only sets the mark: no sound for what was already there.
    expect(sounds.chime).not.toHaveBeenCalled();

    list = [...list, request(2)];
    await act(() => qc.invalidateQueries({ queryKey: notificationKeys.count }));
    await waitFor(() => { expect(sounds.requestChime).toHaveBeenCalledTimes(1); });
    expect(sounds.chime).not.toHaveBeenCalled();
    const toast = await screen.findByText("Alice sizə tələb göndərdi: Hesabat hazırdırmı?");
    expect(toast.closest("[data-kind]")?.getAttribute("data-kind")).toBe("request");

    // An ordinary notification keeps the ordinary chime.
    list = [...list, note(3)];
    await act(() => qc.invalidateQueries({ queryKey: notificationKeys.count }));
    await waitFor(() => { expect(sounds.chime).toHaveBeenCalledTimes(1); });
    expect(sounds.requestChime).toHaveBeenCalledTimes(1);
  });

  it("lists a request in its own style, linking to the request", async () => {
    list = [note(1), request(2)];
    setup();
    fireEvent.click(await screen.findByRole("button", { name: "Bildirişlər, 2 oxunmamış" }));
    const row = (await screen.findByText(/Hesabat hazırdırmı\?/)).closest("a");
    expect(row?.getAttribute("data-kind")).toBe("request");
    expect(row?.getAttribute("href")).toBe("/requests/m/r2");
    expect(row?.className).toContain("border-amber-500");
    expect(row?.textContent).toContain("Tələb");
    const other = screen.getByText(/Tapşırıq 1/).closest("a");
    expect(other?.className).not.toContain("border-amber-500");
  });
});
