import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Active / passive items (ADR-0131): a finished customer is made passive from
// the bulk bar with its linked payment; the main table hides it, the
// "Arxiv (passiv)" filter shows it with a badge, and its card makes it
// active again together with the payment. Synthetic data.
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const ok = async (p: Promise<{ status: () => number }>, want: number) => { expect((await p).status()).toBe(want); };
  await ok(alice.post(`workspaces/${seed.ws}/projects`, { data: { key: "PAY", name: "Ödənişlər" } }), 201);
  await ok(alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "nv", name: "Müqavilə", type: "text" } }), 201);
  await ok(alice.put(`workspaces/${seed.ws}/item-types/task/fields/nv`, { data: {} }), 200);
  // The lease reads its payments by contract number: the link the cascade follows.
  await ok(alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "late_now", name: "Gecikmə", type: "formula",
    options: { formula: { expression: "@link_overdue", scale: 0, link: { project: "PAY", match: "nv" } } } } }), 201);
  await ok(alice.put(`workspaces/${seed.ws}/item-types/task/fields/late_now`, { data: {} }), 200);
  await ok(alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Lizinq Bir", fields: { nv: "C-1" } } }), 201);
  await ok(alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Lizinq İki", fields: { nv: "C-2" } } }), 201);
  await ok(alice.post(`workspaces/${seed.ws}/projects/PAY/items`, { data: { title: "Ödəniş Bir", fields: { nv: "C-1" } } }), 201);
  await alice.dispose();
});

test("make a customer passive with its payment, find it in the archive, make it active again", async ({ page }) => {
  await page.goto(seed.url);
  await expect(page.getByRole("row").filter({ hasText: "QA-1" })).toBeVisible();
  await page.getByRole("checkbox", { name: "QA-1 seç" }).check();
  const bar = page.getByRole("toolbar", { name: "Seçilmiş tapşırıqlar üçün əməliyyatlar" });
  await bar.getByRole("button", { name: "Passiv et" }).click();

  const dialog = page.getByRole("dialog", { name: "Passiv et" });
  const linked = dialog.getByTestId("passive-linked");
  await expect(linked).toContainText("PAY-1");
  await expect(linked.getByRole("checkbox")).toBeChecked();
  await dialog.getByRole("button", { name: "2 qeydi passiv et" }).click();
  await expect(page.getByRole("status").filter({ hasText: "2 qeyd passiv edildi" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "QA-1" })).toBeHidden();
  await expect(page.getByRole("row").filter({ hasText: "QA-2" })).toBeVisible();

  // The archive filter shows it, marked.
  await page.getByLabel("Vəziyyət", { exact: true }).selectOption({ label: "Arxiv (passiv)" });
  const row = page.getByRole("row").filter({ hasText: "QA-1" });
  await expect(row).toBeVisible();
  await expect(row.getByTestId("passive-badge")).toHaveText("Passiv");
  await expect(page.getByRole("row").filter({ hasText: "QA-2" })).toBeHidden();
  await expect(page).toHaveURL(/state=passive/);

  // The payment left its project's main table too.
  const alice = await apiAs("alice");
  const payments = async (q = "") =>
    ((await (await alice.get(`workspaces/${seed.ws}/projects/PAY/items${q}`)).json()) as { items: { key: string }[] }).items.map((i) => i.key);
  expect(await payments()).toEqual([]);
  expect(await payments("?state=passive")).toEqual(["PAY-1"]);

  // Its card: badge and "Aktiv et", the payment offered again.
  await page.goto(`${seed.url}?state=passive&item=1`);
  const card = page.getByRole("dialog", { name: "QA-1" });
  await expect(card.getByTestId("passive-badge")).toBeVisible();
  await card.getByRole("button", { name: "Aktiv et" }).click();
  const back = page.getByRole("dialog", { name: "Aktiv et" });
  await expect(back.getByTestId("passive-linked")).toContainText("PAY-1");
  await back.getByRole("button", { name: "2 qeydi aktiv et" }).click();
  await expect(page.getByRole("status").filter({ hasText: "2 qeyd aktiv edildi" })).toBeVisible();
  await expect.poll(() => payments()).toEqual(["PAY-1"]);
  await alice.dispose();
});
