import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Renewal dates (ADR-0072): a reminder date with a status field colours by
// its own date until the renewal is done; coloured choices show as chips.
test.use({ storageState: authFile("alice") });

const day = (n: number) => {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return `${String(d.getFullYear())}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "kasko_rc", name: "KASKO bitmə", type: "date" } })).status()).toBe(201);
  const st = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "kasko_rc_st", name: "KASKO statusu", type: "select", options: { choices: [{ label: "Gözləyir", color: "#d97706" }, { label: "Görüldü", color: "#16a34a" }] } },
  });
  expect(st.status()).toBe(201);
  const ids = Object.fromEntries(((await st.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  for (const k of ["kasko_rc", "kasko_rc_st"]) expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/${k}`, { data: {} })).ok()).toBe(true);
  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as Record<string, unknown>;
  expect((await alice.put(`workspaces/${seed.ws}/projects/QA/rules`, {
    data: { ...rules, reminders: [{ field: "kasko_rc", days: 7, status_field: "kasko_rc_st", pending: ids["Gözləyir"], done: ids["Görüldü"] }] },
  })).ok()).toBe(true);
  for (const [title, n, s] of [["Keçmiş gözləyir", -3, ids["Gözləyir"]], ["Keçmiş görüldü", -3, ids["Görüldü"]], ["Bu gün bitir", 0, undefined], ["Gələn ay", 30, undefined]] as const) {
    const fields: Record<string, string> = { kasko_rc: day(n) };
    if (s) fields.kasko_rc_st = s;
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title, fields } })).status()).toBe(201);
  }
  await alice.dispose();
});

test("renewal dates colour by their own date until done; choices show their colour", async ({ page }) => {
  await page.goto(`${seed.url}?cols=key,title,field.kasko_rc,field.kasko_rc_st`);
  const row = (name: RegExp) => page.getByRole("row", { name });
  await expect(row(/Keçmiş gözləyir/).locator("[data-late='1']")).toHaveCount(1);
  await expect(row(/Keçmiş gözləyir/).locator("[data-choice-color='#d97706']")).toHaveText("Gözləyir");
  const chip = row(/Keçmiş gözləyir/).locator("[data-choice-color]");
  expect(await chip.evaluate((el) => getComputedStyle(el).backgroundColor)).not.toBe("rgba(0, 0, 0, 0)");
  await expect(row(/Keçmiş görüldü/).locator("[data-late]")).toHaveCount(0);
  await expect(row(/Keçmiş görüldü/).locator("[data-choice-color='#16a34a']")).toHaveText("Görüldü");
  await expect(row(/Bu gün bitir/).locator("[data-due-today]")).toHaveCount(1);
  await expect(row(/Gələn ay/).locator("[data-late], [data-due-today]")).toHaveCount(0);
});
