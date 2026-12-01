import { apiAs, authFile, expect, seedWorkspace, test, type Seed, openNewItemForm } from "./fixtures";

// The new item dialog follows the project: it starts with the type most
// items have and hides the due date in a register whose items have none.
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  for (const title of ["Lizinq 1", "Lizinq 2"]) {
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title, type: "bug" } })).status()).toBe(201);
  }
  await alice.dispose();
});

test("a register without due dates opens the dialog with its type and no due date", async ({ page }) => {
  await page.goto(seed.url);
  await expect(page.getByText("Lizinq 2")).toBeVisible();
  await openNewItemForm(page);
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await expect(dialog.getByLabel("Tip")).toHaveValue("bug");
  await expect(dialog.getByLabel("Son tarix")).toHaveCount(0);
  await expect(dialog.getByLabel("İcraçı")).toBeVisible();
});

test("the add row at the end of the table creates items in place", async ({ page }) => {
  await page.goto(seed.url);
  await expect(page.getByRole("button", { name: "Yeni tapşırıq", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "Yeni bug" }).click();
  const input = page.getByRole("textbox", { name: "Yeni bug" });
  await input.fill("Lizinq 3");
  await input.press("Enter");
  await expect(page.getByRole("row").filter({ hasText: "Lizinq 3" })).toBeVisible();
  await expect(input).toHaveValue("");
  await expect(input).toBeFocused();
  await input.press("Escape");
  await expect(input).toHaveCount(0);

  const alice = await apiAs("alice");
  type List = { items: { title: string; type: { key: string } }[] };
  const items = ((await (await alice.get(`workspaces/${seed.ws}/projects/QA/items`)).json()) as List).items;
  expect(items.find((i) => i.title === "Lizinq 3")?.type.key).toBe("bug");
  await alice.dispose();
});
