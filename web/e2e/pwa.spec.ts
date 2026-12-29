import { devices, type Page } from "@playwright/test";

import { apiAs, authFile, expect, seedWorkspace, test } from "./fixtures";

// Installable web app and push notifications (ADR-0151). The production
// build runs here, so this is the real service worker; push messages are
// injected over the DevTools protocol instead of a browser vendor's server.

// channel "chromium" is the full browser: the headless shell refuses notifications.
test.use({ storageState: authFile("bob"), serviceWorkers: "allow", channel: "chromium" });

/** Waits until the service worker is active; returns its registration id. */
async function worker(page: Page): Promise<(data: unknown) => Promise<void>> {
  const cdp = await page.context().newCDPSession(page);
  const id = new Promise<string>((resolve) => {
    cdp.on("ServiceWorker.workerVersionUpdated", ({ versions }) => {
      const v = versions.find((x) => x.status === "activated");
      if (v) resolve(v.registrationId);
    });
  });
  await cdp.send("ServiceWorker.enable");
  const registrationId = await id;
  return async (data) => {
    await cdp.send("ServiceWorker.deliverPushMessage", { origin: new URL(page.url()).origin, registrationId, data: JSON.stringify(data) });
  };
}

const shown = (page: Page) =>
  page.evaluate(async () => {
    const reg = await navigator.serviceWorker.getRegistration();
    return ((await reg?.getNotifications()) ?? []).map((n) => ({ title: n.title, body: n.body }));
  });

test("the manifest and icons make the app installable", async ({ page, request }) => {
  await page.goto("/");
  const href = await page.locator('link[rel="manifest"]').getAttribute("href");
  const manifest = (await (await request.get(href ?? "")).json()) as { display: string; start_url: string; icons: { src: string; purpose: string }[] };
  expect(manifest).toMatchObject({ display: "standalone", start_url: "/" });
  expect(manifest.icons.map((i) => i.purpose).sort()).toEqual(["any", "any", "maskable", "maskable"]);
  for (const src of [...manifest.icons.map((i) => i.src), "/icons/apple-touch-icon.png", "/icons/badge-96.png"]) {
    expect((await request.get(src)).headers()["content-type"], src).toBe("image/png");
  }
  const cdp = await page.context().newCDPSession(page);
  const { installabilityErrors } = await cdp.send("Page.getInstallabilityErrors");
  // An incognito-like test context can never install; nothing else may be wrong.
  expect(installabilityErrors.map((e) => e.errorId).filter((e) => e !== "in-incognito")).toEqual([]);
});

test("only the build's own files are cached, never pages or API answers", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1, name: /^Salam/ })).toBeVisible();
  await worker(page);
  await page.reload(); // now everything passes the service worker
  await expect(page.getByRole("heading", { level: 1, name: /^Salam/ })).toBeVisible();
  const cached = () =>
    page.evaluate(async () => {
      const paths: string[] = [];
      for (const name of await caches.keys()) for (const r of await (await caches.open(name)).keys()) paths.push(new URL(r.url).pathname);
      return paths;
    });
  await expect.poll(async () => (await cached()).length).toBeGreaterThan(0);
  expect((await cached()).filter((p) => !/^\/assets\/[\w.-]+-[\w-]{8}\.(js|css|mjs)$/.test(p))).toEqual([]);
});

test("a phone offers notifications by itself, and one tap turns them on", async ({ browser }) => {
  // No vendor push service here: the subscription itself is a stand-in.
  const context = await browser.newContext({ ...devices["Pixel 7"], storageState: authFile("bob"), permissions: ["notifications"], serviceWorkers: "allow" });
  await context.addInitScript(() => {
    let asked: NotificationPermission = "default";
    Object.defineProperty(Notification, "permission", { get: () => asked });
    Notification.requestPermission = () => { asked = "granted"; return Promise.resolve(asked); };
    let on = false;
    const sub = { endpoint: "https://fcm.googleapis.com/fcm/send/e2e", options: { applicationServerKey: null }, toJSON: () => ({ endpoint: sub.endpoint, keys: {} }), unsubscribe: () => { on = false; return Promise.resolve(true); } };
    PushManager.prototype.getSubscription = () => Promise.resolve(on ? sub as unknown as PushSubscription : null);
    PushManager.prototype.subscribe = () => { on = true; return Promise.resolve(sub as unknown as PushSubscription); };
  });
  const page = await context.newPage();
  await page.route("**/me/push/subscription", (r) => r.fulfill({ status: 204 }));
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1, name: /^Salam/ })).toBeVisible(); // past the sign-in redirect
  // On the very first start, while the service worker is still being registered.
  const offer = page.getByRole("dialog", { name: "Bildirişləri aktiv edin" });
  await offer.getByRole("button", { name: "İndi yox" }).click();
  await expect(offer).toBeHidden();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: /^Salam/ })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect(offer).toBeHidden(); // quiet for a week
  // The account menu has it too, for those who look for a setting.
  await page.getByRole("banner").locator("summary[aria-label^=Hesab]:visible").tap();
  await expect(page.getByRole("banner").getByText("Bu cihazda bildiriş")).toBeVisible();
  await expect(page.getByRole("banner").getByRole("button", { name: "Aktiv et" })).toBeVisible();

  await page.evaluate(() => { localStorage.removeItem("nebula.push.later"); });
  await page.reload();
  await offer.getByRole("button", { name: "Aktiv et" }).click();
  await expect(page.getByText("Bildirişlər bu cihazda aktivdir.")).toBeVisible();
  await expect(offer).toBeHidden();
  await context.close();
});

test("a push shows no names, and a tap opens the card and marks it read", async ({ page, context }) => {
  await context.grantPermissions(["notifications"]);
  // Allowed notifications turn themselves on; no browser vendor's server here.
  await page.route("**/api/v1/me/push", (r) => r.fulfill({ json: { enabled: false, public_key: "" } }));
  const seed = await seedWorkspace("member");
  const alice = await apiAs("alice");
  expect((await alice.post(`workspaces/${seed.ws}/projects/QA/items`, { data: { title: "Push testi", assignee_id: seed.bobId } })).status()).toBe(201);
  await alice.dispose();
  const bob = await apiAs("bob");
  const note = async () => {
    const body = (await (await bob.get("me/notifications?limit=100")).json()) as { notifications: { id: number; workspace_slug: string; read: boolean }[] };
    return body.notifications.find((n) => n.workspace_slug === seed.ws);
  };
  await expect.poll(note, { timeout: 15_000 }).toBeTruthy();
  const id = (await note())?.id ?? 0;

  await page.goto("/");
  // Past the sign-in redirect, which would replace the page mid-test.
  await expect(page.getByRole("heading", { level: 1, name: /^Salam/ })).toBeVisible();
  const push = await worker(page);
  const url = `/w/${seed.ws}/p/QA?item=1`;
  await push({ id, kind: "assigned", key: "QA-1", url, unread: 1, locale: "az" });
  await expect.poll(() => shown(page)).toEqual([{ title: "Sizə təyin edildi", body: "QA-1" }]);

  // The worker's own click handler needs a system notification to be
  // clicked; the test sends what it would send to the open page.
  const [sw] = context.serviceWorkers();
  await sw.evaluate(async (m) => {
    const self = globalThis as unknown as { clients: { matchAll: () => Promise<{ postMessage: (x: unknown) => void }[]> } };
    for (const c of await self.clients.matchAll()) c.postMessage(m);
  }, { type: "nebula.open", url, id });
  await expect(page.getByRole("dialog", { name: "QA-1" })).toBeVisible();
  await expect.poll(async () => (await note())?.read).toBe(true);

  // Without an open page the worker opens one: the id leaves the address.
  await page.goto(`${url}&push=${String(id)}`);
  await expect(page.getByRole("dialog", { name: "QA-1" })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/w/${seed.ws}/p/QA\\?item=1$`));
  await bob.dispose();
});
