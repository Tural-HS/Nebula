import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// The calendar's week (ADR-0161): each customer with the payment and the
// view's columns; a closed month comes from its snapshot.
test.use({ storageState: authFile("alice") });

const shot = process.env.SHOTS;
let seed: Seed;
const now = new Date();
const month = (n: number) => new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + n, 1)).toISOString().slice(0, 7);

test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  for (const [key, name, type] of [["monthly", "Aylıq ödəniş", "number"], ["balance", "Qalıq", "number"], ["paid", "Ödədi", "boolean"], ["pay_day", "Ödəniş günü", "date"], ["phone", "Telefon", "text"]]) {
    expect((await alice.post(`${ws}/fields`, { data: { key, name, type } })).status()).toBe(201);
    expect((await alice.put(`${ws}/item-types/task/fields/${key}`, { data: { required: false } })).status()).toBe(200);
  }
  expect((await alice.put(`${ws}/projects/QA/cycle`, { data: {
    enabled: true, day_of_month: 1, clear_fields: ["paid"], refill: [{ target: "balance", source: "monthly" }], include_closed: true, due_day_field: "pay_day", paid_field: "paid",
  } })).status()).toBe(200);
  expect((await alice.put(`${ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: [], report: { plan_field: "monthly", remaining_field: "balance" } } })).status()).toBe(200);
  for (const [title, balance, paid] of [["Ödəyən Müştəri", 0, true], ["Qismən Müştəri", 150, false]] as const) {
    const r = await alice.post(`${ws}/projects/QA/items`, { data: { title, due_date: `${month(-1)}-10`, fields: { monthly: 400, balance, pay_day: "2025-01-10", phone: "000 11 22" } } });
    expect(r.status()).toBe(201);
    const it = (await r.json()) as { number: number; version: number };
    if (paid) expect((await alice.patch(`${ws}/projects/QA/items/${String(it.number)}`, { data: { version: it.version, fields: { paid: true } } })).status()).toBe(200);
  }
  expect((await alice.post(`${ws}/projects/QA/cycle/close`, { data: { period: month(-1) } })).status()).toBe(201);
  await alice.dispose();
});

test("a closed month shows who paid in the month too (ADR-0162)", async ({ page }) => {
  await page.goto(`${seed.url}?view=calendar&cal=${month(-1)}`);
  const lines = page.locator(`[data-day="${month(-1)}-10"]`).getByTestId("calendar-closed");
  await expect(lines).toHaveCount(2);
  await expect(lines.first()).toContainText("150");
  await expect(lines.last()).toContainText("Ödəyən Müştəri");
  await expect(page.getByTestId("calendar-week-sum")).toContainText("650");
  if (shot) await page.screenshot({ path: `${shot}/past-month.png` });
});

test("a closed month's week shows who paid, in full", async ({ page }) => {
  await page.goto(`${seed.url}?view=calendar&cal=${month(-1)}&cols=key,title,field.phone`);
  await page.getByRole("button", { name: "Həftə", exact: true }).click();
  await expect(page.getByTestId("calendar-week")).toBeVisible();
  await page.goto(`${seed.url}?view=calendar&week=${month(-1)}-10&cols=key,title,field.phone`);
  const cards = page.locator(`[data-day="${month(-1)}-10"]`).getByTestId("week-card");
  await expect(cards).toHaveCount(2);
  await expect(cards.first()).toContainText("Qismən Müştəri");
  await expect(cards.first()).toContainText("250");
  await expect(cards.last()).toHaveAttribute("data-state", "paid");
  await expect(page.getByTestId("calendar-week-sum")).toContainText("650");
  if (shot) await page.screenshot({ path: `${shot}/week.png` });
  await cards.last().click();
  await expect(page.getByRole("dialog", { name: "QA-1" })).toBeVisible();
});
