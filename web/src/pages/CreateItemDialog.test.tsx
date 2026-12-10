// @vitest-environment jsdom
// The create form asks for a lease's additional drivers (ADR-0099).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "../components/toast";
import { tdoc } from "../i18n-documents";
import { CreateItemDialog } from "./CreateItemDialog";

let calls: { method: string; url: string; body?: unknown }[] = [];
let holderTypes: { key: string; name: string; form_fields: string[] }[] = [];
let created = 0;

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

const types = [
  { id: "t1", key: "lizinq", name: "Lizinq", icon: null, workflow_id: "w", statuses: [], card_only: false, fields: [] },
  { id: "t2", key: "surucu", name: "Sürücü", icon: null, workflow_id: "w2", statuses: [], card_only: true,
    fields: [{ key: "phone", required: false, position: 1 }, { key: "dl_number", required: false, position: 2 }] },
];

beforeEach(() => {
  calls = [];
  created = 0;
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      const method = init.method ?? "GET";
      calls.push({ method, url, body: init.body });
      if (url.endsWith("/document-holders")) return Promise.resolve(json({ holder_types: holderTypes }));
      if (url.endsWith("/item-types")) return Promise.resolve(json({ item_types: types }));
      if (url.endsWith("/fields")) return Promise.resolve(json({ fields: [
        { id: "f-phone", key: "phone", name: "Telefon", type: "text", options: {}, archived: false },
        { id: "f-dl", key: "dl_number", name: "Vəsiqə №", type: "text", options: {}, archived: false },
      ] }));
      if (url.endsWith("/members")) return Promise.resolve(json({ members: [] }));
      if (method === "POST" && url.endsWith("/projects/REY/items")) {
        created++;
        return Promise.resolve(json({ id: `i${String(created)}`, key: `REY-${String(created)}`, number: created }, 201));
      }
      return Promise.resolve(json({}));
    }),
  );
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
        <CreateItemDialog ws="fintez" project="REY" open onClose={() => undefined} onCreated={onCreated} defaultType="lizinq" withDue={false} />
      </ToastProvider>
    </QueryClientProvider>,
  );
  return onCreated;
}

const posts = () => calls.filter((c) => c.method === "POST").map((c) => JSON.parse(String(c.body)) as Record<string, unknown>);

describe("CreateItemDialog drivers question", () => {
  it("must be answered; Bəli creates the lease, then each driver under it", async () => {
    holderTypes = [{ key: "surucu", name: "Sürücü", form_fields: ["dl_number"] }];
    const onCreated = setup();
    await screen.findByText(tdoc.askHolders("sürücü"));
    fireEvent.change(screen.getByLabelText(/Başlıq|Title/), { target: { value: "Müştəri Bir" } });
    fireEvent.submit(screen.getByRole("button", { name: /Yarat|Create/ }).closest("form") as HTMLFormElement);
    expect(await screen.findByText(tdoc.answerRequired)).toBeTruthy();
    expect(posts()).toHaveLength(0);

    fireEvent.click(screen.getByLabelText(tdoc.answerYes));
    fireEvent.change(screen.getByLabelText(tdoc.driverName), { target: { value: "Sürücü İki" } });
    fireEvent.click(screen.getByRole("button", { name: tdoc.addAnother }));
    expect(screen.getAllByTestId("holder-draft")).toHaveLength(2);
    fireEvent.click(screen.getAllByRole("button", { name: tdoc.removeHolderForm })[1] as HTMLElement);
    fireEvent.submit(screen.getByRole("button", { name: /Yarat|Create/ }).closest("form") as HTMLFormElement);

    await waitFor(() => { expect(onCreated).toHaveBeenCalled(); });
    const [lease, driver] = posts();
    expect(lease).toMatchObject({ title: "Müştəri Bir", type: "lizinq" });
    expect(driver).toMatchObject({ title: "Sürücü İki", type: "surucu", parent: 1 });
    expect(posts()).toHaveLength(2);
  });

  it("Xeyr creates the lease only", async () => {
    holderTypes = [{ key: "surucu", name: "Sürücü", form_fields: ["dl_number"] }];
    const onCreated = setup();
    await screen.findByText(tdoc.askHolders("sürücü"));
    fireEvent.change(screen.getByLabelText(/Başlıq|Title/), { target: { value: "Müştəri Üç" } });
    fireEvent.click(screen.getByLabelText(tdoc.answerNo));
    fireEvent.submit(screen.getByRole("button", { name: /Yarat|Create/ }).closest("form") as HTMLFormElement);
    await waitFor(() => { expect(onCreated).toHaveBeenCalled(); });
    expect(posts()).toHaveLength(1);
  });

  it("a driver is asked what its documents print: no phone (ADR-0101)", async () => {
    holderTypes = [{ key: "surucu", name: "Sürücü", form_fields: ["dl_number"] }];
    setup();
    await screen.findByText(tdoc.askHolders("sürücü"));
    fireEvent.click(screen.getByLabelText(tdoc.answerYes));
    expect(screen.getByLabelText("Vəsiqə №")).toBeTruthy();
    expect(screen.queryByLabelText("Telefon")).toBeNull();
  });

  it("projects without holders are not asked", async () => {
    holderTypes = [];
    setup();
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/document-holders"))).toBe(true); });
    expect(screen.queryByText(tdoc.askHolders("sürücü"))).toBeNull();
  });
});
