import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// ADR-0061: completion fields and overdue-coloured fields.
test.use({ storageState: authFile("alice") });

const ymd = (d: Date) => `${String(d.getFullYear())}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  for (const [key, name, type] of [["paid_e2e", "Ödədi", "boolean"], ["portal_e2e", "Portal", "boolean"], ["bal_e2e", "Qalıq", "number"]] as const) {
    expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key, name, type } })).status()).toBe(201);
  }
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/bal_e2e`, { data: {} })).ok()).toBe(true);
  const d = new Date();
  d.setDate(d.getDate() - 20);
  const due = `${String(d.getFullYear())}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Gecikən müştəri", due_date: due, fields: { bal_e2e: 500 } } })).status()).toBe(201);
  await alice.dispose();
});

test("admins set the rules; overdue cells take the band colour", async ({ page }) => {
  await page.goto(`/w/${seed.ws}/p/QA/settings`);
  const section = page.getByRole("region", { name: /Tamamlanma və gecikmə qaydaları/ });
  const complete = section.getByRole("group", { name: /Tamamlanma sahələri/ });
  await complete.getByRole("checkbox", { name: "Ödədi" }).check();
  await complete.getByRole("checkbox", { name: "Portal" }).check();
  await section.getByRole("group", { name: /Gecikmə rəngi olan sahələr/ }).getByRole("checkbox", { name: "Qalıq" }).check();
  await section.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Qaydalar yadda saxlanıldı")).toBeVisible();

  const alice = await apiAs("alice");
  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { complete_fields: string[]; late_fields: string[] };
  expect(rules.complete_fields.sort()).toEqual(["paid_e2e", "portal_e2e"]);
  expect(rules.late_fields).toEqual(["bal_e2e"]);
  await alice.dispose();

  // 20 days late: orange title and balance cells.
  await page.goto(`${seed.url}?cols=key,title,field.bal_e2e,due_date`);
  const row = page.getByRole("row").filter({ hasText: "Gecikən müştəri" });
  await expect(row.locator("[data-late='2']")).toHaveCount(3); // title, balance, due chip
});

test("the summary bar totals the listed items (ADR-0064)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "monthly_e2e", name: "Aylıq", type: "number" } })).status()).toBe(201);
  expect((await alice.put(`workspaces/${seed.ws}/item-types/task/fields/monthly_e2e`, { data: {} })).ok()).toBe(true);
  for (const [title, monthly, bal] of [["Bir", 1000, 400], ["İki", 500, 0]] as const) {
    expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title, due_date: ymd(new Date()), fields: { monthly_e2e: monthly, bal_e2e: bal } } })).status()).toBe(201);
  }
  expect((await alice.put(`workspaces/${seed.ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: [], summary: [
    { label: "Aylıq ödəniş cəmi", field: "monthly_e2e", unit: "₼" },
    { label: "Ödənilib", field: "monthly_e2e", minus: "bal_e2e", unit: "₼" },
  ] } })).ok()).toBe(true);
  await alice.dispose();
  await page.goto(seed.url);
  const bar = page.getByTestId("summary-bar");
  await expect(bar).toContainText("hesabatı");
  await expect(bar).toContainText(/Aylıq ödəniş cəmi:\s*1\s500\s₼/);
  // 1500 − (400 + 0 + the overdue item's 500).
  await expect(bar).toContainText(/Ödənilib:\s*600\s₼/);
});

test("a project chooses its counters; 'due this month' counts open items (ADR-0065)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.put(`workspaces/${seed.ws}/projects/QA/rules`, { data: { complete_fields: [], late_fields: [], summary: [], queues: ["all", "overdue", "done", "month"] } })).ok()).toBe(true);
  await alice.dispose();
  await page.goto(seed.url);
  await expect(page.getByRole("button", { name: /Tamamlanmış/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Bu ay bitir/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /Mənə təyin/ })).toHaveCount(0);
  await page.getByRole("button", { name: /Bu ay bitir/ }).click();
  await expect(page).toHaveURL(/due=month/);
  await expect(page).toHaveURL(/category=todo/);
});

test("the report panel shows plan, paid, lateness and the longest debt (ADR-0066)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.put(`workspaces/${seed.ws}/projects/QA/rules`, { data: {
    complete_fields: [], late_fields: ["bal_e2e"], summary: [], queues: [],
    report: { plan_field: "monthly_e2e", remaining_field: "bal_e2e" },
  } })).ok()).toBe(true);
  // Next month's item is not in this month's plan.
  const next = new Date();
  next.setDate(1);
  next.setMonth(next.getMonth() + 1);
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Gələn ay", due_date: ymd(next), fields: { monthly_e2e: 9000, bal_e2e: 9000 } } })).status()).toBe(201);
  await alice.dispose();
  await page.goto(seed.url);
  const panel = page.getByTestId("report-panel");
  await expect(panel.getByRole("img", { name: "40%" })).toBeVisible();
  await expect(panel).toContainText(/Aylıq plan\s*1\s500(?!\s*₼)/);
  await expect(panel).toContainText(/Ödənilib\s*600/);
  await expect(panel).toContainText(/Qalıq\s*900/);
  await expect(panel).toContainText("1 · 16–30 gün");
  // 19 or 20: the browser and the test workspace may be on different dates near midnight.
  await expect(panel).toContainText(/\b(19|20) gün/);
  await page.screenshot({ path: process.env.REPORT_SHOT ?? "test-results/report-panel.png", clip: { x: 0, y: 0, width: 1280, height: 420 } });
  // Collapse to one line; the choice survives a reload.
  await panel.getByRole("button", { name: "Paneli yığ" }).click();
  await expect(panel).toContainText(/Plan\s*1\s500/);
  await expect(panel).toContainText("1 gecikir");
  await page.reload();
  await expect(page.getByTestId("report-panel").getByRole("button", { name: "Paneli aç" })).toBeVisible();
  await expect(page.getByTestId("report-panel")).toContainText(/Plan\s*1\s500/);
  await page.screenshot({ path: (process.env.REPORT_SHOT ?? "test-results/report-panel.png").replace(".png", "-collapsed.png"), clip: { x: 0, y: 0, width: 1280, height: 260 } });
  await page.getByTestId("report-panel").getByRole("button", { name: "Paneli aç" }).click();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(page.getByTestId("report-panel")).toContainText(/Ödənilib\s*600/);
  await page.screenshot({ path: (process.env.REPORT_SHOT ?? "test-results/report-panel.png").replace(".png", "-dark.png"), clip: { x: 0, y: 0, width: 1280, height: 420 } });
  // A fixed project report: a search that leaves one row changes nothing.
  await page.goto(seed.url + "?q=Gecikən");
  await expect(page.getByTestId("report-panel")).toContainText(/Aylıq plan\s*1\s500/);
});

test("admins add a date reminder and month-scoped counters; the report panel setting stays (ADR-0069)", async ({ page }) => {
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "kasko_e2e", name: "KASKO bitmə", type: "date" } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${seed.ws}/fields`, { data: { key: "kasko_from_e2e", name: "KASKO başlanğıc", type: "date" } })).status()).toBe(201);
  const st = await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "kasko_st_e2e", name: "KASKO statusu", type: "select", options: { choices: [{ label: "Gözləyir" }, { label: "Görüldü" }] } },
  });
  expect(st.status()).toBe(201);
  const choices = Object.fromEntries(((await st.json()) as { options: { choices: { id: string; label: string }[] } }).options.choices.map((c) => [c.label, c.id]));
  const before = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { report: unknown };
  await page.goto(`/w/${seed.ws}/p/QA/settings`);
  const section = page.getByRole("region", { name: /Tamamlanma və gecikmə qaydaları/ });
  await section.getByRole("checkbox", { name: /Sayğaclar yalnız bu ayın siyahısını saysın/ }).check();
  await section.getByRole("button", { name: "+ Xatırlatma əlavə et" }).click();
  await section.getByLabel("Tarix sahəsi").selectOption({ label: "KASKO bitmə" });
  await expect(section.getByLabel("Gün", { exact: true })).toHaveValue("7");
  // ADR-0071: a renewal status field with its Pending and Done choices.
  await section.getByLabel("Status sahəsi").selectOption({ label: "KASKO statusu" });
  await section.getByLabel("Gözləyir seçimi").selectOption({ label: "Gözləyir" });
  await section.getByLabel("Görüldü seçimi").selectOption({ label: "Görüldü" });
  // ADR-0073: Done renews the item; the next period starts without Ödədi.
  await section.getByLabel("Yeniləmə").selectOption({ label: "Görüldü → növbəti dövr (başlanğıc: KASKO başlanğıc)" });
  const clear = section.locator("details").filter({ hasText: "Yeni dövrdə boş qalsın" });
  await clear.getByText("Yeni dövrdə boş qalsın (0)").click();
  await clear.getByRole("checkbox", { name: "Ödədi" }).check();
  await section.getByLabel("Mail ünvanı").fill("ops@example.com");
  await section.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Qaydalar yadda saxlanıldı")).toBeVisible();

  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as {
    queue_scope: string; reminders: { field: string; days: number; status_field?: string; pending?: string; done?: string; renew_from?: string; renew_clear?: string[] }[]; remind_project: string | null; remind_email: string | null; report: unknown;
  };
  expect(rules).toMatchObject({ queue_scope: "month", reminders: [{ field: "kasko_e2e", days: 7, status_field: "kasko_st_e2e", pending: choices["Gözləyir"], done: choices["Görüldü"],
    renew_from: "kasko_from_e2e", renew_clear: ["paid_e2e"] }], remind_project: null, remind_email: "ops@example.com" });
  expect(rules.report).toEqual(before.report);
  await alice.dispose();
});

test("admins add a due date reminder in working days next to a date reminder (ADR-0124)", async ({ page }) => {
  const alice = await apiAs("alice");
  const before = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { reminders: { field: string }[] };
  await page.goto(`/w/${seed.ws}/p/QA/settings`);
  const section = page.getByRole("region", { name: /Tamamlanma və gecikmə qaydaları/ });
  await expect(section.getByText(/«İş günü əvvəl» iş təqvimini sayır/)).toBeVisible();
  await section.getByRole("button", { name: "+ Xatırlatma əlavə et" }).click();
  const row = before.reminders.length;
  await section.getByLabel("Tarix sahəsi").nth(row).selectOption({ label: "Son tarix (ödəniş günü)" });
  await section.getByLabel("Gün", { exact: true }).nth(row).fill("2");
  await section.getByLabel("Vahid").nth(row).selectOption({ label: "iş günü əvvəl" });
  // A due date reminder has no renewal status: the cycle moves the date.
  await expect(section.getByLabel("Status sahəsi")).toHaveCount(row);
  await section.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Qaydalar yadda saxlanıldı")).toBeVisible();

  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { reminders: { field: string; days: number; workdays?: boolean }[] };
  expect(rules.reminders).toHaveLength(row + 1);
  expect(rules.reminders[row]).toEqual({ field: "due_date", days: 2, workdays: true });
  expect(rules.reminders.slice(0, row)).toEqual(before.reminders);
  // Reloaded, the form shows the saved rule and nothing to save.
  await page.reload();
  await expect(section.getByLabel("Vahid").nth(row)).toHaveValue("workdays");
  await expect(section.getByLabel("Tarix sahəsi").nth(row)).toHaveValue("due_date");
  await alice.dispose();
});

test("admins keep a project's mail to its own address (ADR-0129)", async ({ page }) => {
  const alice = await apiAs("alice");
  const before = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { reminders: unknown[]; remind_email: string | null; mail_only?: boolean };
  expect(before.reminders.length).toBeGreaterThan(0);
  expect(before.mail_only ?? false).toBe(false);
  await page.goto(`/w/${seed.ws}/p/QA/settings`);
  const section = page.getByRole("region", { name: /Tamamlanma və gecikmə qaydaları/ });
  const only = section.getByRole("checkbox", { name: /Mail yalnız bu ünvana getsin/ });
  await only.check();
  await section.getByLabel("Mail ünvanı").fill("");
  await expect(section.getByText("Ünvan boşdur: bu layihə üçün heç bir mail getməyəcək.")).toBeVisible();
  await section.getByLabel("Mail ünvanı").fill("pay@example.com");
  await expect(section.getByText(/iş sahəsinin bildiriş ünvanına və gündəlik toplu maile düşmür/)).toBeVisible();
  await section.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Qaydalar yadda saxlanıldı")).toBeVisible();

  const rules = (await (await alice.get(`workspaces/${seed.ws}/projects/QA/rules`)).json()) as { reminders: unknown[]; remind_email: string | null; mail_only: boolean };
  expect(rules).toMatchObject({ mail_only: true, remind_email: "pay@example.com" });
  expect(rules.reminders).toEqual(before.reminders);
  await page.reload();
  await expect(only).toBeChecked();
  await alice.dispose();
});
