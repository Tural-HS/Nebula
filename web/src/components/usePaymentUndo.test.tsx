// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Item } from "../api/types";
import { ToastProvider } from "./toast";
import { usePaymentUndo } from "./usePaymentUndo";

// Made-up customer and numbers.
const saved = (payment?: { event_id: number }): Item => ({
    id: "i1", key: "MAH-7", number: 7, project_id: "p1", type: { id: "t", key: "pay", name: "Ödəniş" },
    status: { id: "s1", name: "Ödənilib", category: "done" }, title: "Müştəri Bir", description: null,
    assignee_id: null, reporter_id: null, fields: { paid: true }, due_date: "2026-11-01", overdue: false, parent: null,
    subtasks: { count: 0, done: 0 }, approval: null, sla: null, version: 4, passive: false, passive_at: null,
    created_at: "2026-12-01T00:00:00Z", updated_at: "2026-12-01T00:00:00Z", payment,
  });

let calls: { method: string; url: string }[] = [];

function Probe({ item, onResult }: { item: Item; onResult: (shown: boolean) => void }) {
  const undo = usePaymentUndo("acme", "MAH");
  return <button type="button" onClick={() => { onResult(undo(item)); }}>save</button>;
}

const renderProbe = (item: Item, onResult: (shown: boolean) => void) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ToastProvider>
        <Probe item={item} onResult={onResult} />
      </ToastProvider>
    </QueryClientProvider>,
  );

beforeEach(() => {
  calls = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    calls.push({ method: init.method ?? "GET", url });
    return Promise.resolve(new Response(JSON.stringify({
      payment_event_id: 91, already_reverted: false, item: saved(), restored: ["RSK-3"], cancelled_documents: ["ETB-9"], skipped: [],
    }), { status: 200, headers: { "Content-Type": "application/json" } }));
  }));
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

describe("usePaymentUndo (ADR-0135)", () => {
  it("offers Geri al for a recorded payment and reverts that payment on the server", async () => {
    let shown: boolean | undefined;
    renderProbe(saved({ event_id: 91 }), (s) => { shown = s; });
    fireEvent.click(screen.getByText("save"));
    expect(shown).toBe(true);
    expect(screen.getByRole("status").textContent).toContain("MAH-7: ödəniş qeydə alındı");
    fireEvent.click(screen.getByRole("button", { name: "Geri al" }));
    await waitFor(() => { expect(screen.getByText(/ödəniş geri alındı · bərpa edildi: RSK-3; ləğv edildi: ETB-9/)).toBeTruthy(); });
    expect(calls).toContainEqual({ method: "POST", url: "/api/v1/workspaces/acme/projects/MAH/items/7/payments/91/undo" });
  });

  it("keeps Geri al on screen for one minute", () => {
    vi.useFakeTimers();
    try {
      renderProbe(saved({ event_id: 91 }), () => undefined);
      fireEvent.click(screen.getByText("save"));
      act(() => { vi.advanceTimersByTime(59_000); });
      expect(screen.queryByRole("button", { name: "Geri al" })).toBeTruthy();
      act(() => { vi.advanceTimersByTime(2_000); });
      expect(screen.queryByRole("button", { name: "Geri al" })).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("leaves an ordinary edit to the caller", () => {
    let shown: boolean | undefined;
    renderProbe(saved(), (s) => { shown = s; });
    fireEvent.click(screen.getByText("save"));
    expect(shown).toBe(false);
    expect(screen.queryByRole("status")).toBeNull();
  });
});
