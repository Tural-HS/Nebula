import { apiAs, authFile, expect, seedWorkspace, test, type Seed, openNewItemForm } from "./fixtures";

test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
});

test("create an item, edit it in the panel and see its history", async ({ page }) => {
  await page.goto(seed.url);
  await openNewItemForm(page);
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await dialog.getByLabel("Başlıq").fill("Ödəniş səhifəsi yavaşdır");
  await dialog.getByLabel("İcraçı").selectOption({ label: "Bob Developer" });
  await dialog.getByRole("button", { name: "Yarat" }).click();

  // Creating opens the new item's panel.
  const panel = page.getByRole("dialog", { name: "QA-1" });
  await expect(panel).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "QA-1 yaradıldı" })).toBeVisible(); // the toast, not a spinner

  await panel.getByLabel("Status").selectOption({ label: "In Progress" });
  await expect(panel.getByLabel("Status")).toHaveValue(/.+/);
  const title = panel.getByLabel("Başlıq");
  await title.fill("Ödəniş səhifəsi çox yavaşdır");
  await title.press("Enter");

  await panel.getByRole("tab", { name: "Aktivlik" }).click();
  await expect(panel.getByText("statusu dəyişdi")).toBeVisible();
  await expect(panel.getByText("başlığı dəyişdi")).toBeVisible();
  await expect(panel.getByText("tapşırığı yaratdı")).toBeVisible();

  await panel.getByRole("button", { name: "Bağla" }).click();
  const row = page.getByRole("row").filter({ hasText: "QA-1" });
  await expect(row).toContainText("Ödəniş səhifəsi çox yavaşdır");
  await expect(row).toContainText("In Progress");
});

test("search filters the table", async ({ page }) => {
  await page.goto(seed.url);
  await openNewItemForm(page);
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await dialog.getByLabel("Başlıq").fill("Unikal axtarış sözü zebra");
  await dialog.getByRole("button", { name: "Yarat" }).click();
  // Creating opens the item's panel. Wait for the form to close first: it has
  // a "Bağla" button of its own, which would otherwise match while closing.
  await expect(dialog).toBeHidden();
  await page.getByRole("dialog", { name: /^QA-\d+$/ }).getByRole("button", { name: "Bağla" }).click();

  await page.getByRole("searchbox", { name: "Axtar…" }).fill("zebra");
  await expect(page.getByRole("row").filter({ hasText: "zebra" })).toHaveCount(1);
  await expect(page.getByRole("row").filter({ hasText: "Ödəniş" })).toHaveCount(0);
  await expect(page).toHaveURL(/q=zebra/); // filters are shareable links
});

test("arrow keys move between rows; Enter opens the focused one", async ({ page }) => {
  const alice = await apiAs("alice");
  for (const title of ["Ox birinci", "Ox ikinci", "Ox üçüncü"]) {
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title } })).status()).toBe(201);
  }
  await alice.dispose();
  await page.goto(seed.url + "?q=Ox"); // newest first
  await expect(page.getByRole("row").filter({ hasText: "Ox " })).toHaveCount(3);
  await page.getByRole("button", { name: "Ox üçüncü" }).focus();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("button", { name: "Ox ikinci" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("button", { name: "Ox birinci" })).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(page.getByRole("button", { name: "Ox ikinci" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/[?&]item=4/);
});

test("a dialog closes on a click outside it and on its close button", async ({ page }) => {
  await page.goto(seed.url);
  await openNewItemForm(page);
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  await expect(dialog).toBeVisible();
  // A press inside released outside (selecting text) keeps it open.
  const title = dialog.getByLabel("Başlıq");
  const box = await title.boundingBox();
  if (!box) throw new Error("no title field");
  await page.mouse.move(box.x + 5, box.y + 5);
  await page.mouse.down();
  await page.mouse.move(3, 3);
  await page.mouse.up();
  await expect(dialog).toBeVisible();
  // The backdrop: the top-left corner of the page, outside the centred dialog.
  await page.mouse.click(3, 3);
  await expect(dialog).toBeHidden();

  await openNewItemForm(page);
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Bağla" }).click();
  await expect(dialog).toBeHidden();
});
