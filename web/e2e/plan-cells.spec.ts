import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// ADR-0084: multi-choice and long-text cells edit in the table through a
// small dialog, and a calendar can place items by a date field instead of
// the due date (no due date, so nothing reaches the due-date digest).
test.use({ storageState: authFile("alice") });

let seed: Seed;
let topics: Record<string, string> = {};
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const f = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "pc_topics", name: "Mövzular", type: "multi_select", options: { choices: [{ label: "Lizinq" }, { label: "Kredit" }, { label: "Tətbiq" }] } },
  });
  expect(f.status()).toBe(201);
  topics = Object.fromEntries(((await f.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "pc_note", name: "Qeyd", type: "long_text" } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "pc_day", name: "Paylaşım tarixi", type: "date" } })).status()).toBe(201);
  for (const k of ["pc_topics", "pc_note", "pc_day"]) expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/${k}`, { data: {} })).ok()).toBe(true);
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Plan postu", fields: { pc_day: "2026-12-10" } } })).status()).toBe(201);
  await alice.dispose();
});

test("multi-choice and long-text cells edit in the table", async ({ page }) => {
  await page.goto(`${seed.url}?cols=key,title,field.pc_topics,field.pc_note&q=Plan`);
  const row = page.getByRole("row").filter({ hasText: "Plan postu" });
  await row.getByRole("button", { name: /Mövzular dəyiş/ }).click();
  const dialog = page.getByRole("dialog", { name: /Mövzular dəyiş/ });
  await dialog.getByRole("checkbox", { name: "Lizinq" }).check();
  await dialog.getByRole("checkbox", { name: "Tətbiq" }).check();
  await dialog.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(dialog).toBeHidden();
  await expect(row).toContainText("Lizinq");
  await expect(row).toContainText("Tətbiq");

  await row.getByRole("button", { name: /Qeyd dəyiş/ }).click();
  const note = page.getByRole("dialog", { name: /Qeyd dəyiş/ });
  await note.getByRole("textbox").fill("Karusel, 5 slayd");
  await note.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(row).toContainText("Karusel, 5 slayd");

  // The item is still closed: clicks inside the dialog never reach the row.
  await expect(page).not.toHaveURL(/item=/);
  const alice = await apiAs("alice");
  const items = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/items?q=Plan`)).json()) as { items: { fields: Record<string, unknown> }[] };
  expect([...(items.items[0]?.fields.pc_topics as string[])].sort()).toEqual([topics.Lizinq, topics.Tətbiq].sort());
  await alice.dispose();
});

test("a calendar places items by a date field", async ({ page }) => {
  await page.goto(`${seed.url}?view=calendar&cal=2026-12&date=pc_day&q=Plan`);
  await expect(page.getByRole("combobox", { name: "Təqvim tarixi" })).toHaveValue("pc_day");
  const grid = page.getByTestId("calendar-grid");
  await expect(grid.getByText("Plan postu")).toBeVisible();
  await page.getByRole("combobox", { name: "Təqvim tarixi" }).selectOption("");
  await expect(page).not.toHaveURL(/date=/);
  await expect(page.getByRole("complementary", { name: "Son tarixi yoxdur" }).getByText("Plan postu")).toBeVisible();
});
