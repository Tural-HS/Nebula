import { apiAs, authFile, expect, seedWorkspace, test, zip, type Seed } from "./fixtures";

// ---------------------------------------------------------------------------
// The item panel on a phone (ADR-0155): this month's payment, tabs, and the
// bar with the daily actions.
// ---------------------------------------------------------------------------

test.use({ storageState: authFile("alice") });

const shot = process.env.SHOTS;
let pay: Seed;
const day = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10);

test.beforeEach(async ({ page }) => {
  test.skip((page.viewportSize()?.width ?? 0) >= 768, "phones only");
  pay = await seedWorkspace();
  const alice = await apiAs("alice");
  const ws = `workspaces/${pay.ws}`;
  const field = async (data: Record<string, unknown>, position: number) => {
    expect((await alice.post(`${ws}/fields`, { data })).status()).toBe(201);
    expect((await alice.put(`${ws}/item-types/task/fields/${String(data.key)}`, { data: { position } })).status()).toBe(200);
  };
  await field({ key: "monthly", name: "Aylıq ödəniş", type: "number", options: { unit: "₼" } }, 1);
  await field({ key: "balance", name: "Qalıq", type: "number", options: { unit: "₼" } }, 2);
  await field({ key: "paid", name: "Ödədi", type: "boolean" }, 3);
  await field({ key: "loan_date", name: "Ödəniş günü", type: "date" }, 4);
  await field({ key: "phone", name: "Telefon", type: "text" }, 5);
  expect((await alice.put(`${ws}/projects/QA/cycle`, { data: {
    enabled: false, day_of_month: 1, clear_fields: ["paid"], refill: [{ target: "balance", source: "monthly" }],
    due_day_field: "loan_date", paid_field: "paid",
  } })).status()).toBe(200);
  expect((await alice.put(`${ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: [], report: { plan_field: "monthly", remaining_field: "balance" } } })).status()).toBe(200);
  const add = async (data: Record<string, unknown>) => { expect((await alice.post(`${ws}/projects/QA/items`, { data })).status()).toBe(201); };
  await add({ title: "Gecikən Müştəri", due_date: day(-40), fields: { monthly: 530, balance: 265, loan_date: "2025-04-05", phone: "0515614145" } });
  await add({ title: "Nömrəsiz Müştəri Çox Uzun Soyadı Uzun Ata Adı oğlu", due_date: day(5), fields: { monthly: 400, balance: 400, loan_date: "2025-04-05" } });
  await alice.dispose();
});

test("the payment and the daily actions are in reach without scrolling", async ({ page }) => {
  await page.goto(`${pay.url}?item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  await expect(card.getByTestId("pay-panel")).toContainText("265 ₼");
  await expect(card.getByTestId("pay-panel")).toContainText("50%");
  await expect(card.getByText("40 gün gecikir")).toBeVisible();
  const bar = card.getByRole("toolbar", { name: "Əsas əməliyyatlar" });
  await expect(bar.getByRole("link", { name: "Zəng et" })).toHaveAttribute("href", "tel:+994515614145");
  for (const b of [bar.getByRole("link", { name: "Zəng et" }), bar.getByRole("button", { name: "Ödədi" })]) {
    await expect(b).toBeInViewport({ ratio: 1 });
    expect((await b.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(page.viewportSize()?.width);
  if (shot) await page.screenshot({ path: `${shot}/card-info.png` });

  // No template here, so nothing to issue; without a number there is no call.
  await expect(bar.getByRole("button", { name: "Sənəd" })).toHaveCount(0);
  await card.getByRole("button", { name: /(Əvvəlki|Növbəti) tapşırıq/ }).and(page.locator(":enabled")).first().tap();
  const other = page.getByRole("dialog", { name: "QA-2" });
  await expect(other.getByRole("button", { name: "Ödədi" })).toBeVisible();
  await expect(other.getByRole("link", { name: "Zəng et" })).toHaveCount(0);
  // A long name wraps instead of being cut off.
  const title = other.getByRole("textbox", { name: "Başlıq" });
  await expect(title).toHaveValue(/oğlu$/);
  expect(await title.evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1);
  expect((await title.boundingBox())?.height ?? 0).toBeGreaterThan(40);
});

test("paid asks first, is saved, and can be undone", async ({ page }) => {
  await page.goto(`${pay.url}?item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  const button = card.getByRole("toolbar", { name: "Əsas əməliyyatlar" }).getByRole("button", { name: "Ödədi" });
  await button.tap();
  const ask = page.getByRole("dialog", { name: "Ödədi kimi işarələnsin?" });
  await expect(ask).toContainText("265 ₼");
  if (shot) await page.screenshot({ path: `${shot}/card-ask.png` });
  await ask.getByRole("button", { name: "Ləğv et" }).tap();
  await expect(card.getByTestId("pay-panel")).toContainText("50%");

  await button.tap();
  await ask.getByRole("button", { name: "Bəli, ödədi" }).tap();
  await expect(card.getByTestId("pay-panel")).toContainText("100%");
  await expect(button).toHaveCount(0);
  if (shot) await page.screenshot({ path: `${shot}/card-paid.png` });
  await page.getByRole("status").filter({ hasText: "ödəniş qeydə alındı" }).getByRole("button", { name: "Geri al" }).tap();
  await expect(card.getByTestId("pay-panel")).toContainText("50%");
  await expect(button).toBeVisible();
});

test("a value is changed in place, and a draft comment survives the other tabs", async ({ page }) => {
  await page.goto(`${pay.url}?item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  const phone = card.getByLabel("Telefon", { exact: true });
  await phone.fill("0501112233");
  await phone.blur();
  await expect(card.getByRole("toolbar", { name: "Əsas əməliyyatlar" }).getByRole("link", { name: "Zəng et" })).toHaveAttribute("href", "tel:+994501112233");

  const tab = (name: RegExp) => card.getByRole("tab", { name });
  await tab(/^Şərhlər/).tap();
  await card.getByRole("textbox").last().fill("Yarımçıq şərh");
  if (shot) await page.screenshot({ path: `${shot}/card-comments.png` });
  await tab(/^Tarixçə/).tap();
  await expect(card.getByRole("tabpanel")).toContainText("Telefon");
  if (shot) await page.screenshot({ path: `${shot}/card-history.png` });
  await tab(/^Şərhlər/).tap();
  await expect(card.getByRole("textbox").last()).toHaveValue("Yarımçıq şərh");
  await tab(/^Sənədlər/).tap();
  if (shot) await page.screenshot({ path: `${shot}/card-docs.png` });
});

test("after a call the result is asked and written down", async ({ page }) => {
  await page.goto(`${pay.url}?item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  const call = card.getByRole("toolbar", { name: "Əsas əməliyyatlar" }).getByRole("link", { name: "Zəng et" });
  await expect(call).toBeVisible();
  // Do not dial: the test browser freezes on a tel: address. Only now, since
  // signing in reloads the page and would drop the listener.
  await page.evaluate(() => { window.addEventListener("click", (e) => { if (e.target instanceof Element && e.target.closest("a[href^='tel:']")) e.preventDefault(); }, true); });
  await call.tap();
  const sheet = page.getByRole("dialog", { name: "Zəng necə oldu?" });
  if (shot) await page.screenshot({ path: `${shot}/card-call.png` });
  await sheet.getByRole("button", { name: "Cavab vermədi" }).tap();
  await expect(sheet).toHaveCount(0);
  await expect(card.getByRole("tab", { name: "Şərhlər 1" })).toBeVisible();

  await card.getByLabel("Digər əməliyyatlar").tap();
  await expect(card.getByRole("button", { name: "Passiv et" })).toBeVisible();
  if (shot) await page.screenshot({ path: `${shot}/card-menu.png` });
});

test("the document button opens the documents, and the narrowest phone fits all three", async ({ page }) => {
  const alice = await apiAs("alice");
  const ws = `workspaces/${pay.ws}`;
  expect((await alice.post(`${ws}/fields`, { data: { key: "valid_from", name: "Başlayır", type: "date" } })).status()).toBe(201);
  expect((await alice.post(`${ws}/fields`, { data: { key: "valid_until", name: "Bitir", type: "date" } })).status()).toBe(201);
  const types = (await (await alice.get(`${ws}/item-types`)).json()) as { item_types: { key: string; workflow_id: string }[] };
  const workflow = types.item_types.find((x) => x.key === "task")?.workflow_id;
  expect((await alice.post(`${ws}/item-types`, { data: { key: "poa", name: "Etibarnamə", workflow_id: workflow } })).status()).toBe(201);
  for (const k of ["valid_from", "valid_until"]) expect((await alice.put(`${ws}/item-types/poa/fields/${k}`, { data: { required: false } })).status()).toBe(200);
  expect((await alice.post(`${ws}/projects`, { data: { key: "ETB", name: "Etibarnamələr" } })).status()).toBe(201);
  const file = zip({
    "[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
    "word/document.xml": `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="w"><w:body><w:p><w:r><w:t>{{title}}</w:t></w:r></w:p></w:body></w:document>`,
  });
  const config = { name: "Etibarnamə", project: "ETB", source_project: "QA", type_key: "poa", start_field: "valid_from", end_field: "valid_until", valid_months: 1 };
  expect((await alice.post(`${ws}/document-templates`, {
    multipart: { config: JSON.stringify(config), file: { name: "poa.docx", mimeType: "application/octet-stream", buffer: file } },
  })).status()).toBe(201);
  await alice.dispose();

  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto(`${pay.url}?item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  const bar = card.getByRole("toolbar", { name: "Əsas əməliyyatlar" });
  const documents = bar.getByRole("button", { name: "Sənəd" });
  for (const b of [bar.getByRole("link", { name: "Zəng et" }), documents, bar.getByRole("button", { name: "Ödədi" }), card.getByRole("button", { name: "Bağla" }).first()]) {
    await expect(b).toBeInViewport({ ratio: 1 });
  }
  expect(await card.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
  if (shot) await page.screenshot({ path: `${shot}/narrow-info.png` });
  await documents.tap();
  await expect(card.getByRole("tab", { name: /^Sənədlər/ })).toHaveAttribute("aria-selected", "true");
  await expect(card.getByRole("button", { name: "Etibarnamə yarat" })).toBeInViewport({ ratio: 1 });
  expect(await card.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
  if (shot) await page.screenshot({ path: `${shot}/narrow-docs.png` });
});
