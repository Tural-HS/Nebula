import { expect, request, test as base, type APIRequestContext, type Page } from "@playwright/test";

// Dev-only users and passwords from deploy/keycloak/nebula-realm.json.
export const USERS = {
  alice: { password: "alice-dev-only", name: "Alice Developer" },
  bob: { password: "bob-dev-only", name: "Bob Developer" },
} as const;
export type User = keyof typeof USERS;

// E2E_KEYCLOAK_URL: a dev Keycloak other than the compose one on :8081 (same dev realm).
export const KEYCLOAK_URL = process.env.E2E_KEYCLOAK_URL ?? "http://localhost:8081";
const KEYCLOAK = `${KEYCLOAK_URL}/realms/nebula/protocol/openid-connect/token`;
// E2E_API_URL: run against an API other than the compose one (e.g. a branch build on another port).
export const API = process.env.E2E_API_URL ?? "http://localhost:8080/api/v1";
export const MAILPIT = "http://localhost:8025/api/v1";

export const authFile = (user: User) => `e2e/.auth/${user}.json`;

/** Signs in through the real Keycloak form (Authorization Code + PKCE). */
export async function signIn(page: Page, user: User): Promise<void> {
  // Keycloak's field ids: the login page follows the UI language (ADR-0025).
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(USERS[user].password);
  await page.locator("#kc-login").click();
}

/** API client for test data setup, authenticated with a dev token. */
export async function apiAs(user: User): Promise<APIRequestContext> {
  const kc = await request.newContext();
  const res = await kc.post(KEYCLOAK, {
    form: { grant_type: "password", client_id: "nebula-cli", username: user, password: USERS[user].password, scope: "openid" },
  });
  expect(res.ok(), `token for ${user}`).toBeTruthy();
  const { access_token } = (await res.json()) as { access_token: string };
  await kc.dispose();
  return withRateLimitRetry(await request.newContext({ baseURL: API + "/", extraHTTPHeaders: { Authorization: `Bearer ${access_token}` } }));
}

const RETRIED = ["get", "post", "put", "patch", "delete", "fetch", "head"] as const;

/**
 * Test setup runs many requests as one user in a few seconds, so it can hit
 * the per-user rate limit (ADR-0004). Like the web client (lib/retry), retry
 * 429 after Retry-After: the limiter rejects before any handler runs, so a
 * retry never applies a change twice.
 */
function withRateLimitRetry(ctx: APIRequestContext): APIRequestContext {
  for (const m of RETRIED) {
    const send = ctx[m].bind(ctx) as (...args: unknown[]) => ReturnType<APIRequestContext["get"]>;
    (ctx as unknown as Record<string, unknown>)[m] = async (...args: unknown[]) => {
      for (let attempt = 0; ; attempt++) {
        const res = await send(...args);
        if (res.status() !== 429 || attempt === 5) return res;
        const wait = Math.min(Number(res.headers()["retry-after"] ?? "1") || 1, 5);
        await new Promise((r) => setTimeout(r, wait * 1000));
      }
    };
  }
  return ctx;
}

export interface Seed {
  ws: string;
  project: string;
  bobId: string;
  aliceId: string;
  url: string; // project page
}

/**
 * Creates an isolated workspace (alice = owner, bob = given role) with one
 * project, so specs never depend on or disturb each other's data.
 */
export async function seedWorkspace(bobRole: "guest" | "member" = "member"): Promise<Seed> {
  const alice = await apiAs("alice");
  const bob = await apiAs("bob");
  const ws = `e2e-${process.env.E2E_RUN ?? "manual"}-${Math.random().toString(36).slice(2, 8)}`; // see global-teardown.ts
  const bobId = ((await (await bob.get("me")).json()) as { id: string }).id; // first sign-in creates bob
  const aliceId = ((await (await alice.get("me")).json()) as { id: string }).id;
  expect((await alice.post("workspaces", { data: { slug: ws, name: "E2E " + ws } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${ws}/projects`, { data: { key: "QA", name: "Keyfiyyət" } })).status()).toBe(201);
  expect((await alice.post(`workspaces/${ws}/members`, { data: { email: "bob@example.com", role: bobRole } })).status()).toBe(201);
  await alice.dispose();
  await bob.dispose();
  return { ws, project: "QA", bobId, aliceId, url: `/w/${ws}/p/QA` };
}

export const test = base;
export { expect };

const KEYCLOAK_ADMIN = KEYCLOAK_URL;

/**
 * A third person for flows that need someone other than alice and bob (a
 * requester who is neither the approver nor the delegate, ADR-0042). The
 * dev realm only ships alice and bob, so carol is created in the local dev
 * Keycloak through its admin API (bootstrap admin of docker-compose.yml,
 * dev only) with a fresh random password on every run, never stored.
 * Returns an API client signed in as carol (her first request creates her
 * Nebula user).
 */
export async function apiAsCarol(): Promise<{ api: APIRequestContext; email: string }> {
  const email = "carol@example.com";
  const kc = await request.newContext({ baseURL: KEYCLOAK_ADMIN });
  const tok = await kc.post("/realms/master/protocol/openid-connect/token", {
    form: { grant_type: "password", client_id: "admin-cli", username: "admin", password: "admin-dev-only" },
  });
  expect(tok.ok(), "Keycloak admin token (dev only)").toBeTruthy();
  const headers = { Authorization: `Bearer ${((await tok.json()) as { access_token: string }).access_token}` };
  const users = "/admin/realms/nebula/users";
  let found = (await (await kc.get(`${users}?username=carol&exact=true`, { headers })).json()) as { id: string }[];
  if (found.length === 0) {
    const created = await kc.post(users, {
      headers,
      data: { username: "carol", email, emailVerified: true, firstName: "Carol", lastName: "Developer", enabled: true, requiredActions: [] },
    });
    expect(created.status(), await created.text()).toBe(201);
    found = (await (await kc.get(`${users}?username=carol&exact=true`, { headers })).json()) as { id: string }[];
  }
  const password = `carol-${crypto.randomUUID()}`;
  const reset = await kc.put(`${users}/${found[0]?.id ?? ""}/reset-password`, { headers, data: { type: "password", value: password, temporary: false } });
  expect(reset.status(), await reset.text()).toBe(204);
  await kc.dispose();

  const kt = await request.newContext();
  const res = await kt.post(KEYCLOAK, { form: { grant_type: "password", client_id: "nebula-cli", username: "carol", password, scope: "openid" } });
  expect(res.ok(), "token for carol").toBeTruthy();
  const { access_token } = (await res.json()) as { access_token: string };
  await kt.dispose();
  const api = withRateLimitRetry(await request.newContext({ baseURL: API + "/", extraHTTPHeaders: { Authorization: `Bearer ${access_token}` } }));
  expect((await api.get("me")).status()).toBe(200);
  return { api, email };
}

/**
 * Follows a project header link (Təkrarlanan, Layihə ayarları, İdxal et).
 * Below 2xl and on phones they sit in the "Digər əməliyyatlar" menu.
 */
export async function projectLink(page: Page, name: string): Promise<void> {
  const link = page.getByRole("link", { name, exact: true });
  if (!(await link.isVisible())) await page.getByLabel("Digər əməliyyatlar").click();
  await link.click();
}

/** The control that adds an item: the table's add row on a desktop, the + button on phones. */
export function newItemControl(page: Page) {
  return page.locator("[data-add-row]").or(page.getByRole("button", { name: "Yeni tapşırıq", exact: true }));
}

/** Opens the full new item form (type, assignee, due date, required fields). */
export async function openNewItemForm(page: Page): Promise<void> {
  await newItemControl(page).first().click();
  const dialog = page.getByRole("dialog", { name: "Yeni tapşırıq" });
  const full = page.getByRole("button", { name: "Ətraflı forma" });
  await expect(dialog.or(full)).toBeVisible();
  if (await full.isVisible()) await full.click();
}

/** A stored (uncompressed) zip: enough for a .docx template. */
export function zip(files: Record<string, string>): Buffer {
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    return c >>> 0;
  });
  const crc32 = (b: Buffer) => {
    let c = 0xffffffff;
    for (const x of b) c = (crcTable[(c ^ x) & 0xff] ?? 0) ^ (c >>> 8);
    return (c ^ 0xffffffff) >>> 0;
  };
  const local: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const data = Buffer.from(text, "utf8");
    const fname = Buffer.from(name, "utf8");
    const crc = crc32(data);
    const h = Buffer.alloc(30);
    h.writeUInt32LE(0x04034b50, 0); h.writeUInt16LE(20, 4); h.writeUInt16LE(0x0800, 6);
    h.writeUInt32LE(crc, 14); h.writeUInt32LE(data.length, 18); h.writeUInt32LE(data.length, 22); h.writeUInt16LE(fname.length, 26);
    local.push(h, fname, data);
    const c = Buffer.alloc(46);
    c.writeUInt32LE(0x02014b50, 0); c.writeUInt16LE(20, 4); c.writeUInt16LE(20, 6); c.writeUInt16LE(0x0800, 8);
    c.writeUInt32LE(crc, 16); c.writeUInt32LE(data.length, 20); c.writeUInt32LE(data.length, 24); c.writeUInt16LE(fname.length, 28);
    c.writeUInt32LE(offset, 42);
    central.push(c, fname);
    offset += h.length + fname.length + data.length;
  }
  const cd = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(central.length / 2, 8); end.writeUInt16LE(central.length / 2, 10);
  end.writeUInt32LE(cd.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...local, cd, end]);
}
