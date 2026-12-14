import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Member requests (ADR-0119): alice sends bob a status question from
// "Tələblərim"; bob gets a notification in its own style, opens it, replies
// and says "Bitdi"; alice hears of it. Both users have requests from other
// specs' workspaces, so everything is scoped to this seed's workspace and text.

test.describe.configure({ mode: "serial" });

let seed: Seed;
const text = `Hesabat hazırdırmı? ${Math.random().toString(36).slice(2, 8)}`;

interface Note {
  kind: string;
  workspace_slug: string;
  request_id: string | null;
  request_excerpt?: string;
}

async function notesOf(user: "alice" | "bob"): Promise<Note[]> {
  const api = await apiAs(user);
  const r = await api.get("me/notifications?limit=100");
  expect(r.ok()).toBeTruthy();
  const body = (await r.json()) as { notifications: Note[] };
  await api.dispose();
  return body.notifications.filter((n) => n.workspace_slug === seed.ws);
}

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
});

test.describe("sender", () => {
  test.use({ storageState: authFile("alice") });

  test("creates a request for a colleague from Tələblərim", async ({ page }) => {
    await page.goto("/requests");
    await expect(page.getByRole("tab", { name: /Mənə gələnlər/ })).toHaveAttribute("aria-selected", "true");
    await page.getByRole("button", { name: /Yeni tələb yarat/ }).click();
    const dialog = page.getByRole("dialog", { name: "Yeni tələb" });
    // alice has many workspaces from other specs: pick this seed's.
    const ws = dialog.getByLabel("İş sahəsi");
    if (await ws.isVisible()) await ws.selectOption(seed.ws);
    await dialog.getByLabel("Kimə").selectOption({ label: "Bob Developer" });
    await dialog.getByLabel("Tələb", { exact: true }).fill(text);
    await dialog.getByRole("button", { name: "Göndər" }).click();
    await expect(page.getByText("Tələb göndərildi")).toBeVisible();
    await expect(page).toHaveURL(/\/requests\?tab=sent$/);
    await expect(page.getByRole("link").filter({ hasText: text })).toContainText("Kimə: Bob Developer");
  });
});

test.describe("recipient", () => {
  test.use({ storageState: authFile("bob") });

  test("sees it as a request notification, replies and says Bitdi", async ({ page }) => {
    // Created asynchronously by the worker (outbox → notifications job).
    await expect.poll(async () => (await notesOf("bob")).filter((n) => n.kind === "request").map((n) => n.request_excerpt), { timeout: 15_000 })
      .toEqual([text]);

    await page.goto(`/w/${seed.ws}`);
    await page.getByRole("button", { name: /^Bildirişlər/ }).click();
    const panel = page.getByRole("dialog", { name: "Bildirişlər" });
    const row = panel.locator('a[data-kind="request"]').filter({ hasText: text });
    await expect(row).toBeVisible();
    await expect(row).toContainText("Tələb");
    await expect(row).toContainText("Alice Developer sizə tələb göndərdi");
    await row.click();
    await expect(page).toHaveURL(/\/requests\/m\/[0-9a-f-]+$/);
    await expect(page.getByText(text)).toBeVisible();

    await page.getByLabel("Cavabınız").fill("Sabah hazır olacaq");
    await page.getByRole("button", { name: "Cavabı göndər" }).click();
    await expect(page.getByText("Sabah hazır olacaq")).toBeVisible();
    await page.getByRole("button", { name: /Bitdi/ }).click();
    await expect(page.getByText("Tələb bitdi")).toBeVisible();
    await expect(page.getByRole("button", { name: /Bitdi/ })).toBeHidden();

    await expect.poll(async () => (await notesOf("alice")).map((n) => n.kind).sort(), { timeout: 15_000 })
      .toEqual(["request_done", "request_replied"]);
  });
});
