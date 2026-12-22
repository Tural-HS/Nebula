import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Related projects (ADR-0122): a rule from QA into POL links the two projects;
// the strip above the list switches between them, an admin adds and hides more.
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
  const alice = await apiAs("alice");
  for (const [key, name] of [["POL", "Polislər"], ["ARX", "Arxiv qovluğu"]]) {
    expect((await alice.post(`workspaces/${seed.ws}/projects`, { data: { key, name } })).status()).toBe(201);
  }
  expect((await alice.post(`workspaces/${seed.ws}/fields`, {
    data: { key: "kind", name: "Növ", type: "select", options: { choices: [{ label: "KASKO" }] } },
  })).status()).toBe(201);
  const field = (await (await alice.get(`workspaces/${seed.ws}/fields`)).json()) as { fields: { key: string; options: { choices?: { id: string }[] } }[] };
  const kasko = field.fields.find((f) => f.key === "kind")?.options.choices?.[0]?.id;
  expect((await alice.post(`workspaces/${seed.ws}/automations`, {
    data: {
      name: "QA → POL", trigger: "item.created",
      conditions: [{ field: "project", op: "eq", value: "QA" }],
      actions: [{ type: "create_linked", project: "POL", key: "kind", value: kasko }],
    },
  })).status()).toBe(201);
  await alice.dispose();
});

test("switches between related projects and lets an admin add one", async ({ page }) => {
  await page.goto(seed.url);
  const strip = page.getByRole("navigation", { name: "Əlaqəli layihələr" });
  await expect(strip.getByRole("link")).toHaveCount(2);
  await expect(strip.getByRole("link", { name: "QA — Keyfiyyət" })).toHaveAttribute("aria-current", "page");
  await strip.getByRole("link", { name: "POL — Polislər" }).click();
  await expect(page).toHaveURL(new RegExp(`/w/${seed.ws}/p/POL$`));
  await expect(strip.getByRole("link", { name: "POL — Polislər" })).toHaveAttribute("aria-current", "page");

  // Settings: the rule's link is automatic; ARX is added by hand.
  await page.goto(`/w/${seed.ws}/p/QA/settings`);
  const section = page.getByRole("region", { name: "Əlaqəli layihələr" });
  await expect(section.getByRole("listitem").filter({ hasText: "POL — Polislər" })).toBeVisible();
  await section.getByLabel("Layihə əlavə et").selectOption("ARX");
  await section.getByRole("button", { name: "Yadda saxla" }).click();
  await expect(page.getByText("Əlaqəli layihələr saxlanıldı")).toBeVisible();

  await page.goto(`/w/${seed.ws}/p/ARX`);
  await expect(strip.getByRole("link")).toHaveCount(3);
});

test("phones show the keys only, on one line", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(seed.url);
  const strip = page.getByRole("navigation", { name: "Əlaqəli layihələr" });
  await expect(strip.getByRole("link").first()).toBeVisible();
  await expect(strip.getByText("Polislər")).toBeHidden();
  const box = await strip.boundingBox();
  expect(box?.height ?? 0).toBeLessThan(48);
});

test("a second click on the project's link opens its default view again", async ({ page }) => {
  const alice = await apiAs("alice");
  const res = await alice.post(`workspaces/${seed.ws}/projects/POL/views`, {
    data: { name: "Polis standart", kind: "table", shared: true, config: { filters: {}, columns: ["key", "title", "status"] } },
  });
  expect(res.status()).toBe(201);
  const view = (await res.json()) as { id: string };
  expect((await alice.patch(`workspaces/${seed.ws}/projects/POL`, { data: { default_view_id: view.id } })).ok()).toBe(true);
  expect((await alice.post(`workspaces/${seed.ws}/projects/POL/items`, { data: { title: "Sınaq polisi" } })).status()).toBe(201);
  await alice.dispose();

  await page.goto(`/w/${seed.ws}/p/POL`);
  const picker = page.getByLabel("Görünüş", { exact: true });
  await expect(page).toHaveURL(new RegExp(`saved=${view.id}`));
  // Choosing "all items" on the page is kept.
  await picker.selectOption("");
  await expect(page).not.toHaveURL(/saved=/);
  await expect(picker).toHaveValue("");
  // A click on the project's own link in the strip brings the default view back.
  const strip = page.getByRole("navigation", { name: "Əlaqəli layihələr" });
  await strip.getByRole("link", { name: "POL — Polislər" }).click();
  await expect(page).toHaveURL(new RegExp(`saved=${view.id}`));
  await expect(picker).toHaveValue(view.id);

  // And the plain table never shows on the way, not even for one render.
  const assignee = page.getByRole("columnheader", { name: /İcraçı/ });
  await expect(page.getByRole("columnheader", { name: /Status/ })).toBeVisible();
  await expect(assignee).toHaveCount(0);
  await page.evaluate(() => {
    const seen = window as unknown as { plainTable?: boolean };
    seen.plainTable = false;
    new MutationObserver(() => {
      if ([...document.querySelectorAll("th, [role=columnheader]")].some((h) => h.textContent.includes("İcraçı"))) seen.plainTable = true;
    }).observe(document.body, { childList: true, subtree: true, characterData: true });
  });
  await strip.getByRole("link", { name: "POL — Polislər" }).click();
  await expect(page).toHaveURL(new RegExp(`saved=${view.id}`));
  await expect(page.getByRole("columnheader", { name: /Status/ })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { plainTable?: boolean }).plainTable)).toBe(false);
});
