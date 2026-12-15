// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { MemberRequest } from "../api/memberRequests";
import { ConfirmProvider } from "../components/confirm";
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
  timezone: "Asia/Baku",
  kind: "normal",
  tracked: true,
  due_at: "2026-12-16T05:00:00Z",
  effective_due_at: "2026-12-16T05:00:00Z",
  proposed_due_at: null,
  first_seen_at: null,
  accepted_at: null,
  confirmed_at: null,
  waiting_since: null,
  reopen_count: 0,
  overdue: false,
  late_minutes: null,
  late_reason: null,
  excused: false,
  steps: [],
  pauses: [],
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
      if (url.includes("/workspaces/acme/member-requests/stats/me")) {
        const zero = { received: 0, resolved: 0, open: 0, overdue_now: 0, on_time: 0, late: 0, excused: 0, reopened: 0, on_time_pct: null,
          response_median: null, response_avg: null, resolution_median: null, resolution_avg: null, paused_minutes: 0 };
        const mine = { ...zero, user_id: "u-me", display_name: "Mən", received: 3, resolved: 2, on_time: 2, on_time_pct: 100, resolution_median: 90 };
        return Promise.resolve(json({ from: "2031-03-01", to: "2031-03-31", timezone: "Asia/Baku", total: mine, rows: [mine] }));
      }
      if (url.includes("/me/member-requests/counts")) return Promise.resolve(json({ inbox_open: 1, inbox_unseen: inboxUnseen, sent_unseen: 0 }));
      if (url.includes("/me/member-requests?box=inbox")) return Promise.resolve(json({ requests: [current], next_cursor: null }));
      if (url.includes("/me/member-requests?box=sent")) return Promise.resolve(json({ requests: [], next_cursor: null }));
      if (url.endsWith("/workspaces/acme/member-requests/due-suggestions"))
        return Promise.resolve(json({ urgent: "2026-12-14T13:00:00Z", normal: "2026-12-16T09:00:00Z", work_hours: { start: "09:00", end: "18:00" }, timezone: "Asia/Baku" }));
      if (url.endsWith("/me/member-requests/r1/seen")) return Promise.resolve(json(null, 204));
      const step = /\/me\/member-requests\/r1\/(accept|wait|resume|confirm|reopen|due|proposal)$/.exec(url)?.[1];
      if (step) {
        const next = { accept: "accepted", wait: "waiting", resume: "accepted", confirm: "confirmed", reopen: "accepted" }[step as "accept"] as MemberRequest["status"] | undefined;
        current = { ...current, ...(next ? { status: next } : {}), steps: [...(current.steps ?? []), { action: "accepted", at: "2026-12-14T10:01:00Z", actor_id: "u-me", actor_name: "Mən", due_at: null, prev_due_at: null }] };
        return Promise.resolve(json(current));
      }
      if (url.endsWith("/me/member-requests/r1/answer")) {
        const a = body as { reply?: string; done?: boolean; late_reason?: string };
        if (a.done && current.overdue && !a.late_reason)
          return Promise.resolve(json({ error: { code: "validation_failed", message: "give a reason", field: "late_reason" } }, 422));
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
        <ConfirmProvider>
        <MemoryRouter initialEntries={[path]}>
          <Routes>
            <Route path="/requests" element={<MyRequestsPage />} />
            <Route path="/requests/m/:id" element={<MemberRequestPage />} />
          </Routes>
          <Where />
        </MemoryRouter>
        </ConfirmProvider>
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
    expect(post?.body).toEqual({ recipient_id: "u-elmar", body: "Hesabat nə vaxt hazır olacaq?", item_key: "MAH-31", kind: "normal" });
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

describe("My requests: tracking (ADR-0126)", () => {
  it("suggests the kind's deadline in Baku time and sends an edited one", async () => {
    renderAt("/requests");
    fireEvent.click(await screen.findByRole("button", { name: /Yeni tələb yarat/ }));
    const dialog = await screen.findByRole("dialog", { name: "Yeni tələb" });
    const due = within(dialog).getByLabelText<HTMLInputElement>("Son tarix");
    await waitFor(() => { expect(due.value).toBe("2026-12-16T13:00"); }); // normal: 09:00Z = 13:00 Baku
    fireEvent.change(within(dialog).getByLabelText("Növ"), { target: { value: "urgent" } });
    await waitFor(() => { expect(due.value).toBe("2026-12-14T17:00"); });
    expect(within(dialog).getByText(/iş vaxtı 09:00–18:00/)).toBeTruthy();
    fireEvent.change(due, { target: { value: "2026-12-15T11:30" } });
    fireEvent.change(within(dialog).getByLabelText("Kimə"), { target: { value: "u-elmar" } });
    fireEvent.change(within(dialog).getByLabelText("Tələb"), { target: { value: "Təcili sual" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Göndər" }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/workspaces/acme/member-requests"))).toBe(true); });
    const post = calls.find((c) => c.method === "POST" && c.url.endsWith("/workspaces/acme/member-requests"));
    expect(post?.body).toEqual({ recipient_id: "u-elmar", body: "Təcili sual", kind: "urgent", due_at: "2026-12-15T07:30:00.000Z" });
  });

  it("the recipient accepts, and the timeline shows each step to the minute", async () => {
    current = req({ steps: [{ action: "sent", at: "2026-12-14T09:00:00Z", actor_id: "u-elmar", actor_name: "Direktor", due_at: "2026-12-16T05:00:00Z", prev_due_at: null }] });
    renderAt("/requests/m/r1");
    expect(await screen.findByText(/Son tarix: 16 dek 2026, 09:00/)).toBeTruthy();
    const timeline = screen.getByRole("region", { name: "Tarixçə" });
    expect(within(timeline).getByText("14 dek 2026, 13:00")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Qəbul et" }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/r1/accept"))).toBe(true); });
    expect(await within(timeline).findByText("Qəbul edildi")).toBeTruthy();
    expect(screen.getByRole("button", { name: /Məlumat gözləyirəm/ })).toBeTruthy();
  });

  it("an overdue resolve asks for the late reason before Bitdi", async () => {
    current = req({ status: "accepted", overdue: true, unseen: false });
    renderAt("/requests/m/r1");
    expect(await screen.findByText("Gecikir")).toBeTruthy();
    const done = screen.getByRole("button", { name: /Bitdi/ });
    expect((done as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Gecikmə səbəbi"), { target: { value: "Bank gec cavab verdi" } });
    fireEvent.click(done);
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/r1/answer"))).toBe(true); });
    expect(calls.find((c) => c.url.endsWith("/r1/answer"))?.body).toEqual({ done: true, late_reason: "Bank gec cavab verdi" });
  });

  it("the sender confirms a resolved request, or reopens it after asking", async () => {
    current = req({ box: "sent", unseen: false, status: "done", done_at: "2026-12-14T10:00:00Z" });
    renderAt("/requests/m/r1");
    expect(await screen.findByRole("button", { name: /Təsdiq et/ })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Geri götür" })).toBeNull(); // resolved: part of the record
    fireEvent.click(screen.getByRole("button", { name: /Yenidən aç/ }));
    const ask = await screen.findByRole("dialog", { name: "Yenidən aç" });
    fireEvent.click(within(ask).getByRole("button", { name: "Yenidən aç" }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/r1/reopen"))).toBe(true); });
  });
  it("shows my own numbers on the Göstəricilərim tab", async () => {
    renderAt("/requests?tab=stats");
    const me = await screen.findByRole("rowheader", { name: "Mən" });
    const tr = me.closest("tr") as HTMLElement;
    expect(within(tr).getByText("1:30")).toBeTruthy();
    expect(within(tr).getByText("100 %")).toBeTruthy();
    expect(screen.queryByText("Cəmi")).toBeNull();
    expect(calls.some((c) => c.url.includes("/workspaces/acme/member-requests/stats/me?from="))).toBe(true);
    expect(calls.some((c) => /\/member-requests\/stats\?/.test(c.url))).toBe(false);
  });
});
