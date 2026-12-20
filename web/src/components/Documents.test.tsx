// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { DocumentInfo } from "../api/documents";
import type { Item } from "../api/types";
import { tdoc } from "../i18n-documents";
import { DocumentsSection } from "./Documents";
import { ConfirmProvider } from "./confirm";
import { ToastProvider } from "./toast";

// Made-up people and numbers.
const item = (patch: Partial<Item> = {}): Item =>
  ({
    id: "i1", key: "REY-7", number: 7, project_id: "p1", type: { id: "t", key: "lease", name: "Lizinq" },
    status: { id: "s1", name: "Aktiv", category: "todo" }, title: "Müştəri Bir", description: null,
    assignee_id: null, reporter_id: null, fields: {}, due_date: null, overdue: false, parent: null,
    subtasks: { count: 1, done: 0 }, approval: null, sla: null, version: 3,
    created_at: "2026-12-01T00:00:00Z", updated_at: "2026-12-01T00:00:00Z", ...patch,
  });

const sourceInfo: DocumentInfo = {
  templates: [{ id: "tpl", name: "Etibarnamə", project: "ETB", holder_type: "Sürücü", holder_type_key: "driver",
    holder_form_fields: ["dl_number"] }],
  holders: [
    { number: 8, key: "REY-8", title: "Sürücü İki", status: { id: "d1", name: "Aktiv", category: "todo" }, version: 2 },
    { number: 9, key: "REY-9", title: "Sürücü Üç", status: { id: "dx", name: "Ləğv", category: "canceled" }, version: 4 },
  ],
  issued: [{ key: "ETB-1", title: "Sürücü İki", status: { id: "x", name: "Qüvvədədir", category: "in_progress" }, start: "2026-12-08", end: "2027-01-08", created_at: "2026-12-08T10:00:00Z", signed_allowed: false, holder: 8, doc_number: "ETL-3", issued_by: { auto: true, user: null, rule: "MAH: Tamamlandı olanda etibarnamə", trigger: "Nazira" } }],
  document: null,
  sources: [],
  pdf_enabled: false,
};

const docInfo = (signed: boolean, pdf = false): DocumentInfo => ({
  templates: [], holders: [], issued: [], sources: [], pdf_enabled: pdf,
  document: { template_id: "tpl", template: "Etibarnamə", archived: false, source: "REY-7", holder: "REY-8", renewed_from: null,
    renewed_by: null, signatures: 1, uploaded_status_id: "active", signed_allowed: signed, signed_blocking: signed ? undefined : "no approval", doc_number: "ETL-5", issued_by: { auto: false, user: "Elmar", rule: null, trigger: null } },
});

let info: DocumentInfo = sourceInfo;
let calls: { method: string; url: string; body?: unknown }[] = [];

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  calls = [];
  // jsdom lays nothing out.
  vi.stubGlobal("ResizeObserver", class { observe() { /* nothing to observe */ } disconnect() { /* nothing */ } });
  // jsdom has no object URLs.
  URL.createObjectURL = vi.fn(() => "blob:preview");
  URL.revokeObjectURL = vi.fn();
  // jsdom has no modal dialogs (the confirmation).
  HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) { this.open = true; };
  HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) { this.open = false; };
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string, init: RequestInit = {}) => {
      const method = init.method ?? "GET";
      calls.push({ method, url, body: init.body });
      if (method === "GET" && url.endsWith("/documents")) return Promise.resolve(json(info));
      if (method === "GET" && url.endsWith("/item-types")) {
        return Promise.resolve(json({ item_types: [{ id: "t-d", key: "driver", name: "Sürücü", icon: null, workflow_id: "w", card_only: true,
          fields: [{ key: "phone", required: false, position: 1 }, { key: "dl_number", required: false, position: 2 }],
          statuses: [{ id: "d1", name: "Aktiv", category: "todo" }, { id: "dx", name: "Ləğv", category: "canceled" }] }] }));
      }
      if (method === "PATCH" && url.endsWith("/items/8")) return Promise.resolve(json(item({ key: "REY-8", number: 8, version: 3 })));
      if (method === "GET" && url.endsWith("/fields")) return Promise.resolve(json({ fields: [
        { id: "f1", key: "dl_number", name: "Vəsiqə №", type: "text", options: {}, archived: false },
        { id: "f2", key: "phone", name: "Telefon", type: "text", options: {}, archived: false },
      ] }));
      if (method === "GET" && url.endsWith("/documents/preview")) {
        return Promise.resolve(new Response(new Blob(["%PDF-1.7"], { type: "application/pdf" }), { status: 200, headers: { "Content-Type": "application/pdf" } }));
      }
      if (method === "POST" && url.endsWith("/documents/render")) {
        return Promise.resolve(json({ id: "att1", filename: "Etibarnamə ETB-1 (imzalı).pdf", content_type: "application/pdf", size: 8 }, 201));
      }
      if (method === "GET" && url.includes("/attachments/att1/content")) {
        return Promise.resolve(new Response(new Blob(["%PDF-1.7"]), { status: 200 }));
      }
      if (method === "POST" && url.endsWith("/documents")) {
        return Promise.resolve(json({ item: item({ key: "ETB-2", number: 2 }), draft: null,
          draft_error: { code: "missing_values", message: "x", missing: ["field.dl_number"] } }, 201));
      }
      return Promise.resolve(json({}, 404));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

let saved: (string | null)[] = [];
const onSaveDescription = (d: string | null) => { saved.push(d); return Promise.resolve(true); };

function setup(it: Item, canEdit = true) {
  saved = [];
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <MemoryRouter>
      <QueryClientProvider client={qc}>
        <ToastProvider>
          <ConfirmProvider>
            <DocumentsSection ws="acme" project={it.key.split("-")[0] ?? ""} item={it} canEdit={canEdit} onSaveDescription={onSaveDescription} />
          </ConfirmProvider>
        </ToastProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  );
}

describe("DocumentsSection", () => {
  it("on a lease: lists drivers and issued documents, issues for the chosen driver", async () => {
    info = sourceInfo;
    setup(item());
    await screen.findByText(tdoc.driversHeading);
    expect(screen.getByText("08.12.2026 – 08.01.2027")).toBeTruthy();
    fireEvent.change(screen.getByLabelText(tdoc.holderLabel), { target: { value: "8" } });
    fireEvent.click(screen.getByRole("button", { name: tdoc.issue("Etibarnamə") }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/items/7/documents"))).toBe(true); });
    const post = calls.find((c) => c.method === "POST" && c.url.endsWith("/items/7/documents"));
    expect(JSON.parse(String(post?.body))).toEqual({ template_id: "tpl", holder: 8 });
    // The draft could not be made: the person is told which value is missing, by its name.
    await screen.findByText(tdoc.missing("Vəsiqə №"));
  });

  it("drivers block: the customer and each driver with their latest document; a removed driver is dimmed", async () => {
    info = sourceInfo;
    setup(item());
    const block = await screen.findByTestId("drivers-block");
    expect(block.textContent).toContain("Müştəri Bir");
    expect(block.textContent).toContain(tdoc.noDocument); // the customer has none yet
    expect(block.textContent).toContain(tdoc.validUntil("08.01.2027")); // driver 8's
    expect(block.textContent).toContain("Sürücü Üç");
    expect(screen.getAllByRole("button", { name: tdoc.remove }).length).toBe(1); // not for the cancelled driver
  });

  it("a driver added in the new lease form: the block waits for the document the automation issues (ADR-0099)", async () => {
    // The card opens before the automation has issued the driver's document.
    info = { ...sourceInfo, issued: [] };
    setup(item());
    const block = await screen.findByTestId("drivers-block");
    expect(within(block).queryByText("ETB-1")).toBeNull();
    info = sourceInfo;
    await waitFor(() => { expect(within(block).getByText("ETB-1")).toBeTruthy(); }, { timeout: 5000 });
  });

  it("adding a driver asks only what the document prints: no phone (ADR-0101)", async () => {
    info = sourceInfo;
    setup(item());
    const block = await screen.findByTestId("drivers-block");
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/fields"))).toBe(true); });
    fireEvent.click(within(block).getByRole("button", { name: tdoc.addDriver }));
    await screen.findByLabelText("Vəsiqə №");
    expect(screen.getByLabelText(tdoc.driverName)).toBeTruthy();
    expect(screen.queryByLabelText("Telefon")).toBeNull();
  });

  it("shows the document numbers given at issue", async () => {
    info = sourceInfo;
    setup(item());
    const block = await screen.findByTestId("drivers-block");
    expect(block.textContent).toContain(tdoc.numberShort("ETL-3"));
    cleanup();
    info = docInfo(false);
    setup(item({ key: "ETB-1", number: 1 }));
    await screen.findByText("ETL-5");
    expect(screen.getByText(tdoc.docNumber)).toBeTruthy();
  });

  it("shows who issued each document: the rule and the person, or the hand (ADR-0147)", async () => {
    info = sourceInfo;
    setup(item());
    const block = await screen.findByTestId("drivers-block");
    expect(block.textContent).toContain(tdoc.autoShort);
    expect(block.querySelector(`[title="${tdoc.issuedAuto("MAH: Tamamlandı olanda etibarnamə", "Nazira")}"]`)).toBeTruthy();
    cleanup();
    info = docInfo(false);
    setup(item({ key: "ETB-1", number: 1 }));
    expect((await screen.findByTestId("issued-by")).textContent).toBe(tdoc.issuedManual("Elmar"));
  });

  it("removing a driver asks first, then moves them to the cancelled status", async () => {
    info = sourceInfo;
    setup(item());
    await screen.findByTestId("drivers-block");
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/item-types"))).toBe(true); });
    fireEvent.click(screen.getByRole("button", { name: tdoc.remove }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: tdoc.remove }));
    await waitFor(() => { expect(calls.some((c) => c.method === "PATCH" && c.url.endsWith("/items/8"))).toBe(true); });
    const patch = calls.find((c) => c.method === "PATCH");
    expect(JSON.parse(String(patch?.body))).toEqual({ version: 2, status_id: "dx" });
  });

  it("read-only viewers see the lists but no actions", async () => {
    info = sourceInfo;
    setup(item(), false);
    await screen.findByText(tdoc.driversHeading);
    expect(screen.getAllByText("Sürücü İki").length).toBe(2); // the driver and the document issued to them
    expect(screen.queryByRole("button", { name: tdoc.issue("Etibarnamə") })).toBeNull();
  });

  it("on an issued document: the signed button waits for approval", async () => {
    info = docInfo(false);
    setup(item({ key: "ETB-1", number: 1 }));
    const signed = await screen.findByRole("button", { name: tdoc.signed });
    expect((signed as HTMLButtonElement).disabled).toBe(true);
    expect(signed.getAttribute("title")).toBe(tdoc.signedNeedsApproval);
    expect(screen.getByRole("button", { name: tdoc.renew })).toBeTruthy();
  });

  it("no upload step: the PDF upload is not offered", async () => {
    const d = docInfo(true);
    if (d.document) d.document.uploaded_status_id = null;
    info = d;
    setup(item({ key: "ETB-1", number: 1 }));
    await screen.findByRole("button", { name: tdoc.signed });
    expect(screen.queryByRole("button", { name: tdoc.uploadPdf })).toBeNull();
    info = docInfo(true);
  });

  it("with an upload step the PDF upload is offered", async () => {
    info = docInfo(true);
    setup(item({ key: "ETB-1", number: 1 }));
    expect(await screen.findByRole("button", { name: tdoc.uploadPdf })).toBeTruthy();
  });

  it("signed rendering is offered once approved", async () => {
    info = docInfo(true);
    setup(item({ key: "ETB-1", number: 1 }));
    const signed = await screen.findByRole("button", { name: tdoc.signed });
    expect((signed as HTMLButtonElement).disabled).toBe(false);
  });

  it("on a lease: an approved document is exported signed, as DOCX or PDF", async () => {
    info = { ...sourceInfo, pdf_enabled: true, issued: sourceInfo.issued.map((d) => ({ ...d, signed_allowed: true })) };
    setup(item());
    // Driver 8's row and the issued list both offer it.
    await waitFor(() => { expect(screen.getAllByRole("button", { name: tdoc.downloadSigned("ETB-1", "PDF") }).length).toBe(2); });
    const [pdfButton] = screen.getAllByRole("button", { name: tdoc.downloadSigned("ETB-1", "PDF") });
    if (!pdfButton) throw new Error("no PDF button");
    fireEvent.click(pdfButton);
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/projects/ETB/items/1/documents/render"))).toBe(true); });
    const post = calls.find((c) => c.url.endsWith("/projects/ETB/items/1/documents/render"));
    expect(JSON.parse(String(post?.body))).toEqual({ signed: true, format: "pdf" });
    expect(screen.getAllByRole("button", { name: tdoc.downloadSigned("ETB-1", "DOCX") }).length).toBe(2);
  });

  it("on a lease: documents not yet approved have no signed export", async () => {
    info = { ...sourceInfo, pdf_enabled: true };
    setup(item());
    await screen.findByText(tdoc.driversHeading);
    expect(screen.queryByRole("button", { name: tdoc.downloadSigned("ETB-1", "PDF") })).toBeNull();
  });

  it("on an approved document: the signed PDF and the preview", async () => {
    info = docInfo(true, true);
    setup(item({ key: "ETB-1", number: 1 }));
    expect((await screen.findByRole<HTMLButtonElement>("button", { name: tdoc.signedPdf })).disabled).toBe(false);
    const frame = await screen.findByTitle(tdoc.previewHeading);
    expect(frame.getAttribute("src")).toBe("blob:preview");
    expect(screen.getByText(tdoc.previewSigned)).toBeTruthy();
  });

  it("without the PDF converter: no PDF button and no preview", async () => {
    info = docInfo(true, false);
    setup(item({ key: "ETB-1", number: 1 }));
    await screen.findByRole("button", { name: tdoc.signed });
    expect(screen.queryByRole("button", { name: tdoc.signedPdf })).toBeNull();
    expect(screen.queryByTitle(tdoc.previewHeading)).toBeNull();
    expect(calls.some((c) => c.url.endsWith("/preview"))).toBe(false);
  });

  it("an item with nothing to do with documents shows nothing", async () => {
    info = { templates: [], holders: [], issued: [], document: null, sources: [], pdf_enabled: true };
    setup(item({ key: "MAH-1", number: 1 }));
    await waitFor(() => { expect(calls.length).toBeGreaterThan(0); });
    expect(screen.queryByText(tdoc.section)).toBeNull();
  });

  it("a monthly report shows its lease's documents and issues from the lease (ADR-0109)", async () => {
    const report: DocumentInfo = { templates: [], holders: [], issued: [], document: null, pdf_enabled: false,
      sources: [{ key: "REY-7", project: "REY", number: 7, title: "Müştəri Bir" }] };
    info = sourceInfo; // the lease's own panel
    const base = vi.mocked(fetch).getMockImplementation();
    vi.mocked(fetch).mockImplementation((url, init) => {
      const u = url as string;
      if ((init?.method ?? "GET") === "GET" && u.endsWith("/projects/MAH/items/1/documents")) return Promise.resolve(json(report));
      if ((init?.method ?? "GET") === "GET" && u.endsWith("/projects/REY/items/7")) return Promise.resolve(json(item()));
      return base ? base(url, init) : Promise.resolve(json({}, 404));
    });
    setup(item({ key: "MAH-1", number: 1, title: "Müştəri Bir — dekabr" }));
    expect(await screen.findByRole("link", { name: tdoc.sourceSection("REY-7") })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: tdoc.section })).toBeNull();
    fireEvent.click(await screen.findByRole("button", { name: tdoc.issue("Etibarnamə") }));
    await waitFor(() => {
      expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/projects/REY/items/7/documents"))).toBe(true);
    });
  });
});

describe("letters (ADR-0111)", () => {
  const letterInfo = (pdf: boolean): DocumentInfo => ({
    templates: [], holders: [], issued: [], sources: [], document: null, pdf_enabled: pdf,
    letter: { template_id: "blank", name: "Məktub blankı", type_key: "geden", number_field: "reg_out_no" },
  });
  const letter = item({ key: "RST-12", number: 12, type: { id: "g", key: "geden", name: "Gedən" }, fields: { reg_out_no: 105 } });

  it("shows where the text is written and exports the letter unsigned", async () => {
    info = letterInfo(true);
    setup(letter);
    expect(await screen.findByText(tdoc.letterHint)).toBeTruthy();
    expect(screen.getByText(tdoc.letterBlank("Məktub blankı"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: tdoc.letterDownload("PDF") }));
    await waitFor(() => { expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/RST/items/12/documents/render"))).toBe(true); });
    const render = calls.find((c) => c.url.endsWith("/documents/render"));
    expect(JSON.parse(String(render?.body))).toEqual({ signed: false, format: "pdf" });
    // The preview is on demand, and says the letter is signed by hand.
    expect(calls.some((c) => c.url.endsWith("/documents/preview"))).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: tdoc.letterPreview }));
    expect(await screen.findByTitle(tdoc.previewHeading)).toBeTruthy();
    expect(screen.getByText(tdoc.letterPreviewNote)).toBeTruthy();
  });

  it("offers no PDF without a converter, and no export to readers", async () => {
    info = letterInfo(false);
    setup(letter);
    expect(await screen.findByRole("button", { name: tdoc.letterDownload("DOCX") })).toBeTruthy();
    expect(screen.queryByRole("button", { name: tdoc.letterDownload("PDF") })).toBeNull();
    expect(screen.queryByRole("button", { name: tdoc.letterPreview })).toBeNull();
    cleanup();
    info = letterInfo(true);
    setup({ ...letter, description: "Mətn" }, false);
    // Readers see the text on the sheet, without editing or export.
    const text = await screen.findByRole("textbox", { name: tdoc.sheetLabel });
    expect(text.getAttribute("contenteditable")).toBe("false");
    expect(text.textContent).toBe("Mətn");
    expect(screen.queryByText(tdoc.letterHint)).toBeNull();
    expect(screen.queryByRole("toolbar")).toBeNull();
    expect(screen.queryByRole("button", { name: tdoc.letterDownload("DOCX") })).toBeNull();
  });

  it("writes the letter on its sheet and saves it as Markdown (ADR-0115)", async () => {
    info = letterInfo(true);
    setup({ ...letter, description: "Hörmətli cənab,\n\nBu **vacib** məktubdur.\n\n1. bir\n2. iki" });
    const text = await screen.findByRole("textbox", { name: tdoc.sheetLabel });
    // The description shown as the export prints it.
    expect(text.getAttribute("contenteditable")).toBe("true");
    expect(text.querySelector("strong")?.textContent).toBe("vacib");
    expect(Array.from(text.querySelectorAll("ol > li")).map((li) => li.textContent)).toEqual(["bir", "iki"]);
    expect(screen.getByRole("toolbar", { name: tdoc.sheetToolbar })).toBeTruthy();
    // The letterhead is fetched from the server; without it (here: 404) the
    // text is still written on a plain page.
    expect(await screen.findByText(tdoc.sheetFailed)).toBeTruthy();
    expect(calls.some((c) => c.url.endsWith("/RST/items/12/letter/sheet"))).toBe(true);

    // Typing, then leaving the text: saved once, as Markdown.
    fireEvent.focus(text);
    const p = document.createElement("p");
    const em = document.createElement("em");
    em.textContent = "əlavə";
    p.append("- yeni ", em, " sətir");
    text.append(p);
    fireEvent.input(text);
    expect(screen.getByText(tdoc.sheetUnsaved)).toBeTruthy();
    fireEvent.blur(text);
    await waitFor(() => { expect(saved).toEqual(["Hörmətli cənab,\n\nBu **vacib** məktubdur.\n\n1. bir\n2. iki\n\n\\- yeni *əlavə* sətir"]); });
    expect(await screen.findByText(tdoc.sheetSaved)).toBeTruthy();
    // Leaving again without a change saves nothing.
    fireEvent.input(text);
    fireEvent.blur(text);
    await waitFor(() => { expect(screen.queryByText(tdoc.sheetUnsaved)).toBeNull(); });
    expect(saved).toHaveLength(1);
  });
});
