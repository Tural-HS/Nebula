import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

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
  await page.getByRole("button", { name: "Yeni tapşırıq" }).click();
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await expect(dialog.getByLabel("Tip")).toHaveValue("bug");
  await expect(dialog.getByLabel("Son tarix")).toHaveCount(0);
  await expect(dialog.getByLabel("İcraçı")).toBeVisible();
});
