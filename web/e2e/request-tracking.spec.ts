import { apiAs, authFile, expect, seedWorkspace, test, type Seed } from "./fixtures";

// Tracked member requests (ADR-0126): alice sends bob an urgent request with
// a deadline; bob opens it (the "seen" step), accepts it and waits on alice;
// alice says she answered; bob resolves; alice confirms. The timeline shows
// each step. Scoped to this seed's workspace and text: both users have
// requests from other specs.

test.describe.configure({ mode: "serial" });

let seed: Seed;
const text = `Müqavilə surəti ${Math.random().toString(36).slice(2, 8)}`;

interface Note {
  kind: string;
  workspace_slug: string;
  request_excerpt?: string;
}

async function kindsOf(user: "alice" | "bob"): Promise<string[]> {
  const api = await apiAs(user);
  const r = await api.get("me/notifications?limit=100");
  expect(r.ok()).toBeTruthy();
  const body = (await r.json()) as { notifications: Note[] };
  await api.dispose();
  return body.notifications.filter((n) => n.workspace_slug === seed.ws && n.request_excerpt === text).map((n) => n.kind).sort();
}

test.beforeAll(async () => {
  seed = await seedWorkspace("member");
});

test.describe("sender sends an urgent request", () => {
  test.use({ storageState: authFile("alice") });

  test("the deadline follows the kind", async ({ page }) => {
    await page.goto("/requests");
    await page.getByRole("button", { name: /Yeni tələb yarat/ }).click();
    const dialog = page.getByRole("dialog", { name: "Yeni tələb" });
    const ws = dialog.getByLabel("İş sahəsi");
    if (await ws.isVisible()) await ws.selectOption(seed.ws);
    const due = dialog.getByLabel("Son tarix");
    await expect(due).not.toHaveValue("");
    const normal = await due.inputValue();
    await dialog.getByLabel("Növ").selectOption({ label: "Təcili" });
    await expect.poll(() => due.inputValue()).not.toBe(normal);
    expect(await due.inputValue() < normal).toBeTruthy(); // 4 working hours come before 2 working days
    await dialog.getByLabel("Kimə").selectOption({ label: "Bob Developer" });
    await dialog.getByLabel("Tələb", { exact: true }).fill(text);
    await dialog.getByRole("button", { name: "Göndər" }).click();
    await expect(page.getByText("Tələb göndərildi")).toBeVisible();
    const row = page.getByRole("link").filter({ hasText: text });
    await expect(row).toContainText("Təcili");
    await expect(row).toContainText("Son tarix:");
  });
});

test.describe("recipient takes it and waits", () => {
  test.use({ storageState: authFile("bob") });

  test("opens, accepts, waits on the sender", async ({ page }) => {
    await page.goto("/requests?tab=inbox");
    await page.getByRole("link").filter({ hasText: text }).click();
    await expect(page.getByText(text)).toBeVisible();
    const timeline = page.getByRole("region", { name: "Tarixçə" });
    await expect(timeline.locator("[data-step=seen]")).toBeVisible();
    await page.getByRole("button", { name: "Qəbul et" }).click();
    await expect(page.getByText("Tələb qəbul edildi")).toBeVisible();
    await expect(timeline.locator("[data-step=accepted]")).toBeVisible();
    await page.getByRole("button", { name: /Məlumat gözləyirəm/ }).click();
    await expect(page.getByText(/Gözləyir: /)).toBeVisible();
    await expect.poll(() => kindsOf("alice"), { timeout: 15_000 }).toEqual(["request_accepted", "request_waiting"]);
  });
});

test.describe("sender answers the wait", () => {
  test.use({ storageState: authFile("alice") });

  test("ends the wait", async ({ page }) => {
    await page.goto("/requests?tab=sent");
    await page.getByRole("link").filter({ hasText: text }).click();
    await page.getByRole("button", { name: /Məlumatı verdim/ }).click();
    await expect(page.getByText("Davam edir")).toBeVisible();
    await expect(page.locator("[data-pause]")).toHaveCount(1);
  });
});

test.describe("recipient resolves", () => {
  test.use({ storageState: authFile("bob") });

  test("says Bitdi", async ({ page }) => {
    await page.goto("/requests?tab=inbox");
    await page.getByRole("link").filter({ hasText: text }).click();
    await page.getByRole("button", { name: /Bitdi/ }).click();
    await expect(page.getByText("Tələb bitdi")).toBeVisible();
    await expect(page.getByRole("region", { name: "Tarixçə" }).locator("[data-step=resolved]")).toBeVisible();
  });
});

test.describe("sender confirms", () => {
  test.use({ storageState: authFile("alice") });

  test("confirms the resolution", async ({ page }) => {
    await page.goto("/requests?tab=sent");
    await page.getByRole("link").filter({ hasText: text }).click();
    await page.getByRole("button", { name: /Təsdiq et/ }).click();
    await expect(page.getByText("Həll təsdiqləndi")).toBeVisible();
    const steps = await page.getByRole("region", { name: "Tarixçə" }).locator("[data-step]").evaluateAll((els) => els.map((e) => e.getAttribute("data-step")));
    expect(steps).toEqual(["sent", "seen", "accepted", "waiting", "resumed", "resolved", "confirmed"]);
  });

  test("an admin sets the working hours", async ({ page }) => {
    await page.goto(`/w/${seed.ws}/settings/calendar`);
    const card = page.getByRole("region", { name: "İş vaxtı" });
    await expect(card.getByLabel("Başlayır")).toHaveValue("09:00");
    await card.getByLabel("Bitir").fill("17:30");
    await card.getByRole("button", { name: "Yadda saxla" }).click();
    await expect(page.getByText("Yadda saxlanıldı")).toBeVisible();
    await page.reload();
    await expect(page.getByRole("region", { name: "İş vaxtı" }).getByLabel("Bitir")).toHaveValue("17:30");
  });
});
