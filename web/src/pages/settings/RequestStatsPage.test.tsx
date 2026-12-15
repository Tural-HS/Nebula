// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { RequestStatsRow, StatsRequest } from "../../api/requestStats";
import { ToastContext } from "../../components/toast-context";
import { RequestStatsPage } from "./RequestStatsPage";

vi.mock("./SettingsLayout", () => ({
  SettingsLayout: ({ children }: { children: (ws: string) => ReactNode }) => <main>{children("acme")}</main>,
  Card: ({ children, label }: { children: ReactNode; label?: string }) => <section aria-label={label}>{children}</section>,
}));

// Synthetic data only.
const row = (id: string, name: string, patch: Partial<RequestStatsRow> = {}): RequestStatsRow => ({
  user_id: id, display_name: name, received: 0, resolved: 0, open: 0, overdue_now: 0, on_time: 0, late: 0, excused: 0,
  reopened: 0, on_time_pct: null, response_median: null, response_avg: null, resolution_median: null, resolution_avg: null,
  paused_minutes: 0, pauses: 0, response_in_norm: 0, response_measured: 0, response_pct: null, quality_pct: null, score: null, ...patch,
});
const request: StatsRequest = {
  id: "r1", sender: { id: "a", display_name: "Alice" }, recipient: { id: "b", display_name: "Bob" }, kind: "urgent",
  status: "done", created_at: "2031-03-03T06:00:00Z", due_at: "2031-03-03T10:00:00Z", effective_due_at: "2031-03-03T10:00:00Z",
  first_seen_at: "2031-03-03T06:10:00Z", accepted_at: "2031-03-03T06:30:00Z", done_at: "2031-03-03T12:00:00Z", confirmed_at: null,
  response_minutes: 30, resolution_minutes: 360, paused_minutes: 0, overdue: false, late_minutes: 120, late_reason: "waited for data",
  excused: false, reopen_count: 0, party: false,
  steps: [{ action: "sent", at: "2031-03-03T06:00:00Z", actor_id: "a", actor_name: "Alice", due_at: "2031-03-03T10:00:00Z", prev_due_at: null }],
  pauses: [],
};

const settings = { on_time_weight: 60, response_weight: 20, quality_weight: 20, urgent_response_min: 30, normal_response_min: 120 };
let calls: { method: string; url: string; body: unknown }[];
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  calls = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    calls.push({ method, url, body: init?.body ? JSON.parse(init.body as string) as unknown : null });
    if (method === "POST") return Promise.resolve(new Response(null, { status: 204 }));
    if (url.endsWith("/score-settings")) {
      return Promise.resolve(json(method === "PUT" ? JSON.parse(init?.body as string) as unknown : settings));
    }
    if (url.includes("/stats/users/")) return Promise.resolve(json({ requests: [request] }));
    if (url.includes("/member-requests/stats")) {
      return Promise.resolve(json({
        from: "2031-03-01", to: "2031-03-31", timezone: "Asia/Baku",
        total: row("", "", { received: 5, resolved: 3, on_time_pct: 66.667 }),
        rows: [
          row("a", "Alice", { received: 6, resolved: 6, on_time_pct: 100, response_median: 75, response_pct: 50, quality_pct: 100, score: 90, pauses: 2, paused_minutes: 95 }),
          row("b", "Bob", { received: 4, resolved: 3, on_time_pct: 50, response_median: 30 }),
        ],
        score_settings: settings, min_resolved: 5,
      }));
    }
    if (url.endsWith("/workspaces/acme")) return Promise.resolve(json({ id: "w", slug: "acme", name: "Acme", role: "admin", timezone: "Asia/Baku" }));
    return Promise.resolve(json({}));
  }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ToastContext value={() => undefined}>
        <MemoryRouter><RequestStatsPage /></MemoryRouter>
      </ToastContext>
    </QueryClientProvider>,
  );
}

const names = () => screen.getAllByRole("rowheader").map((c) => c.textContent);

describe("RequestStatsPage", () => {
  it("shows one row per member with totals, and sorts by a header", async () => {
    renderPage();
    await screen.findByRole("button", { name: "Bob" });
    expect(names()).toEqual(["Alice", "Bob", "Cəmi"]);
    const bob = screen.getByRole("button", { name: "Bob" }).closest("tr");
    expect(bob).not.toBeNull();
    expect(within(bob as HTMLElement).getByText("0:30")).toBeTruthy();
    const header = screen.getByRole("columnheader", { name: /Vaxtında həll %/ });
    fireEvent.click(within(header).getByRole("button"));
    expect(header.getAttribute("aria-sort")).toBe("descending");
    expect(names()).toEqual(["Alice", "Bob", "Cəmi"]);
    fireEvent.click(within(header).getByRole("button"));
    expect(header.getAttribute("aria-sort")).toBe("ascending");
    expect(names()).toEqual(["Bob", "Alice", "Cəmi"]);
    // The score: Alice's with its parts, too little data for Bob; admins see the waits.
    const alice = screen.getByRole("button", { name: "Alice" }).closest("tr") as HTMLElement;
    const score = alice.querySelector("[data-col=score]");
    expect(score?.textContent).toBe("90 %");
    expect(score?.getAttribute("title")).toBe("Vaxtında 100 % · reaksiya normada 50 % · keyfiyyət 100 %");
    expect(alice.querySelector("[data-col=paused_minutes]")?.textContent).toBe("1:35");
    expect(alice.querySelector("[data-col=paused_minutes]")?.getAttribute("title")).toBe("2 fasilə");
    expect((bob as HTMLElement).querySelector("[data-col=score]")?.textContent).toBe("az məlumat");
    // The default period is this month, sent as from/to.
    expect(calls.some((c) => /\/member-requests\/stats\?from=\d{4}-\d{2}-01&to=/.test(c.url))).toBe(true);
  });

  it("opens a member's requests with the timeline and excuses a late one", async () => {
    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: "Bob" }));
    const list = await screen.findByRole("region", { name: "Bob: tələblər" });
    expect(await within(list).findByText("Alice → Bob")).toBeTruthy();
    expect(within(list).getByText(/2:00 gecikmə/)).toBeTruthy();
    expect(within(list).getByText("Göndərildi", { selector: "[data-step] span" })).toBeTruthy();
    expect(within(list).queryByRole("link", { name: "Tələbi aç" })).toBeNull();
    fireEvent.click(within(list).getByRole("button", { name: "Üzrlü say" }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST")).toBe(true); });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.url).toMatch(/\/workspaces\/acme\/member-requests\/r1\/excuse$/);
    expect(post?.body).toEqual({ excused: true });
  });

  it("switches to a custom range", async () => {
    renderPage();
    await screen.findByRole("button", { name: "Bob" });
    fireEvent.change(screen.getByLabelText("Dövr"), { target: { value: "custom" } });
    fireEvent.change(screen.getByLabelText("Başlanğıc"), { target: { value: "2031-01-05" } });
    await waitFor(() => { expect(calls.some((c) => c.url.includes("from=2031-01-05"))).toBe(true); });
  });

  it("admins change the score weights only when they add up to 100", async () => {
    renderPage();
    const card = await screen.findByRole("region", { name: "Ümumi bal" });
    const onTime = await within(card).findByLabelText("Vaxtında həll, %");
    const save = within(card).getByRole("button", { name: "Yadda saxla" });
    fireEvent.change(onTime, { target: { value: "50" } });
    expect(within(card).getByText("Çəkilərin cəmi: 90 (100 olmalıdır)")).toBeTruthy();
    expect((save as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(within(card).getByLabelText("Keyfiyyət, %"), { target: { value: "30" } });
    fireEvent.change(within(card).getByLabelText("Təcili: reaksiya norması (iş dəqiqəsi)"), { target: { value: "45" } });
    fireEvent.click(save);
    await waitFor(() => { expect(calls.some((c) => c.method === "PUT")).toBe(true); });
    expect(calls.find((c) => c.method === "PUT")?.body).toEqual({
      on_time_weight: 50, response_weight: 20, quality_weight: 30, urgent_response_min: 45, normal_response_min: 120,
    });
  });
});
