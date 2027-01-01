// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Item } from "../api/types";
import { Arrears } from "./Arrears";
import { ToastProvider } from "./toast";

// Made-up customer and numbers.
const item = (debt: Item["debt"]) => ({ id: "i1", number: 7, title: "Müştəri Bir", debt }) as unknown as Item;
const debt = { total: 665, months: [
  { day: "2031-10-05", amount: 65, partly: true, closed: true }, { day: "2031-11-05", amount: 600, partly: false, closed: true },
] };
let calls: { url: string; method: string | undefined; body: unknown }[] = [];

const show = (it: Item, canEdit = true) => render(
  <QueryClientProvider client={new QueryClient()}>
    <ToastProvider><Arrears ws="acme" project="PAY" item={it} canEdit={canEdit} money={(n) => `${String(n)} AZN`} /></ToastProvider>
  </QueryClientProvider>,
);

describe("Arrears (ADR-0159)", () => {
  beforeEach(() => {
    calls = [];
    vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
      calls.push({ url, method: init.method, body: init.body });
      return Promise.resolve(new Response(JSON.stringify(item(debt)), { status: 200, headers: { "Content-Type": "application/json" } }));
    }));
  });
  afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

  it("corrects one closed month on its own", async () => {
    show(item(debt));
    const inputs = screen.getAllByRole<HTMLInputElement>("textbox");
    expect(inputs.map((i) => i.value)).toEqual(["65", "600"]);
    const second = inputs[1];
    if (!second) throw new Error("no second month");
    fireEvent.change(second, { target: { value: "550,5" } });
    fireEvent.blur(second);
    await waitFor(() => { expect(calls).toHaveLength(1); });
    expect(calls[0]?.method).toBe("PUT");
    expect(calls[0]?.url).toContain("/items/7/arrears/2031-11-05");
    expect(calls[0]?.body).toBe('{"amount":550.5}');
  });
  it("sends nothing for an unchanged or unreadable amount", () => {
    show(item(debt));
    for (const value of ["65", "", "abc", "-5"]) {
      const input = screen.getAllByRole("textbox")[0];
      if (!input) throw new Error("no input");
      fireEvent.change(input, { target: { value } });
      fireEvent.blur(input);
    }
    expect(calls).toHaveLength(0);
  });
  it("is read-only for guests and absent without closed months", () => {
    show(item(debt), false);
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.getByTestId("arrears").textContent).toContain("65 AZN");
    cleanup();
    show(item({ total: 600, months: [{ day: "2031-12-05", amount: 600, partly: false, closed: false }] }));
    expect(screen.queryByTestId("arrears")).toBeNull();
  });
});
