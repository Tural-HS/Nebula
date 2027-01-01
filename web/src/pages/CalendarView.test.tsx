// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { FieldDefinition, Item } from "../api/types";
import type { Debt } from "../lib/debt";
import { tc } from "../i18n-calendar";
import { nextDues } from "../lib/calendar";
import { CalendarView } from "./CalendarView";

vi.mock("../components/toast-context", () => ({ useToast: () => vi.fn() }));

// Synthetic data only.
const item = (due: string, fields: Item["fields"], n = 1) => ({
  id: `i${String(n)}`, key: `PAY-${String(n)}`, number: n, title: "Ada Synthetic", due_date: due, overdue: true, assignee_id: null,
  status: { id: "s", name: "Gecikir", category: "in_progress" }, fields,
}) as unknown as Item;
const cycle = { enabled: true, due_day_field: "pay_day", due_start_field: "loan", paid_field: "paid" };
const days = (it: Item, c = cycle, today = "2031-12-22") => [...nextDues([it], c, "2031-12-01", "2032-01-04", today).keys()];

describe("nextDues (ADR-0148)", () => {
  it("shows the payment day after an unpaid month", () => {
    expect(days(item("2031-11-25", { pay_day: "2031-01-25" }))).toEqual(["2031-12-25"]);
  });
  it("falls back to the start date and clamps to the month", () => {
    expect(days(item("2031-11-30", { loan: "2031-06-30" }))).toEqual(["2031-12-30"]);
    const feb = nextDues([item("2031-01-31", { loan: "2030-06-30" }), item("2031-01-31", { loan: "2030-05-31" }, 2)], cycle, "2031-02-01", "2031-02-28", "2031-02-10");
    expect(feb.get("2031-02-28")?.length).toBe(2);
  });
  it("shows only the visible one of several missed months, and the coming month", () => {
    expect(days(item("2031-10-02", { pay_day: "2031-01-02" }))).toEqual(["2031-12-02", "2032-01-02"]);
  });
  it("expects every active item in the twelve months after this one", () => {
    const year = (it: Item, c: object = {}) => [...nextDues([it], { ...cycle, ...c }, "2031-12-01", "2033-12-31", "2031-12-22").values()].flat();
    const paid = { ...item("2031-12-31", { pay_day: "2031-01-31", paid: true, sent: true, monthly: 5 }), overdue: false, status: { id: "d", name: "Done", category: "done" } } as Item;
    const all = year(paid, { include_closed: true, clear_fields: ["paid", "sent"] });
    expect(all.map((n) => n.day)).toEqual(["2032-01-31", "2032-02-29", "2032-03-31", "2032-04-30", "2032-05-31", "2032-06-30",
      "2032-07-31", "2032-08-31", "2032-09-30", "2032-10-31", "2032-11-30", "2032-12-31"]);
    // As the cycle will reset it: open, unpaid, its other values kept.
    expect(all.every((n) => n.planned && n.item.status.category === "todo")).toBe(true);
    expect(all[0]?.item.fields).toEqual({ pay_day: "2031-01-31", monthly: 5 });
    // Paid but not closed by a rule: nothing is owed, so nothing is late.
    expect(year(item("2031-11-25", { pay_day: "2031-01-25", paid: true })).some((n) => n.item.overdue)).toBe(false);
    expect(year(paid)).toEqual([]); // the cycle leaves closed items alone
    expect(year({ ...paid, passive: true }, { include_closed: true })).toEqual([]);
    expect(year({ ...paid, status: { ...paid.status, category: "canceled" } }, { include_closed: true })).toEqual([]);
  });
  it("adds nothing this month for paid items or items due in it, and nothing without the cycle", () => {
    expect(days(item("2031-11-25", { pay_day: "2031-01-25", paid: true }))).toEqual([]);
    expect(days(item("2031-12-20", { pay_day: "2031-01-20" }))).toEqual([]);
    expect(days(item("2031-11-25", { pay_day: "2031-01-25" }), { ...cycle, enabled: false })).toEqual([]);
  });
});

describe("CalendarView", () => {
  const late = item("2031-11-25", { pay_day: "2031-01-25", monthly: 1315, balance: 665 });
  const november = { day: "2031-11-25", amount: 665, partly: true, closed: true };
  let debt: Debt = { total: 665, months: [november] };
  beforeEach(() => {
    debt = { total: 665, months: [november] };
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      const body = url.includes("/cycle") ? cycle
        : url.includes("/rules") ? { report: { plan_field: "monthly", remaining_field: "balance" } }
        : url.includes("/items") ? { items: url.includes("due=overdue") ? [{ ...late, debt }] : [], next_cursor: null }
        : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
  });
  afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

  it.each([false, true])("shows the next payment day as a card that opens the item (phone: %s)", async (compact) => {
    const onOpen = vi.fn();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today="2031-12-22" onMonth={vi.fn()} members={new Map()} canEdit compact={compact} onOpen={onOpen} />
      </QueryClientProvider>,
    );
    const card = await screen.findByTestId("calendar-next");
    if (!compact) expect(card.closest("[data-day]")?.getAttribute("data-day")).toBe("2031-12-25");
    // Looks like any other card; what it stands for is in the tooltip.
    expect(card.textContent).toMatch(/1.?315/);
    const title = card.closest("button")?.title ?? "";
    expect(title).toMatch(/1.?315/);
    expect(title).toContain("665");
    // The overdue strips carry what is owed so far (the agenda has none).
    if (!compact) expect(screen.getAllByTestId("calendar-late-amount").every((s) => s.textContent === "665")).toBe(true);
    fireEvent.click(card);
    expect(onOpen).toHaveBeenCalledWith(1);
  });

  it("adds up two unpaid months and explains them on hover (ADR-0157)", async () => {
    debt = { total: 1980, months: [november, { day: "2031-12-25", amount: 1315, partly: false, closed: false }] };
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today="2031-12-26" onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    const card = await screen.findByTestId("calendar-next");
    // 665 left of November and all of December's 1315, on the card and the strips alike.
    for (const el of [card, ...screen.getAllByTestId("calendar-late")]) expect(el.textContent).toMatch(/1.?980 · 2/);
    expect(screen.queryByRole("tooltip")).toBeNull();
    const button = card.closest("button");
    if (!button?.parentElement) throw new Error("no card button");
    expect(button.title).toBe(""); // one note, not two
    expect(button.getAttribute("aria-label")).toMatch(/1.?980/);
    fireEvent.pointerEnter(button.parentElement);
    const note = screen.getByRole("tooltip");
    expect(note.textContent).toMatch(/665/);
    expect(note.textContent).toMatch(/1.?315/);
    expect(note.textContent).toMatch(/1.?980/);
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it.each([["2031-12-25", null], ["2031-12-26", "true"]])("turns red only once the day has passed unpaid (today: %s)", async (today, overdue) => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today={today} onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    const card = await screen.findByTestId("calendar-next");
    expect(card.getAttribute("data-overdue")).toBe(overdue);
    expect(card.className.includes("bg-red-100")).toBe(overdue !== null);
    expect(card.className.includes("bg-white")).toBe(overdue === null);
  });

  it("shows the next month when the table's \"this month\" filter came along", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      asked.push(url);
      const range = url.includes("due_from=") && !url.includes("due=month");
      const body = url.includes("/items") ? { items: range ? [{ ...item("2032-01-15", {}), overdue: false }] : [], next_cursor: null } : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "", due: "month" }} month="2032-01" today="2031-12-22" onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    const card = await screen.findByTestId("calendar-item");
    expect(card.closest("[data-day]")?.getAttribute("data-day")).toBe("2032-01-15");
    expect(asked.some((u) => u.includes("due_from=2031-12-29"))).toBe(true);
  });

  // Late since 25 November: 15, 27, 30 and 31 days.
  it.each([["2031-12-10", "1"], ["2031-12-22", "2"], ["2031-12-25", "2"], ["2031-12-26", "3"]])("colours the next card's dot by how late the customer is (today: %s)", async (today, band) => {
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today={today} onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    const dot = within(await screen.findByTestId("calendar-next")).getByTestId("calendar-dot");
    expect(dot.getAttribute("data-late")).toBe(band);
    expect(dot.className).toContain({ 1: "bg-yellow", 2: "bg-orange", 3: "bg-red" }[band]);
  });

  it("shows the amount on every unpaid card and not on paid or closed ones", async () => {
    const pay = { pay_day: "2031-01-24", monthly: 420 };
    const due = [
      { ...item("2031-12-24", pay, 2), overdue: false },
      { ...item("2031-12-24", { ...pay, paid: true }, 3), overdue: false },
      { ...item("2031-12-24", pay, 4), overdue: false, status: { id: "d", name: "Done", category: "done" } },
    ];
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      const body = url.includes("/cycle") ? cycle
        : url.includes("/rules") ? { report: { plan_field: "monthly", remaining_field: "balance" } }
        : url.includes("/items") ? { items: url.includes("due_from") ? due : [], next_cursor: null }
        : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today="2031-12-22" onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    await screen.findByTestId("calendar-amount");
    const cards = screen.getAllByTestId("calendar-item");
    expect(cards.map((c) => c.textContent.includes("420"))).toEqual([true, false, false]);
    // Nothing late here: the dots keep the status colour.
    expect(cards.every((c) => within(c).getByTestId("calendar-dot").getAttribute("data-late") === null)).toBe(true);
  });

  it.each([[134, 4], [82, 2], [60, 1], [400, 7]])("shows as many entries as a %spx day holds, open ones first (ADR-0158)", async (height, lines) => {
    vi.stubGlobal("ResizeObserver", class { observe() { /* sized once */ } disconnect() { /* nothing to stop */ } });
    const size = vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(height * 5); // December 2031: five weeks
    const many = Array.from({ length: 7 }, (_, n) => ({
      ...item("2031-12-10", {}, n + 1), overdue: false, title: `Customer ${String(n + 1)}`,
      status: n === 6 ? { id: "t", name: "Open", category: "todo" } : { id: "d", name: "Done", category: "done" },
    }) as unknown as Item);
    vi.stubGlobal("fetch", vi.fn((url: string) => Promise.resolve(new Response(
      JSON.stringify(url.includes("/items") ? { items: url.includes("due_from") ? many : [], next_cursor: null } : {}),
      { status: 200, headers: { "Content-Type": "application/json" } },
    ))));
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" today="2031-12-22" onMonth={vi.fn()} members={new Map()} canEdit compact={false} onOpen={vi.fn()} />
      </QueryClientProvider>,
    );
    await screen.findAllByText(lines === 1 ? "+7 daha" : "Customer 7");
    const cards = screen.queryAllByTestId("calendar-item");
    // "+n" takes one of the lines, unless everything fits.
    const shown = lines >= many.length ? many.length : lines - 1;
    expect(cards.length).toBe(shown);
    if (shown > 0) expect(cards[0]?.textContent).toContain("Customer 7");
    expect(screen.queryByText(/^\+\d+ daha$/)?.textContent).toBe(shown < many.length ? `+${String(many.length - shown)} daha` : undefined);
    size.mockRestore();
  });

  it.each([false, true])("shows a closed month from its snapshot, not the cards still on it (ADR-0162, phone: %s)", async (compact) => {
    debt = { total: 1980, months: [november, { day: "2031-12-25", amount: 1315, partly: false, closed: false }] };
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      const rows = [1, 2].map((n) => ({ number: n, title: `Ada ${String(n)}`, status_id: "s", status_name: "Open", assignee_id: null, fields: { pay_day: "2031-01-25", monthly: 1315, balance: n === 1 ? 665 : 0, paid: n !== 1 } }));
      const body = url.includes("/closes/2031-11") ? { close: {}, items: rows }
        : url.includes("/closes") ? { closes: [{ period: "2031-11" }] }
        : url.includes("/cycle") ? cycle
        : url.includes("/rules") ? { report: { plan_field: "monthly", remaining_field: "balance" } }
        : url.includes("/items") ? { items: url.includes("due=none") ? [] : [{ ...late, debt }], next_cursor: null } : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
    const onOpen = vi.fn();
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-11" today="2031-12-26" onMonth={vi.fn()} members={new Map()} canEdit compact={compact} onOpen={onOpen} />
      </QueryClientProvider>,
    );
    const lines = await screen.findAllByTestId(compact ? "week-card" : "calendar-closed");
    expect(lines.map((l) => l.dataset.state)).toEqual(["partly", "paid"]);
    expect(lines[0]?.textContent).toMatch(/Ada 1.*665/);
    expect(screen.queryByTestId("calendar-item")).toBeNull();
    expect(screen.getByTestId("calendar-week-sum").textContent).toMatch(/2.?630.*1.?965.*665/);
    expect(screen.getAllByRole("status").some((el) => el.textContent.includes("2031"))).toBe(true);
    // The whole debt: written on the phone card, in the note of the line.
    if (compact) expect(screen.getByTestId("week-debt").textContent).toMatch(/1.?980/);
    fireEvent.pointerEnter(lines[0]?.parentElement as HTMLElement);
    expect(screen.getByRole("tooltip").textContent).toMatch(/1.?980/);
    fireEvent.click(lines[1] as HTMLElement);
    expect(onOpen).toHaveBeenCalledWith(2);
  });

  it("shows a closed week from the month's snapshot, with every column (ADR-0161)", async () => {
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      const rows = [1, 2, 3].map((n) => ({ number: n, title: `Ada ${String(n)}`, status_id: "s", status_name: "Open", assignee_id: null, fields: { pay_day: "2031-01-25", monthly: 1315, balance: n === 1 ? 665 : 0, paid: n !== 1, phone: "000 00 00" } }));
      const body = url.includes("/closes/2031-11") ? { close: {}, items: rows }
        : url.includes("/closes") ? { closes: [{ period: "2031-11" }] }
        : url.includes("/cycle") ? cycle
        : url.includes("/rules") ? { report: { plan_field: "monthly", remaining_field: "balance" } }
        : url.includes("/items") ? { items: [], next_cursor: null } : {};
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
    const onOpen = vi.fn();
    const onWeek = vi.fn();
    const field = (key: string, name: string, type: string) => ({ id: key, key, name, type, options: {}, archived: false }) as unknown as FieldDefinition;
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CalendarView ws="acme" project="PAY" filters={{ q: "", assignee: "" }} month="2031-12" week="2031-11-26" today="2031-12-26" detailFields={[field("phone", "Phone", "text"), field("sent", "Sent", "boolean")]}
          onMonth={vi.fn()} onWeek={onWeek} members={new Map()} canEdit compact={false} onOpen={onOpen} />
      </QueryClientProvider>,
    );
    const cards = await screen.findAllByTestId("week-card");
    expect(cards.map((c) => c.dataset.state)).toEqual(["partly", "paid", "paid"]);
    expect(cards[0]?.textContent).toMatch(/Ada 1.*650.*665.*Phone.*000 00 00.*Sent/);
    expect(cards[2]?.textContent).not.toContain("000 00 00"); // two lines only, until the day is opened
    const day = cards[0]?.closest("section");
    if (!day) throw new Error("no day");
    fireEvent.click(within(day).getByRole("button", { expanded: false }));
    expect(screen.getAllByTestId("week-card")[2]?.textContent).toContain("000 00 00");
    expect(screen.getByRole("status").textContent).toContain("2031");
    fireEvent.click(cards[0] as HTMLElement);
    expect(onOpen).toHaveBeenCalledWith(1);
    fireEvent.click(screen.getByRole("button", { name: tc.prevWeek }));
    expect(onWeek).toHaveBeenCalledWith("2031-11-17");
  });
});
