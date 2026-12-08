import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// create_linked (ADR-0079): a new item gets a linked item in another project
// with a fixed field value, configured on the automations page.
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/projects`, { data: { key: "POL", name: "Polislər" } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "kind", name: "Növ", type: "select", options: { choices: [{ label: "KASKO" }, { label: "İcbari" }] } },
  })).status()).toBe(201);
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/kind`, { data: {} })).status()).toBe(200);
  await alice.dispose();
});

test("a new item gets a linked item with a fixed value", async ({ page }) => {
  await page.goto(`/w/${seed.ws}/settings/automations`);
  await page.getByRole("button", { name: "Yeni qayda" }).click();
  await page.getByLabel(/^Ad/).fill("Yeni lizinqə KASKO");
  await page.getByRole("button", { name: "Şərt əlavə et" }).click();
  await page.getByLabel("Sahə", { exact: true }).selectOption("project");
  await page.getByLabel("Dəyər", { exact: true }).fill("QA");
  await page.getByLabel("Əməliyyat", { exact: true }).selectOption("create_linked");
  await page.getByLabel("Hədəf layihə").selectOption("POL");
  await page.getByLabel("Sabit sahə").selectOption("kind");
  await page.getByLabel("Dəyər").last().selectOption({ label: "KASKO" });
  await page.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Yeni lizinqə KASKO")).toBeVisible();
  await expect(page.getByText("Əlaqəli tapşırıq yarat (POL: Növ)")).toBeVisible();

  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Lizinq 1" } })).status()).toBe(201);
  type List = { items: { title: string; fields: Record<string, unknown> }[] };
  await expect.poll(async () => ((await (await alice.get(`workspaces/${seed.ws}/projects/POL/items`)).json()) as List).items.map((i) => i.title), {
    timeout: 15_000,
  }).toEqual(["Lizinq 1"]);
  await alice.dispose();

  await page.goto(`/w/${seed.ws}/p/QA?item=1`);
  await expect(page.getByRole("dialog", { name: "QA-1" }).getByText("POL-1")).toBeVisible();
});
