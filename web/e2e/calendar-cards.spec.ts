import { apiAs, expect, test, authFile, seedWorkspace, type Seed } from "./fixtures";

// Calendar cards show the view's select fields as coloured chips, and a
// project can name the type new items get (ADR-0087).
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  const f = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "cc_format", name: "Format", type: "select", options: { choices: [{ label: "Reels", color: "#e11d48" }, { label: "Story" }] } },
  });
  expect(f.status()).toBe(201);
  const ids = Object.fromEntries(((await f.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/cc_format`, { data: {} })).ok()).toBe(true);
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, {
    data: { title: "Kampaniya postu", due_date: "2031-03-10", fields: { cc_format: ids.Reels } },
  })).status()).toBe(201);
  await alice.dispose();
});

test("cards show the chosen select fields as coloured chips", async ({ page }) => {
  await page.goto(`${seed.url}?view=calendar&cal=2031-03`);
  const card = page.locator('[data-day="2031-03-10"]').getByTestId("calendar-item");
  await expect(card).toContainText("Kampaniya postu");
  await expect(card.getByTestId("calendar-chips")).toHaveCount(0);

  await page.getByText("Kartda göstər").click();
  await page.getByRole("checkbox", { name: "Format" }).click();
  await expect(page).toHaveURL(/field\.cc_format/);
  await expect(card.getByTestId("calendar-chips")).toHaveText("Reels");
  await expect(card).toHaveAttribute("data-accent", "#e11d48");
  await expect(card).toHaveAccessibleName(/Kampaniya postu, .+, Reels/);
});

test("a project's default type is used for new items", async ({ page }) => {
  const alice = await apiAs("alice");
  const types = ((await (await alice.get(`workspaces/${seed.ws}/item-types`)).json()) as { item_types: { id: string; key: string; name: string; workflow_id: string }[] }).item_types;
  const bug = types.find((t) => t.key !== "task");
  if (!bug) throw new Error("no non-task item type");
  await page.goto(`${seed.url}/settings`);
  await page.getByLabel("Yeni işin növü").selectOption(bug.id);
  await page.getByRole("button", { name: "Yadda saxla" }).first().click();
  await expect.poll(async () => ((await (await alice.get(`workspaces/${seed.ws}/projects/QA`)).json()) as { default_type_id: string | null }).default_type_id).toBe(bug.id);
  await page.goto(seed.url);
  await expect(page.getByText(`Yeni ${bug.name}`, { exact: false }).first()).toBeVisible();
  await alice.dispose();
});
