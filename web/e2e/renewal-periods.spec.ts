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
  // A lease project whose rows show the policies year by year (ADR-0075).
  const kind = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "pp_kind", name: "Növ", type: "select", options: { choices: [{ label: "KASKO" }, { label: "İcbari" }] } },
  });
  expect(kind.status()).toBe(201);
  const kinds = Object.fromEntries(((await kind.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/pp_kind`, { data: {} })).ok()).toBe(true);
  expect((await alice.post(`workspaces/${seed.ws}/projects`, { data: { key: "LS", name: "Lizinq", visibility: "workspace" } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${seed.ws}/projects/LS/items`, { data: { title: "Müştəri A" } })).status()).toBe(201);
  const qa = (await (await alice.get(`workspaces/${seed.ws}/projects/QA`)).json()) as { id: string };
  const lsRules = (await (await alice.get(`workspaces/${seed.ws}/projects/LS/rules`)).json()) as Record<string, unknown>;
  expect((await alice.put(`workspaces/${seed.ws}/projects/LS/rules`, {
    data: { ...lsRules, periods: { project: qa.id, group_field: "pp_kind", columns: ["pp_end", "pp_st"] } },
  })).ok()).toBe(true);

  const it = await alice.post(`workspaces/${seed.ws}/projects/QA/items`, {
    data: { title: "KASKO polisi", fields: { pp_kind: kinds.KASKO, pp_start: "2025-12-04", pp_end: "2026-12-04", pp_st: ids["Gözləyir"] } },
  });
  expect(it.status()).toBe(201);
  const created = (await it.json()) as { number: number; version: number };
  first = created.number;
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items/${String(first)}/links`, { data: { type: "relates", target: "LS-1" } })).status()).toBe(201);
  expect((await alice.patch(`workspaces/${seed.ws}/projects/QA/items/${String(first)}`, {
    data: { version: created.version, fields: { pp_st: ids["Görüldü"] } },
  })).ok()).toBe(true);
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

test("the lease page shows the policies year by year (ADR-0075)", async ({ page }) => {
  await page.goto(`/w/${seed.ws}/p/LS`);
  const years = page.getByRole("navigation", { name: "İllər" });
  await expect(years.getByRole("link", { name: "Əsas cədvəl" })).toHaveAttribute("aria-current", "page");
  await years.getByRole("link", { name: "2-ci il" }).click();
  const table = page.locator("[data-year-table='2']");
  await expect(table.getByRole("columnheader", { name: "KASKO" })).toBeVisible();
  const row = table.getByRole("row", { name: /Müştəri A/ });
  await expect(row.getByRole("link", { name: `Qeydi aç: QA-${String(first + 1)}` })).toHaveAttribute("href", new RegExp(`/p/QA\\?item=${String(first + 1)}$`));
  // ADR-0076: a cell edits the period item in place.
  await row.getByRole("button", { name: "Bitmə: 4 dek 2027" }).click();
  const input = row.locator("input[type=date]");
  await input.fill("2027-12-10");
  await input.press("Enter");
  await expect(row.getByRole("button", { name: "Bitmə: 10 dek 2027" })).toBeVisible();
  await years.getByRole("link", { name: "1-ci il" }).click();
  const row1 = page.locator("[data-year-table='1']").getByRole("row", { name: /Müştəri A/ });
  await expect(row1.getByText("Görüldü")).toBeVisible();
  await row1.getByRole("button", { name: "Yeniləmə statusu: Görüldü" }).click();
  await row1.locator("select").selectOption({ label: "Gözləyir" });
  await expect(row1.getByRole("button", { name: "Yeniləmə statusu: Gözləyir" })).toBeVisible();
});

test("with a column map the lease table keeps its layout and only mapped cells change by year (ADR-0077)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "ls_kasko_end", name: "KASKO bitmə (icarə)", type: "date" } })).status()).toBe(201);
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/ls_kasko_end`, { data: {} })).ok()).toBe(true);
  const kind = ((await (await alice.get(`workspaces/${seed.ws}/fields/pp_kind`)).json()) as { options: { choices: { id: string; label: string }[] } })
    .options.choices.find((c) => c.label === "KASKO")?.id;
  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/LS/rules`)).json()) as { periods: Record<string, unknown> } & Record<string, unknown>;
  expect((await alice.put(`workspaces/${seed.ws}/projects/LS/rules`, {
    data: { ...rules, periods: { ...rules.periods, columns: [], map: [{ field: "ls_kasko_end", group: kind, from: "pp_end" }] } },
  })).ok()).toBe(true);
  await alice.dispose();

  await page.goto(`/w/${seed.ws}/p/LS?cols=key,title,field.ls_kasko_end`);
  // One table: each year's mapped columns side by side under a year band;
  // a closed year is a narrow strip that opens it again (ADR-0083).
  await expect(page.getByRole("navigation", { name: "İllər" })).toHaveCount(0);
  const row = page.getByRole("row", { name: /Müştəri A/ });
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 1-ci il" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 2-ci il" })).toBeVisible();
  await expect(row.getByRole("button", { name: "KASKO bitmə (icarə) · 1-ci il: 4 dek 2026" })).toBeVisible();
  await expect(row.getByRole("button", { name: /KASKO bitmə \(icarə\) · 2-ci il: \d+ dek 2027/ })).toBeVisible();
  // Three years by default; "+ İl" adds one more.
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 3-cü il" })).toBeVisible();
  await page.getByRole("button", { name: "İl əlavə et" }).click();
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 4-cü il" })).toBeVisible();
  const year1 = page.getByRole("button", { name: "1-ci il", exact: true });
  await expect(year1).toHaveAttribute("aria-expanded", "true");
  await year1.click();
  await expect(year1).toHaveAttribute("aria-expanded", "false");
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 1-ci il" })).toHaveCount(0);
  await year1.click();
  await expect(page.getByRole("columnheader", { name: "KASKO bitmə (icarə) · 1-ci il" })).toBeVisible();
  // Edited in place: it goes to the year-2 policy.
  await row.getByRole("button", { name: /KASKO bitmə \(icarə\) · 2-ci il/ }).click();
  const input = row.locator("input[type=date]");
  await input.fill("2027-12-20");
  await input.press("Enter");
  await expect(row.getByRole("button", { name: "KASKO bitmə (icarə) · 2-ci il: 20 dek 2027" })).toBeVisible();
});

test("an empty next-year cell starts that year by hand (ADR-0086)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "l2_mtpl_end", name: "İcbari bitmə", type: "date" } })).status()).toBe(201);
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/l2_mtpl_end`, { data: {} })).ok()).toBe(true);
  const mtpl = ((await (await alice.get(`workspaces/${seed.ws}/fields/pp_kind`)).json()) as { options: { choices: { id: string; label: string }[] } })
    .options.choices.find((c) => c.label === "İcbari")?.id;
  const qa = (await (await alice.get(`workspaces/${seed.ws}/projects/QA`)).json()) as { id: string };
  expect((await alice.post(`workspaces/${seed.ws}/projects`, { data: { key: "LT", name: "Lizinq 2", visibility: "workspace" } })).status()).toBe(201);
  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/LT/rules`)).json()) as Record<string, unknown>;
  expect((await alice.put(`workspaces/${seed.ws}/projects/LT/rules`, {
    data: { ...rules, periods: { project: qa.id, group_field: "pp_kind", columns: [], sync: true, end: "pp_end", map: [{ field: "l2_mtpl_end", group: mtpl, from: "pp_end" }] } },
  })).ok()).toBe(true);
  expect((await alice.post(`workspaces/${seed.ws}/projects/LT/items`, { data: { title: "Müştəri B", fields: { l2_mtpl_end: "2026-12-10" } } })).status()).toBe(201);
  // The row's sync creates its year-1 policy.
  await expect.poll(async () => ((await (await alice.get(`workspaces/${seed.ws}/projects/LT/periods`)).json()) as { cells: unknown[] }).cells.length,
    { timeout: 30_000 }).toBe(1);
  await alice.dispose();

  await page.goto(`/w/${seed.ws}/p/LT?cols=key,title,field.l2_mtpl_end`);
  const row = page.getByRole("row", { name: /Müştəri B/ });
  // Year 1 is the row's own value; year 2 has no policy yet.
  await expect(row.getByRole("button", { name: /10 dek 2026 , LT-1: İcbari bitmə · 1-ci il/ })).toBeVisible();
  await row.getByRole("button", { name: /İcbari bitmə · 2-ci il: — \(Bu il üçün qeyd yoxdur/ }).click();
  const input = row.locator("input[type=date]");
  await input.fill("2027-12-10");
  await input.press("Enter");
  // Year 2 is now the row's own value, year 1 keeps its policy's date.
  await expect(row.getByRole("button", { name: /10 dek 2027 , LT-1: İcbari bitmə · 2-ci il/ })).toBeVisible();
  await expect(row.getByRole("button", { name: "İcbari bitmə · 1-ci il: 10 dek 2026" })).toBeVisible();
});
