import { devices, type APIResponse } from "@playwright/test";

import { apiAs, authFile, expect, seedWorkspace, test, zip, type Seed } from "./fixtures";

// Outgoing letters (ADR-0111): "Yeni gedən sənəd" in the register creates a
// letter with the next register number; its text is the description; it is
// exported on the letterhead as .docx and .pdf. Synthetic names only.

test.use({ storageState: authFile("alice") });

let seed: Seed;

// A minimal but valid .docx: the PDF is made by the real converter
// (LibreOffice), which refuses packages without the OOXML namespace,
// content types and package relationships.
const blank = zip({
  "[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
    `<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
    `<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
  "_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
    `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
  "word/document.xml": `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
    `<w:p><w:r><w:t>№ {{doc_number}} — {{issued}}</w:t></w:r></w:p>` +
    `<w:p><w:r><w:t>{{body}}</w:t></w:r></w:p>` +
    `<w:p><w:r><w:t>Direktor</w:t></w:r></w:p></w:body></w:document>`,
});

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  const ok = async (p: Promise<APIResponse>, want: number) => {
    const r = await p;
    expect(r.status(), await r.text()).toBe(want);
    return r;
  };
  await ok(alice.post(`${ws}/fields`, { data: { key: "reg_out_no", name: "G№", type: "number", next_number: 101 } }), 201);
  await ok(alice.post(`${ws}/fields`, { data: { key: "reg_date", name: "Tarix", type: "date" } }), 201);
  const kind = (await (await ok(alice.post(`${ws}/fields`, { data: { key: "reg_kind", name: "Növ", type: "select",
    options: { choices: [{ label: "Etibarnamə" }, { label: "Məktub" }] } } }), 201)).json()) as
    { options: { choices: { id: string; label: string }[] } };
  const letterKind = kind.options.choices.find((c) => c.label === "Məktub")?.id;
  const types = (await (await alice.get(`${ws}/item-types`)).json()) as { item_types: { key: string; workflow_id: string }[] };
  const wf = types.item_types.find((x) => x.key === "task")?.workflow_id;
  await ok(alice.post(`${ws}/item-types`, { data: { key: "geden", name: "Gedən", workflow_id: wf } }), 201);
  for (const [k, required] of [["reg_out_no", true], ["reg_kind", true], ["reg_date", false]] as const) {
    await ok(alice.put(`${ws}/item-types/geden/fields/${k}`, { data: { required } }), 200);
  }
  await ok(alice.post(`${ws}/projects`, { data: { key: "RST", name: "Məktubların qeydiyyatı" } }), 201);
  const config = { name: "Məktub blankı", project: "RST", type_key: "geden",
    letter: { number_field: "reg_out_no", date_field: "reg_date", values: { reg_kind: letterKind } } };
  await ok(alice.post(`${ws}/document-templates`, {
    multipart: { config: JSON.stringify(config), file: { name: "blank.docx", mimeType: "application/octet-stream", buffer: blank } },
  }), 201);
  await alice.dispose();
});

test("a new outgoing letter takes the next number, is written in the app and exported", async ({ page, browser }) => {
  // (A project without a letterhead shows no button: NewLetter.test.tsx.)
  await page.goto(`/w/${seed.ws}/p/RST`);
  await page.getByRole("button", { name: "Yeni gedən sənəd" }).click();
  const dialog = page.getByRole("dialog", { name: "Yeni gedən sənəd" });
  await dialog.getByLabel("Müştərinin adı, soyadı, ata adı / mövzu").fill("Bank MMC — arayış");
  await dialog.getByRole("button", { name: "Yarat" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("RST-1 yaradıldı: № 101")).toBeVisible();

  // The letter opens on its sheet (ADR-0115): the letterhead drawn from the
  // real converter's PDF, the text typed in place; no separate description.
  const panel = page.getByRole("dialog", { name: "RST-1" });
  await expect(panel.getByText("Blank: Məktub blankı")).toBeVisible();
  const sheet = panel.getByTestId("letter-sheet");
  await expect(sheet.locator("canvas")).toHaveCount(3, { timeout: 20_000 });
  await expect(panel.getByRole("button", { name: "+ Təsvir" })).toHaveCount(0);
  const text = panel.getByRole("textbox", { name: "Məktubun mətni" });
  await text.click();
  await page.keyboard.type("Hörmətli cənab,");
  await page.keyboard.press("Enter");
  await page.keyboard.type("Bu ");
  await panel.getByRole("button", { name: "Qalın (Ctrl+B)" }).click();
  await page.keyboard.type("vacib");
  await panel.getByRole("button", { name: "Qalın (Ctrl+B)" }).click();
  await page.keyboard.type(" məktubdur.");
  await page.keyboard.press("Enter");
  await panel.getByRole("button", { name: "Nömrəli siyahı" }).click();
  await page.keyboard.type("birinci");
  await page.keyboard.press("Enter");
  await page.keyboard.type("ikinci");
  // The salutation centred (ADR-0137): the paragraph the caret is in.
  await text.getByText("Hörmətli cənab,").click();
  const center = panel.getByRole("button", { name: "Mərkəzə düzlə" });
  await center.click();
  await expect(center).toHaveAttribute("aria-pressed", "true");
  await expect(text.locator("p").first()).toHaveCSS("text-align", "center");
  // The salutation larger (ADR-0156): the text that is selected.
  await text.getByText("Hörmətli cənab,").click({ clickCount: 3 });
  const size = panel.getByRole("status", { name: "Yazının ölçüsü" });
  await expect(size).toHaveText("11");
  const larger = panel.getByRole("button", { name: "Yazını böyüt" });
  await larger.click();
  await larger.click();
  await expect(size).toHaveText("13");
  const px = (at: number) => text.locator("p").nth(at).evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
  expect(await px(0) / await px(1)).toBeCloseTo(13 / 11, 1);
  // Saved by itself once typing pauses, as letter Markdown.
  await expect(panel.getByText("Yadda saxlanıldı")).toBeVisible({ timeout: 15_000 });
  const alice = await apiAs("alice");
  const stored = (await (await alice.get(`workspaces/${seed.ws}/projects/RST/items/1`)).json()) as { description: string };
  await alice.dispose();
  expect(stored.description).toBe("{align=center size=13} Hörmətli cənab,\n\nBu **vacib** məktubdur.\n\n1. birinci\n2. ikinci");
  await expect(text.locator("strong, b")).toHaveText("vacib");

  // Without a selection the whole letter changes, the difference stays.
  await text.getByText("məktubdur.").click();
  await panel.getByRole("button", { name: "Yazını kiçilt" }).click();
  await expect(size).toHaveText("10");
  const saved = async () => {
    const api = await apiAs("alice");
    const it = (await (await api.get(`workspaces/${seed.ws}/projects/RST/items/1`)).json()) as { description: string };
    await api.dispose();
    return it.description;
  };
  await expect.poll(saved, { timeout: 15_000 }).toBe(
    "{align=center size=12} Hörmətli cənab,\n\n{size=10} Bu **vacib** məktubdur.\n\n1. {size=10} birinci\n2. {size=10} ikinci");
  // A list keeps the size when it becomes paragraphs.
  await text.getByText("ikinci").click();
  await panel.getByRole("button", { name: "Nömrəli siyahı" }).click();
  await expect.poll(saved, { timeout: 15_000 }).toContain("\n\n{size=10} ikinci");
  await expect(size).toHaveText("10");
  await panel.getByRole("button", { name: "Nömrəli siyahı" }).click();
  await expect(size).toHaveText("10");
  // Not saved yet: the export saves it first.

  // Export: .docx and .pdf on the letterhead, named after the letter and its number.
  let download = page.waitForEvent("download");
  await panel.getByRole("button", { name: "Məktubu DOCX kimi yüklə" }).click();
  expect((await download).suggestedFilename()).toBe("Bank MMC — arayış № 101.docx");
  expect(await saved()).toContain(". {size=10} ikinci");
  download = page.waitForEvent("download");
  await panel.getByRole("button", { name: "Məktubu PDF kimi yüklə" }).click();
  expect((await download).suggestedFilename()).toBe("Bank MMC — arayış № 101.pdf");
  // The preview shows the letter as a PDF.
  await panel.getByRole("button", { name: "Önizləmə", exact: true }).click();
  await expect(panel.locator('iframe[src^="blob:"]')).toBeVisible({ timeout: 20_000 });

  // A phone cannot show a PDF in a frame: the app draws the pages itself.
  const phone = await browser.newContext({ ...devices["Pixel 7"], storageState: authFile("alice") });
  const small = await phone.newPage();
  await small.goto(`/w/${seed.ws}/p/RST?item=1`);
  const card = small.getByRole("dialog", { name: "RST-1" });
  await card.getByRole("button", { name: "Önizləmə", exact: true }).tap();
  const drawn = card.getByRole("img", { name: "Səhifə 1 / 1" });
  await expect(drawn).toBeVisible({ timeout: 20_000 });
  const fitted = (await drawn.boundingBox())?.width ?? 0;
  expect(fitted).toBeGreaterThan(300);
  expect(fitted).toBeLessThanOrEqual(small.viewportSize()?.width ?? 0);
  await card.getByRole("button", { name: "Böyüt", exact: true }).tap();
  await expect.poll(async () => (await drawn.boundingBox())?.width ?? 0).toBeGreaterThan(fitted * 1.9);
  // The register's header fits: its create buttons share one "+" menu.
  // The first answer is "too many requests": the "+" waits for the retry
  // instead of opening the plain form.
  await small.route("**/letter-blanks", (route) => route.fulfill({ status: 429, json: { error: { code: "rate_limited", message: "slow down" } } }), { times: 1 });
  await small.goto(`/w/${seed.ws}/p/RST`);
  await small.getByRole("banner").getByLabel("Yeni tapşırıq").tap();
  await expect(small.getByRole("button", { name: "Yeni task" })).toBeInViewport({ ratio: 1 });
  expect(await small.evaluate(() => document.documentElement.scrollWidth)).toBe(small.viewportSize()?.width);
  await small.getByRole("button", { name: "Yeni gedən sənəd" }).tap();
  await expect(small.getByRole("dialog", { name: "Yeni gedən sənəd" }).getByLabel("Müştərinin adı, soyadı, ata adı / mövzu")).toBeVisible();
  await phone.close();

  // The next letter takes the next number.
  await page.goto(`/w/${seed.ws}/p/RST`);
  await page.getByRole("button", { name: "Yeni gedən sənəd" }).click();
  await dialog.getByLabel("Müştərinin adı, soyadı, ata adı / mövzu").fill("Vergi xidməti");
  await dialog.getByRole("button", { name: "Yarat" }).click();
  await expect(page.getByText("RST-2 yaradıldı: № 102")).toBeVisible();
});
