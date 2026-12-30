import type { Page } from "@playwright/test";

import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// ---------------------------------------------------------------------------
// Working in a phone's list (ADR-0154): editing a table cell in a sheet,
// picking rows for a bulk change, and seeing which filters are on.
// ---------------------------------------------------------------------------

test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeEach(async ({ page }) => {
  test.skip((page.viewportSize()?.width ?? 0) >= 768, "phones only");
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  for (const title of ["Birinci iş", "İkinci iş", "Üçüncü iş"]) {
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title } })).status()).toBe(201);
  }
  await alice.dispose();
});

const row = (page: Page, name: string) => page.getByRole("row").filter({ hasText: name });
async function openTable(page: Page): Promise<void> {
  await page.goto(seed.url);
  await page.getByRole("group", { name: "Siyahı görünüşü" }).getByRole("button", { name: "Cədvəl" }).tap();
  await expect(row(page, "Birinci iş")).toBeVisible();
}

test("a tapped cell is edited in a sheet and the card stays closed", async ({ page }) => {
  await openTable(page);
  const cell = row(page, "Birinci iş").getByRole("button", { name: /Status dəyiş/ });
  await cell.scrollIntoViewIfNeeded();
  await cell.tap();
  const sheet = page.getByRole("dialog", { name: "Status" });
  await expect(sheet).toContainText("Birinci iş");
  await sheet.getByRole("button", { name: "In Progress" }).tap();
  await expect(sheet).toHaveCount(0);
  await expect(row(page, "Birinci iş")).toContainText("In Progress");
  expect(new URL(page.url()).searchParams.get("item")).toBeNull();
  await page.reload();
  await expect(row(page, "Birinci iş")).toContainText("In Progress"); // saved, not only shown
});

test("the table's rows are picked and changed together", async ({ page }) => {
  await openTable(page);
  await page.getByRole("button", { name: "Seç", exact: true }).tap();
  const bar = page.getByTestId("bulk-bar");
  await expect(bar.getByRole("button", { name: "Status" })).toBeDisabled();
  await row(page, "Birinci iş").getByRole("checkbox").tap();
  await row(page, "İkinci iş").getByRole("checkbox").tap();
  await expect(bar).toContainText("2 seçilib");
  await bar.getByRole("button", { name: "Status" }).tap();
  await page.getByRole("dialog", { name: "Statusu dəyiş" }).getByRole("button", { name: "In Progress" }).tap();
  await expect(bar).toHaveCount(0);
  await expect(row(page, "Birinci iş")).toContainText("In Progress");
  await expect(row(page, "İkinci iş")).toContainText("In Progress");
  await expect(row(page, "Üçüncü iş")).not.toContainText("In Progress");
});

test("holding a card starts picking, and a tap then ticks instead of opening", async ({ page }) => {
  await page.goto(seed.url);
  const cards = page.getByTestId("phone-cards");
  const first = await cards.getByRole("button", { name: /Birinci iş/ }).boundingBox();
  if (!first) throw new Error("layout not ready");
  const at = { x: first.x + 40, y: first.y + 20 };
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [at] });
  await expect(page.getByTestId("bulk-bar")).toContainText("1 seçilib");
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  await expect(page.getByTestId("bulk-bar")).toContainText("1 seçilib"); // letting go did not untick it
  await cards.getByRole("checkbox", { checked: false }).first().tap();
  await expect(page.getByTestId("bulk-bar")).toContainText("2 seçilib");
  expect(new URL(page.url()).searchParams.get("item")).toBeNull();
  await page.getByRole("button", { name: "Seçimi ləğv et" }).tap();
  await expect(cards.getByRole("checkbox")).toHaveCount(0);
});

test("deleting several items works on a phone and asks first", async ({ page }) => {
  await page.goto(seed.url);
  await page.getByRole("button", { name: "Seç", exact: true }).tap();
  const boxes = page.getByTestId("phone-cards").getByRole("checkbox");
  await boxes.nth(0).tap();
  await boxes.nth(1).tap();
  await page.getByTestId("bulk-bar").getByRole("button", { name: "Digər" }).tap();
  await page.getByRole("dialog", { name: "Digər əməliyyatlar" }).getByRole("button", { name: /Sil/ }).tap();
  await expect(boxes).toHaveCount(3); // nothing yet: the question is open
  await page.getByRole("dialog").getByRole("button", { name: "2 tapşırığı sil" }).tap();
  await expect(page.getByTestId("phone-cards").getByRole("button", { name: /iş/ })).toHaveCount(1);
});

test("an applied filter shows above the list and is removed with one tap", async ({ page }) => {
  await page.goto(`${seed.url}?assignee=none`);
  const chip = page.getByRole("list", { name: /filtr/i }).getByRole("button").first();
  await expect(chip).toBeVisible();
  await chip.tap();
  await expect(chip).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get("assignee")).toBeNull();
});
