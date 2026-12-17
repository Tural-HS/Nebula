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
  for (const title of ["Oxqz birinci", "Oxqz ikinci", "Oxqz üçüncü"]) {
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title } })).status()).toBe(201);
  }
  await alice.dispose();
  await page.goto(seed.url + "?q=Oxqz"); // newest first; search matches inside words (ADR-0140), so a rare word
  await expect(page.getByRole("row").filter({ hasText: "Oxqz " })).toHaveCount(3);
  await page.getByRole("button", { name: "Oxqz üçüncü" }).focus();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("button", { name: "Oxqz ikinci" })).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(page.getByRole("button", { name: "Oxqz birinci" })).toBeFocused();
  await page.keyboard.press("ArrowUp");
  await expect(page.getByRole("button", { name: "Oxqz ikinci" })).toBeFocused();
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

test("the wide item panel closes on a click on empty page space; a row click switches it", async ({ page }) => {
  const alice = await apiAs("alice");
  const numbers: number[] = [];
  for (const title of ["Panel birinci", "Panel ikinci"]) {
    const r = await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title } });
    expect(r.status()).toBe(201);
    numbers.push(((await r.json()) as { number: number }).number);
  }
  await alice.dispose();
  await page.goto(seed.url + `?q=Panel&item=${String(numbers[0])}`);
  await expect(page.getByRole("dialog", { name: `QA-${String(numbers[0])}` })).toBeVisible();
  // Another row: the panel switches to it and stays open.
  await page.getByRole("row").filter({ hasText: "Panel ikinci" }).click({ position: { x: 400, y: 10 } });
  const second = page.getByRole("dialog", { name: `QA-${String(numbers[1])}` });
  await expect(second).toBeVisible();
  // Empty space below the rows: the panel closes, as on a backdrop.
  const table = await page.getByRole("table").boundingBox();
  if (!table) throw new Error("no table");
  await page.mouse.click(table.x + 40, table.y + table.height - 20);
  await expect(second).toBeHidden();
  await expect(page).not.toHaveURL(/[?&]item=/);
});
