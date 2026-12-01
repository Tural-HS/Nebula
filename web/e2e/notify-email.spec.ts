import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// One address for all notification mail (ADR-0078), set on the General page.
test.use({ storageState: authFile("alice") });

let seed: Seed;
test.beforeAll(async () => {
  seed = await seedWorkspace();
});

test("an admin sends all notification mail to one address", async ({ page }) => {
  await page.goto(`/w/${seed.ws}/settings/general`);
  const field = page.getByLabel("Bildiriş mailləri yalnız bu ünvana");
  await expect(field).toHaveValue("");
  await field.fill("ops@example.com");
  await field.locator("xpath=ancestor::form").getByRole("button", { name: "Yadda saxla" }).click();
  const alice = await apiAs("alice");
  await expect.poll(async () => ((await (await alice.get(`workspaces/${seed.ws}/notify-email`)).json()) as { notify_email: string | null }).notify_email)
    .toBe("ops@example.com");
  await alice.dispose();
});
