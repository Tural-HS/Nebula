import { apiAs, authFile, expect, seedWorkspace, test } from "./fixtures";

// The deleted archive in every project (ADR-0132): admins open it from the
// header, see who deleted what, and restore an item with its number; a
// member has no such button. Synthetic items.

test.describe("admin", () => {
  test.use({ storageState: authFile("alice") });

  test("lists deleted items and restores one with its number", async ({ page }) => {
    const seed = await seedWorkspace();
    const bob = await apiAs("bob");
    const base = `workspaces/${seed.ws}/projects/QA/items`;
    for (const title of ["Akt 1", "Akt 2", "Akt 3"]) {
      expect((await bob.post(base, { data: { title } })).status()).toBe(201);
    }
    expect((await bob.delete(`${base}/2`)).status()).toBe(204);

    await page.goto(seed.url);
    await expect(page.getByText("Akt 3").first()).toBeVisible();
    await expect(page.getByText("Akt 2")).toHaveCount(0);

    await page.getByRole("button", { name: "Silinənlər arxivi" }).click();
    await expect(page).toHaveURL(/[?&]deleted=1/);
    const archive = page.getByTestId("deleted-archive");
    const row = archive.getByTestId("deleted-row");
    await expect(row).toHaveCount(1);
    await expect(row).toContainText("QA-2");
    await expect(row).toContainText("Akt 2");
    await expect(row.getByRole("cell").nth(3)).not.toHaveText("—"); // who deleted it

    await row.getByRole("button", { name: "Bərpa et QA-2" }).click();
    await page.getByRole("dialog", { name: "QA-2 bərpa edilsin?" }).getByRole("button", { name: "Bərpa et" }).click();
    await expect(page.getByText("QA-2 bərpa edildi.")).toBeVisible();
    await expect(archive.getByText("Bu layihədə silinmiş qeyd yoxdur.")).toBeVisible();

    await page.getByRole("button", { name: "Cədvələ qayıt" }).click();
    await expect(page).not.toHaveURL(/deleted=1/);
    await expect(page.getByText("Akt 2").first()).toBeVisible();
    const item = (await (await bob.get(`${base}/2`)).json()) as { key: string };
    expect(item.key).toBe("QA-2");
    await bob.dispose();
  });
});

test.describe("member", () => {
  test.use({ storageState: authFile("bob") });

  test("has no deleted archive", async ({ page }) => {
    const seed = await seedWorkspace();
    const bob = await apiAs("bob");
    expect((await bob.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Akt 1" } })).status()).toBe(201);
    await page.goto(`${seed.url}?deleted=1`);
    await expect(page.getByText("Akt 1").first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Silinənlər arxivi" })).toHaveCount(0);
    await expect(page.getByTestId("deleted-archive")).toHaveCount(0);
    expect((await bob.get(`workspaces/${seed.ws}/projects/QA/items/deleted`)).status()).toBe(403);
    await bob.dispose();
  });
});
