// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { MemberRequest } from "../api/memberRequests";
import { ToastProvider } from "../components/toast";
import { MemberRequestPage, MyRequestsPage } from "./MyRequestsPage";

vi.mock("../components/Layout", () => ({ Layout: ({ children }: { children: ReactNode }) => <>{children}</> }));

const req = (patch: Partial<MemberRequest> = {}): MemberRequest => ({
  id: "r1",
  workspace_slug: "acme",
  workspace_name: "Acme",
  sender: { id: "u-elmar", display_name: "Direktor" },
  recipient: { id: "u-me", display_name: "Mən" },
  body: "Kredit sənədləri hazırdırmı?",
  status: "open",
  reply: null,
  replied_at: null,
  done_at: null,
  item: null,
  box: "inbox",
  unseen: true,
  created_at: "2026-12-14T09:00:00Z",
  updated_at: "2026-12-14T09:00:00Z",
  ...patch,
});

let calls: { method: string; url: string; body?: unknown }[] = [];
let current: MemberRequest;
let inboxUnseen = 1;
let formsUnseen = 0;

function json(body: unknown, status = 200) {
  return new Response(status === 204 ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

beforeEach(() => {
  // jsdom has no modal dialogs.
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  calls = [];
  current = req();
  inboxUnseen = 1;
  formsUnseen = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit) => {
      const method = init.method ?? "GET";
      const body = typeof init.body === "string" ? (JSON.parse(init.body) as unknown) : undefined;
      calls.push({ method, url, body });
      if (url.endsWith("/me")) return Promise.resolve(json({ id: "u-me", email: "me@example.com", display_name: "Mən" }));
      if (url.endsWith("/workspaces")) return Promise.resolve(json({ workspaces: [{ id: "w1", slug: "acme", name: "Acme", role: "member" }] }));
      if (url.endsWith("/workspaces/acme/members"))
        return Promise.resolve(json({ members: [
          { user_id: "u-me", email: "me@example.com", display_name: "Mən", role: "member" },
          { user_id: "u-elmar", email: "d@example.com", display_name: "Direktor", role: "owner" },
          { user_id: "u-guest", email: "g@example.com", display_name: "Qonaq", role: "guest" },
        ] }));
      if (url.endsWith("/workspaces/acme/member-requests") && method === "POST")
        return Promise.resolve(json(req({ id: "r2", box: "sent", unseen: false }), 201));
      if (url.includes("/me/member-requests/counts")) return Promise.resolve(json({ inbox_open: 1, inbox_unseen: inboxUnseen, sent_unseen: 0 }));
      if (url.includes("/me/member-requests?box=inbox")) return Promise.resolve(json({ requests: [current], next_cursor: null }));
      if (url.includes("/me/member-requests?box=sent")) return Promise.resolve(json({ requests: [], next_cursor: null }));
      if (url.endsWith("/me/member-requests/r1/seen")) return Promise.resolve(json(null, 204));
      if (url.endsWith("/me/member-requests/r1/answer")) {
        const a = body as { reply?: string; done?: boolean };
        current = { ...current, unseen: false, ...(a.reply ? { reply: a.reply, replied_at: "2026-12-14T10:00:00Z" } : {}),
          ...(a.done ? { status: "done" as const, done_at: "2026-12-14T10:00:00Z" } : {}) };
        return Promise.resolve(json(current));
      }
      if (url.endsWith("/me/member-requests/r1")) return Promise.resolve(json(current));
      if (url.includes("/me/requests")) return Promise.resolve(json({ requests: [], next_cursor: null, unseen: formsUnseen }));
      return Promise.resolve(json({ error: { code: "not_found", message: "resource not found" } }, 404));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function Where() {
  const loc = useLocation();
  return <output data-testid="where">{loc.pathname + loc.search}</output>;
}

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/requests" element={<MyRequestsPage />} />
            <Route path="/requests/m/:id" element={<MemberRequestPage />} />
          </Routes>
          <Where />
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>,
  );
}

describe("My requests: member requests (ADR-0119)", () => {
  it("shows requests sent to me first, marked new, with the inbox badge", async () => {
    renderAt("/requests");
    const tab = await screen.findByRole("tab", { name: /Mənə gələnlər/ });
    expect(tab.getAttribute("aria-selected")).toBe("true");
    await waitFor(() => { expect(tab.textContent).toContain("1"); });
    const row = (await screen.findByText("Kredit sənədləri hazırdırmı?")).closest("a");
    expect(row?.getAttribute("href")).toBe("/requests/m/r1");
    expect(row?.textContent).toContain("Kimdən: Direktor");
    expect(row?.textContent).toContain("Yeni");
  });

  it("a bare /requests opens the tab with news: form replies when the inbox has none", async () => {
    inboxUnseen = 0;
    formsUnseen = 2;
    renderAt("/requests");
    const forms = await screen.findByRole("tab", { name: /Formalar/ });
    await waitFor(() => { expect(forms.getAttribute("aria-selected")).toBe("true"); });
    expect(screen.getByRole("tab", { name: /Mənə gələnlər/ }).getAttribute("aria-selected")).toBe("false");
    // Picking the inbox by hand sticks, even though the forms still have news.
    fireEvent.click(screen.getByRole("tab", { name: /Mənə gələnlər/ }));
    await waitFor(() => { expect(screen.getByTestId("where").textContent).toBe("/requests?tab=inbox"); });
    expect(screen.getByRole("tab", { name: /Mənə gələnlər/ }).getAttribute("aria-selected")).toBe("true");
  });

  it("switches tabs with the arrow keys and keeps the tab in the URL", async () => {
    renderAt("/requests");
    const inbox = await screen.findByRole("tab", { name: /Mənə gələnlər/ });
    fireEvent.keyDown(inbox, { key: "ArrowRight" });
    await waitFor(() => { expect(screen.getByTestId("where").textContent).toBe("/requests?tab=sent"); });
    expect(await screen.findByText("Hələ tələb göndərməmisiniz.")).toBeTruthy();
  });

  it("creates a request: only members who are not me or guests can be picked", async () => {
    renderAt("/requests");
    fireEvent.click(await screen.findByRole("button", { name: /Yeni tələb yarat/ }));
    const dialog = await screen.findByRole("dialog", { name: "Yeni tələb" });
    const to = within(dialog).getByLabelText("Kimə");
    await waitFor(() => { expect(within(to).getAllByRole("option").map((o) => o.textContent)).toEqual(["Üzv seçin", "Direktor"]); });
    const send = within(dialog).getByRole("button", { name: "Göndər" });
    expect((send as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(to, { target: { value: "u-elmar" } });
    fireEvent.change(within(dialog).getByLabelText("Tələb"), { target: { value: "Hesabat nə vaxt hazır olacaq?" } });
    fireEvent.change(within(dialog).getByLabelText("Bağlı tapşırıq (istəyə bağlı)"), { target: { value: " MAH-31 " } });
    fireEvent.click(send);
    await waitFor(() => { expect(screen.getByTestId("where").textContent).toBe("/requests?tab=sent"); });
    const post = calls.find((c) => c.method === "POST" && c.url.endsWith("/workspaces/acme/member-requests"));
    expect(post?.body).toEqual({ recipient_id: "u-elmar", body: "Hesabat nə vaxt hazır olacaq?", item_key: "MAH-31" });
    expect(await screen.findByText("Tələb göndərildi")).toBeTruthy();
  });

  it("the recipient opens it (marked seen), replies, then says Bitdi", async () => {
    renderAt("/requests/m/r1");
    expect(await screen.findByText("Kredit sənədləri hazırdırmı?")).toBeTruthy();
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/r1/seen"))).toBe(true); });

    const replyBtn = screen.getByRole("button", { name: "Cavabı göndər" });
    expect((replyBtn as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Cavabınız"), { target: { value: "Sabah hazır olacaq" } });
    fireEvent.click(replyBtn);
    expect(await screen.findByText("Sabah hazır olacaq")).toBeTruthy();
    expect(calls.find((c) => c.url.endsWith("/r1/answer"))?.body).toEqual({ reply: "Sabah hazır olacaq" });

    fireEvent.click(screen.getByRole("button", { name: /Bitdi/ }));
    await waitFor(() => { expect(screen.queryByRole("button", { name: /Bitdi/ })).toBeNull(); });
    expect(calls.filter((c) => c.url.endsWith("/r1/answer")).at(-1)?.body).toEqual({ done: true });
    expect(screen.queryByRole("button", { name: "Geri götür" })).toBeNull(); // only the sender withdraws
  });

  it("the sender sees the answer and may withdraw, but not answer", async () => {
    current = req({ box: "sent", unseen: false, reply: "Hazırdır", replied_at: "2026-12-14T10:00:00Z" });
    renderAt("/requests/m/r1");
    expect(await screen.findByText("Hazırdır")).toBeTruthy();
    expect(screen.getByText("Mən cavab verdi")).toBeTruthy();
    expect(screen.queryByLabelText("Cavabınız")).toBeNull();
    expect(screen.getByRole("button", { name: "Geri götür" })).toBeTruthy();
  });
});
