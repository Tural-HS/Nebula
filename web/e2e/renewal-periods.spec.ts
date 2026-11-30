import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Renewal (ADR-0073/0074): Done creates the next period's item within a
// scheduler minute and closes the old one; the drawer switches between them.
test.use({ storageState: authFile("alice") });

let seed: Seed;
let first = 0;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  for (const [key, name] of [["pp_start", "Başlanğıc"], ["pp_end", "Bitmə"]] as const) {
    expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key, name, type: "date" } })).status()).toBe(201);
  }
  const st = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "pp_st", name: "Yeniləmə statusu", type: "select", options: { choices: [{ label: "Gözləyir" }, { label: "Görüldü" }] } },
  });
  expect(st.status()).toBe(201);
  const ids = Object.fromEntries(((await st.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  for (const k of ["pp_start", "pp_end", "pp_st"]) expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/${k}`, { data: {} })).ok()).toBe(true);
  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as Record<string, unknown>;
  expect((await alice.put(`workspaces/${seed.ws}/projects/QA/rules`, {
    data: { ...rules, reminders: [{ field: "pp_end", days: 7, status_field: "pp_st", pending: ids["Gözləyir"], done: ids["Görüldü"], renew_from: "pp_start" }] },
  })).ok()).toBe(true);
  const it = await alice.post(`workspaces/${seed.ws}/projects/QA/items`, {
    data: { title: "KASKO polisi", fields: { pp_start: "2025-12-04", pp_end: "2026-12-04", pp_st: ids["Görüldü"] } },
  });
  expect(it.status()).toBe(201);
  first = ((await it.json()) as { number: number }).number;
  // The worker's scheduler runs every minute.
  await expect.poll(async () => ((await (await alice.get(`workspaces/${seed.ws}/projects/QA/items/${String(first)}/periods`)).json()) as { periods: unknown[] }).periods.length,
    { timeout: 90_000, intervals: [2_000] }).toBe(2);
  await alice.dispose();
});

test("the drawer switches between the periods of a renewed item", async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto(`${seed.url}?item=${String(first)}`);
  const tabs = page.getByRole("navigation", { name: "Dövrlər" });
  await expect(tabs.getByRole("link", { name: "2025–2026" })).toHaveAttribute("aria-current", "page");
  await tabs.getByRole("link", { name: "2026–2027" }).click();
  await expect(page).toHaveURL(new RegExp(`item=${String(first + 1)}`));
  await expect(tabs.getByRole("link", { name: "2026–2027" })).toHaveAttribute("aria-current", "page");
  // The old period is archived: out of the open list (SIG's default view).
  await page.goto(`${seed.url}?category=todo`);
  await expect(page.getByRole("row", { name: /KASKO polisi/ })).toHaveCount(1);
});
