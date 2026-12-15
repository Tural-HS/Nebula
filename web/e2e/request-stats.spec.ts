import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// The request performance panel (ADR-0127): alice (admin) sends bob two
// tracked requests through the API; bob resolves one. Alice sees bob's row,
// his requests with their timeline (never the text) and downloads the Excel
// file; bob sees only his own numbers and not the admin panel.

test.describe.configure({ mode: "serial" });

let seed: Seed;
const secret = `Gizli mətn ${Math.random().toString(36).slice(2, 8)}`;

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  const bob = await apiAs("bob");
  const ids: string[] = [];
  for (const kind of ["normal", "urgent"]) {
    const r = await alice.post(`workspaces/${seed.ws}/member-requests`, { data: { recipient_id: seed.bobId, body: `${secret} ${kind}`, kind } });
    expect(r.ok()).toBeTruthy();
    ids.push(((await r.json()) as { id: string }).id);
  }
  expect((await bob.post(`me/member-requests/${ids[0] ?? ""}/accept`, { data: {} })).ok()).toBeTruthy();
  expect((await bob.post(`me/member-requests/${ids[0] ?? ""}/answer`, { data: { done: true } })).ok()).toBeTruthy();
  // alice reads the answer, so her bare /requests (other specs) still opens the inbox.
  expect((await alice.post(`me/member-requests/${ids[0] ?? ""}/seen`)).ok()).toBeTruthy();
  await alice.dispose();
  await bob.dispose();
});

test.describe("admin", () => {
  test.use({ storageState: authFile("alice") });

  test("sees each member's numbers, drills into bob, exports Excel", async ({ page }) => {
    await page.goto(`/w/${seed.ws}/settings/request-stats`);
    await expect(page.getByRole("heading", { name: "Tələb göstəriciləri" })).toBeVisible();
    const bob = page.locator(`tr[data-member="${seed.bobId}"]`);
    await expect(bob.getByRole("cell")).toHaveText(["2", "1", "1", "0", "100 %", /^\d+:\d\d$/, /^\d+:\d\d$/, /^\d+:\d\d$/, /^\d+:\d\d$/]);
    await expect(page.locator("tfoot tr[data-total]")).toContainText("Cəmi");

    await bob.getByRole("button", { name: "Bob Developer" }).click();
    const list = page.getByRole("region", { name: "Bob Developer: tələblər" });
    await expect(list.locator("[data-stats-request]")).toHaveCount(2);
    await expect(list.getByText("Təcili")).toBeVisible();
    await list.locator("[data-stats-request] summary").first().click();
    await expect(list.locator("[data-step=sent]").first()).toBeVisible();
    await expect(page.getByText(secret)).toHaveCount(0);

    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Excel-ə ixrac" }).click();
    expect((await download).suggestedFilename()).toMatch(/\.xlsx$/);
  });
});

test.describe("member", () => {
  test.use({ storageState: authFile("bob") });

  test("sees only his own numbers", async ({ page }) => {
    await page.goto("/requests?tab=stats");
    // The table shows once the workspaces are loaded; then pick this seed's.
    await expect(page.getByRole("rowheader")).toHaveText(["Bob Developer"]);
    const ws = page.getByLabel("Komanda sahəsi");
    if (await ws.isVisible()) await ws.selectOption(seed.ws);
    await expect(page.getByRole("rowheader", { name: "Bob Developer" }).locator("xpath=..").getByRole("cell").first()).toHaveText("2");

    await page.goto(`/w/${seed.ws}/settings/request-stats`);
    await expect(page.locator("tr[data-member]")).toHaveCount(0);
  });
});
