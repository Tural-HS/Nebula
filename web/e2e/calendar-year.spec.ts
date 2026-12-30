import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// The calendar shows the expected payments of the coming twelve months
// (ADR-0148): every active customer, whether this month is paid or not.
test.use({ storageState: authFile("alice") });

const shot = process.env.SHOTS;
let seed: Seed;
const now = new Date();
const month = (n: number) => new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + n, 1)).toISOString().slice(0, 7);

test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  for (const [key, name, type] of [["monthly", "Aylıq ödəniş", "number"], ["balance", "Qalıq", "number"], ["paid", "Ödədi", "boolean"], ["pay_day", "Ödəniş günü", "date"]]) {
    expect((await alice.post(`${ws}/fields`, { data: { key, name, type } })).status()).toBe(201);
    expect((await alice.put(`${ws}/item-types/task/fields/${key}`, { data: { required: false } })).status()).toBe(200);
  }
  expect((await alice.put(`${ws}/projects/QA/cycle`, { data: {
    enabled: true, day_of_month: 1, clear_fields: ["paid"], refill: [{ target: "balance", source: "monthly" }], include_closed: true, due_day_field: "pay_day", paid_field: "paid",
  } })).status()).toBe(200);
  expect((await alice.put(`${ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: [], report: { plan_field: "monthly", remaining_field: "balance" } } })).status()).toBe(200);
  const add = async (title: string, day: string, monthly: number, due: string) => {
    const r = await alice.post(`${ws}/projects/QA/items`, { data: { title, due_date: due, fields: { monthly, balance: monthly, pay_day: `2025-01-${day}` } } });
    expect(r.status()).toBe(201);
    return (await r.json()) as { number: number; version: number };
  };
  const paid = await add("Ödəyən Müştəri", "10", 410, `${month(0)}-10`);
  expect((await alice.patch(`${ws}/projects/QA/items/${String(paid.number)}`, { data: { version: paid.version, fields: { paid: true } } })).status()).toBe(200);
  await add("Gələn Müştəri", "31", 530, `${month(0)}-28`);
  await add("Gecikən Müştəri", "05", 700, `${month(-2)}-05`);
  await alice.dispose();
});

test("every coming month of the year shows the expected payments", async ({ page }) => {
  await page.goto(`${seed.url}?view=calendar&cal=${month(1)}`);
  const day = (m: string, d: string) => page.locator(`[data-day="${m}-${d}"]`).getByTestId("calendar-next");
  const last = (m: string) => new Date(Date.UTC(Number(m.slice(0, 4)), Number(m.slice(5)), 0)).toISOString().slice(8, 10);
  for (let n = 1; n <= 12; n++) {
    await expect(page.getByTestId("calendar-grid")).toBeVisible();
    await expect(day(month(n), "10")).toContainText("Ödəyən Müştəri");
    await expect(day(month(n), "10")).toContainText("410");
    await expect(day(month(n), "05")).toContainText("700");
    await expect(day(month(n), last(month(n)))).toContainText("Gələn Müştəri");
    if (n === 1 && shot) await page.screenshot({ path: `${shot}/year-1.png` });
    if (n === 12 && shot) await page.screenshot({ path: `${shot}/year-12.png` });
    await page.getByRole("button", { name: "Növbəti ay" }).click();
  }
  // The thirteenth month is beyond the plan.
  await expect(page.getByTestId("calendar-next").filter({ hasText: "Ödəyən" })).toHaveCount(0);
});

test("an expected payment opens the customer, and phones list it too", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`${seed.url}?view=calendar&cal=${month(3)}`);
  const list = page.getByTestId("calendar-agenda");
  await expect(list.getByTestId("calendar-next")).toHaveCount(3);
  if (shot) await page.screenshot({ path: `${shot}/year-phone.png` });
  await list.getByRole("button", { name: /Ödəyən Müştəri.*Gözlənilən ödəniş/ }).click();
  await expect(page.getByRole("dialog", { name: "QA-1" })).toBeVisible();
});
