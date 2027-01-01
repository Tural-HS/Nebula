import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// ADR-0157: a late customer's debt adds up over the unpaid months, with the
// months listed on hover; a customer whose lease is closed leaves the coming
// months of the calendar.
test.use({ storageState: authFile("alice") });

const shot = process.env.SHOTS;
let seed: Seed;
const now = new Date();
const month = (n: number) => new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + n, 1)).toISOString().slice(0, 7);

test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  for (const [key, name, type] of [["monthly", "Aylıq ödəniş", "number"], ["balance", "Qalıq", "number"], ["paid", "Ödədi", "boolean"], ["pay_day", "Ödəniş günü", "date"], ["car", "NV nömrəsi", "text"]]) {
    expect((await alice.post(`${ws}/fields`, { data: { key, name, type } })).status()).toBe(201);
    expect((await alice.put(`${ws}/item-types/task/fields/${key}`, { data: { required: false } })).status()).toBe(200);
  }
  const lease = await alice.post(`${ws}/projects`, { data: { key: "LEASE", name: "Müqavilələr" } });
  expect(lease.status()).toBe(201);
  expect((await alice.put(`${ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: ["balance"], report: { plan_field: "monthly", remaining_field: "balance" } } })).status()).toBe(200);
  expect((await alice.put(`${ws}/projects/QA/cycle`, { data: {
    enabled: true, day_of_month: 1, clear_fields: ["paid"], refill: [{ target: "balance", source: "monthly" }], include_closed: true, due_day_field: "pay_day", paid_field: "paid",
  } })).status()).toBe(200);
  const add = async (project: string, title: string, car: string, over: object = {}) => {
    const r = await alice.post(`${ws}/projects/${project}/items`, { data: { title, ...over, fields: { car, ...(over as { fields?: object }).fields } } });
    expect(r.status()).toBe(201);
    return (await r.json()) as { number: number; version: number };
  };
  await add("QA", "Gecikən Müştəri", "10-AA-001", { due_date: `${month(-1)}-01`, fields: { monthly: 600, balance: 450, pay_day: "2025-01-01" } });
  await add("QA", "Bir Aylıq", "10-AA-002", { due_date: `${month(0)}-01`, fields: { monthly: 300, balance: 300, pay_day: "2025-01-01" } });
  for (const [title, car] of [["Bitən Müştəri", "10-AA-003"], ["Davam Edən", "10-AA-004"]] as const) {
    const it = await add("QA", title, car, { due_date: `${month(0)}-28`, fields: { monthly: 500, balance: 500, pay_day: "2025-01-28" } });
    expect((await alice.patch(`${ws}/projects/QA/items/${String(it.number)}`, { data: { version: it.version, fields: { paid: true } } })).status()).toBe(200);
  }
  await add("LEASE", "Davam Edən", "10-AA-004");
  const over = await add("LEASE", "Bitən Müştəri", "10-AA-003");
  const types = (await (await alice.get(`${ws}/item-types`)).json()) as { item_types: { key: string; statuses: { id: string; category: string }[] }[] };
  const done = types.item_types.find((x) => x.key === "task")?.statuses.find((s) => s.category === "done")?.id;
  expect((await alice.patch(`${ws}/projects/LEASE/items/${String(over.number)}`, { data: { version: over.version, status_id: done } })).status()).toBe(200);
  await alice.dispose();
});

test("the cycle page names the lease project, and a closed lease leaves the coming months", async ({ page }) => {
  await page.goto(`${seed.url}/cycle`);
  await page.getByLabel("Müqavilə layihəsi").selectOption({ label: "Müqavilələr" });
  await page.getByLabel("Uyğunluq sahəsi").selectOption({ label: "NV nömrəsi" });
  if (shot) await page.screenshot({ path: `${shot}/debt-cycle.png`, fullPage: true });
  await page.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Aylıq dövr yadda saxlanıldı")).toBeVisible();

  await page.goto(`${seed.url}?view=calendar&cal=${month(1)}`);
  const day = page.locator(`[data-day="${month(1)}-28"]`);
  await expect(day.getByText("Davam Edən")).toBeVisible();
  await expect(day.getByText("Bitən Müştəri")).toHaveCount(0);
});

test("two unpaid months are added up, and hover lists them", async ({ page }) => {
  // The month closes: what is left of it is kept apart (409: a retry of this test).
  const alice = await apiAs("alice");
  expect([201, 409]).toContain((await alice.post(`workspaces/${seed.ws}/projects/QA/cycle/close`, { data: {} })).status());
  await alice.dispose();
  await page.goto(`${seed.url}?view=calendar&cal=${month(-1)}`);
  const card = page.locator(`[data-day="${month(-1)}-01"]`).getByRole("button", { name: /Gecikən Müştəri/ }).first();
  // The line says what that month lacks (ADR-0162), the note the whole debt.
  await expect(card).toContainText("450");
  await card.hover();
  const note = page.getByRole("tooltip");
  await expect(note).toContainText("2 ay ödənilməyib");
  await expect(note).toContainText(/1 \S+ \d{4} · qismən ödənilib450/);
  await expect(note).toContainText(/1 \S+ \d{4}600/);
  await expect(note).toContainText("Cəmi borc1 050");
  if (shot) await page.screenshot({ path: `${shot}/debt-calendar.png` });
  await expect(page.locator(`[data-day="${month(-1)}-02"]`).getByTestId("calendar-late").first()).toContainText("1 050 · 2 ay");
  await page.mouse.move(0, 0);
  await expect(note).toHaveCount(0);

  await page.goto(`${seed.url}?view=table&cols=title,due_date,field.monthly,field.balance`);
  const cell = page.getByTestId("cell-debt").filter({ hasText: "2 ay" });
  await expect(cell).toContainText("1 050");
  // The balance is this month's whole payment, not the partly paid month's (ADR-0159).
  await expect(cell).toContainText("600");
  await cell.hover();
  await expect(page.getByRole("tooltip")).toContainText("Cəmi borc1 050");
  if (shot) await page.screenshot({ path: `${shot}/debt-table.png` });
});

test("a phone card says the months and the whole debt", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(seed.url);
  await expect(page.getByTestId("card-debt")).toHaveCount(1);
  await expect(page.getByTestId("card-debt")).toContainText("2 ay ödənilməyib");
  await expect(page.getByTestId("card-debt")).toContainText("1 050");
  if (shot) await page.screenshot({ path: `${shot}/debt-phone.png` });
});
