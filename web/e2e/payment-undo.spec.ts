import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Undoing a "paid" tick (ADR-0135): the person who ticked gets "Geri al" in
// the toast, which takes back the payment and what its rule did; an admin
// reverts the last payment of the day from the card's "…" menu. Synthetic
// customers and amounts.

let seed: Seed;
const lastMonth = () => {
  const d = new Date();
  d.setDate(1);
  d.setMonth(d.getMonth() - 1);
  return `${String(d.getFullYear())}-${String(d.getMonth() + 1).padStart(2, "0")}-05`;
};

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  const ws = `workspaces/${seed.ws}`;
  const field = async (data: Record<string, unknown>, position: number) => {
    expect((await alice.post(`${ws}/fields`, { data })).status()).toBe(201);
    expect((await alice.put(`${ws}/item-types/task/fields/${String(data.key)}`, { data: { position } })).status()).toBe(200);
  };
  await field({ key: "monthly", name: "Aylıq ödəniş", type: "number", options: { unit: "₼" } }, 1);
  await field({ key: "balance", name: "Qalıq", type: "number", options: { unit: "₼" } }, 2);
  await field({ key: "paid", name: "Ödədi", type: "boolean" }, 3);
  await field({ key: "loan_date", name: "Ödəniş günü", type: "date" }, 4);
  // The project's cycle names its paid field: a tick of it is a payment.
  expect((await alice.put(`${ws}/projects/QA/cycle`, { data: {
    enabled: false, day_of_month: 1, clear_fields: ["paid"], refill: [{ target: "balance", source: "monthly" }],
    due_day_field: "loan_date", paid_field: "paid",
  } })).status()).toBe(200);
  // Paying clears the balance, as in the payments project.
  expect((await alice.post(`${ws}/automations`, { data: {
    name: "Ödəyəndə Qalıq silinsin", trigger: "item.updated",
    conditions: [
      { field: "project", op: "eq", value: "QA" },
      { field: "changed", op: "includes", value: "fields.paid" },
      { field: "fields.paid", op: "eq", value: true },
    ],
    actions: [{ type: "set_field", key: "balance", value: null }],
  } })).status()).toBe(201);
  for (const title of ["Müştəri Bir", "Müştəri İki"]) {
    expect((await alice.post(`${ws}/projects/QA/items`, { data: { title, due_date: lastMonth(),
      fields: { monthly: 120, balance: 40, loan_date: "2025-04-05" } } })).status()).toBe(201);
  }
  await alice.dispose();
});

const fieldsOf = async (n: number) => {
  const alice = await apiAs("alice");
  const it = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/items/${String(n)}`)).json()) as { fields: Record<string, unknown> };
  await alice.dispose();
  return it.fields;
};

test.describe("member", () => {
  test.use({ storageState: authFile("bob") });

  test("undoes the payment from the toast", async ({ page }) => {
    await page.goto(`${seed.url}?cols=key,title,field.balance,field.paid`);
    const cell = page.getByRole("checkbox", { name: "Ödədi, QA-1" });
    await cell.click();
    await expect(cell).toHaveAttribute("aria-checked", "true");
    // The rule clears the balance in the background.
    await expect.poll(async () => (await fieldsOf(1)).balance ?? null).toBeNull();
    const toast = page.getByRole("status").filter({ hasText: "QA-1: ödəniş qeydə alındı" });
    await toast.getByRole("button", { name: "Geri al" }).click();
    await expect(page.getByRole("status").filter({ hasText: "QA-1: ödəniş geri alındı" })).toBeVisible();
    await expect(page.getByRole("checkbox", { name: "Ödədi, QA-1" })).toHaveAttribute("aria-checked", "false");
    // The payment and its rule's edit are both taken back, and no rule ran on the undo.
    await expect.poll(async () => (await fieldsOf(1)).balance).toBe(40);
    expect((await fieldsOf(1)).paid ?? null).toBeNull();
  });
});

test.describe("admin", () => {
  test.use({ storageState: authFile("alice") });

  test("reverts the last payment from the card's menu", async ({ page }) => {
    const bob = await apiAs("bob");
    const path = `workspaces/${seed.ws}/projects/QA/items/2`;
    const version = ((await (await bob.get(path)).json()) as { version: number }).version;
    const res = await bob.patch(path, { data: { version, fields: { paid: true } } });
    expect(res.status()).toBe(200);
    expect(((await res.json()) as { payment?: { event_id: number } }).payment?.event_id).toBeGreaterThan(0);
    // Not hers, and long enough ago for nobody but an admin: the member's own undo still works, admins use the card.
    expect((await bob.get(`workspaces/${seed.ws}/projects/QA/items/2/payments/last`)).status()).toBe(403);
    await bob.dispose();
    await expect.poll(async () => (await fieldsOf(2)).balance ?? null).toBeNull();

    await page.goto(`${seed.url}?item=2`);
    const panel = page.getByRole("dialog", { name: "QA-2" });
    await panel.getByText("⋯").click();
    await panel.getByRole("button", { name: "Son ödənişi geri al" }).click();
    const confirm = page.getByRole("dialog", { name: "QA-2: son ödənişi geri al" });
    await expect(confirm).toContainText("Yalnız ödəniş günü mümkündür.");
    await confirm.getByRole("button", { name: "Geri al" }).click();
    await expect(page.getByRole("status").filter({ hasText: "QA-2: ödəniş geri alındı" })).toBeVisible();
    await expect.poll(async () => (await fieldsOf(2)).balance).toBe(40);
    // Nothing left to revert: the menu no longer offers it.
    await page.reload();
    await page.getByRole("dialog", { name: "QA-2" }).getByText("⋯").click();
    await expect(page.getByRole("button", { name: "Son ödənişi geri al" })).toHaveCount(0);
  });

  test("on a phone the card offers it too", async ({ page }) => {
    const alice = await apiAs("alice");
    const path = `workspaces/${seed.ws}/projects/QA/items/1`;
    const version = ((await (await alice.get(path)).json()) as { version: number }).version;
    expect((await alice.patch(path, { data: { version, fields: { paid: true } } })).status()).toBe(200);
    await alice.dispose();
    await page.setViewportSize({ width: 390, height: 844 });
    // A busy server's first "too many requests" must not hide the action.
    await page.route("**/items/1/payments/last", (route) => route.fulfill({ status: 429, json: { error: { code: "rate_limited", message: "slow down" } } }), { times: 1 });
    await page.goto(`${seed.url}?item=1`);
    const panel = page.getByRole("dialog", { name: "QA-1" });
    await panel.getByLabel("Digər əməliyyatlar").click();
    const button = panel.getByRole("button", { name: "Son ödənişi geri al" });
    await expect(button).toBeVisible();
    const box = await button.boundingBox();
    expect((box?.x ?? 999) + (box?.width ?? 0)).toBeLessThanOrEqual(390);
    await button.click();
    await page.getByRole("dialog", { name: "QA-1: son ödənişi geri al" }).getByRole("button", { name: "Geri al" }).click();
    await expect.poll(async () => (await fieldsOf(1)).paid ?? null).toBeNull();
  });
});
