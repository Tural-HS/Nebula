// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { tdoc } from "../i18n-documents";
import { NewLetterButton } from "./NewLetter";
import { ToastProvider } from "./toast";

// Made-up titles and numbers.
let blanks: unknown[] = [];
let calls: { method: string; url: string; body?: unknown }[] = [];
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  calls = [];
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    calls.push({ method, url, body: init.body });
    if (method === "GET" && url.endsWith("/letter-blanks")) return Promise.resolve(json({ blanks, pdf_enabled: true }));
    if (method === "POST" && url.endsWith("/letters")) {
      return Promise.resolve(json({ key: "RST-40", number: 40, title: "Bank MMC", fields: { reg_out_no: 105 } }, 201));
    }
    return Promise.resolve(json({}, 404));
  }));
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function setup(onCreated = vi.fn()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <NewLetterButton ws="acme" project="RST" onCreated={onCreated} />
      </ToastProvider>
    </QueryClientProvider>,
  );
  return onCreated;
}

describe("NewLetterButton", () => {
  it("is not shown without a letterhead", async () => {
    blanks = [];
    setup();
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/RST/letter-blanks"))).toBe(true); });
    expect(screen.queryByRole("button", { name: tdoc.newLetter })).toBeNull();
  });

  it("creates a letter with the next number and opens it", async () => {
    blanks = [{ template_id: "blank", name: "Məktub blankı", type_key: "geden", number_field: "reg_out_no" }];
    const onCreated = setup();
    fireEvent.click(await screen.findByRole("button", { name: tdoc.newLetter }));
    fireEvent.change(screen.getByLabelText(tdoc.letterTitle), { target: { value: "  Bank MMC " } });
    fireEvent.click(screen.getByRole("button", { name: tdoc.letterCreate }));
    await waitFor(() => { expect(onCreated).toHaveBeenCalledWith(expect.objectContaining({ key: "RST-40" })); });
    const post = calls.find((c) => c.method === "POST");
    expect(post?.url).toMatch(/\/workspaces\/acme\/projects\/RST\/letters$/);
    expect(JSON.parse(String(post?.body))).toEqual({ template_id: "blank", title: "Bank MMC" });
    expect(await screen.findByText(tdoc.letterCreated("RST-40", "105"))).toBeTruthy();
  });
});
