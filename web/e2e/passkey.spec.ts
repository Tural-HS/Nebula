import { createHmac, randomUUID } from "node:crypto";

import { request, type APIRequestContext, type Page } from "@playwright/test";

import { expect, KEYCLOAK_URL, test } from "./fixtures";

/*
 * ADR-0152 against the real Keycloak: a person with a password and an
 * authenticator app adds this device, signs out, and signs back in with the
 * passkey alone. Chrome's virtual authenticator stands in for Face ID.
 */

const username = `passkey-${randomUUID().slice(0, 8)}@example.com`;
const password = `E2e-${randomUUID()}`;
const otpSecret = randomUUID().replaceAll("-", "").slice(0, 20);

let kc: APIRequestContext;
let headers: Record<string, string>;
let userId = "";

/** RFC 6238 TOTP (SHA-1, 6 digits, 30 s) over Keycloak's raw secret. */
function totp(): string {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const mac = createHmac("sha1", otpSecret).update(counter).digest();
  const code = mac.readUInt32BE((mac.at(-1) ?? 0) & 15) & 0x7fffffff;
  return String(code % 1_000_000).padStart(6, "0");
}

test.beforeAll(async () => {
  kc = await request.newContext({ baseURL: KEYCLOAK_URL });
  const tok = await kc.post("/realms/master/protocol/openid-connect/token", {
    form: { grant_type: "password", client_id: "admin-cli", username: "admin", password: "admin-dev-only" },
  });
  headers = { Authorization: `Bearer ${((await tok.json()) as { access_token: string }).access_token}` };
  const created = await kc.post("/admin/realms/nebula/users", {
    headers,
    data: {
      username, email: username, emailVerified: true, firstName: "Passkey", lastName: "Tester", enabled: true, requiredActions: [],
      credentials: [
        { type: "password", value: password, temporary: false },
        { type: "otp", secretData: JSON.stringify({ value: otpSecret }), credentialData: JSON.stringify({ subType: "totp", digits: 6, period: 30, counter: 0, algorithm: "HmacSHA1" }) },
      ],
    },
  });
  expect(created.status(), await created.text()).toBe(201);
  userId = created.headers().location.split("/").at(-1) ?? "";
});

test.afterAll(async () => {
  if (userId) await kc.delete(`/admin/realms/nebula/users/${userId}`, { headers });
  await kc.dispose();
});

const home = (page: Page) => page.getByRole("heading", { level: 1, name: /^Salam/ });

test("adding this device replaces the password and the code", async ({ browser }) => {
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  // The virtual sensor is always touched, so the login page's autofill request would sign in by
  // itself on every load. A person has to pick a passkey there; this test uses the button.
  await page.addInitScript(() => { PublicKeyCredential.isConditionalMediationAvailable = () => Promise.resolve(false); });
  const cdp = await ctx.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });

  await page.goto("/");
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
  await page.locator("#otp").fill(totp()); // a password alone is still not enough
  await page.locator("#kc-login").click();
  await expect(home(page)).toBeVisible();

  await page.getByText("Passkey Tester").first().click();
  page.once("dialog", (d) => void d.accept("Telefon")); // Keycloak asks for a device name
  await page.getByRole("button", { name: "Face ID / barmaq izi ilə giriş" }).click();
  await expect(page.getByRole("heading", { name: "Face ID və ya barmaq izi ilə giriş" })).toBeVisible();
  await page.locator("#registerWebAuthn").click();
  await expect(page.getByText("Bu cihaz əlavə olundu.")).toBeVisible();
  await expect(home(page)).toBeVisible();

  const signIn = page.getByRole("link", { name: "Face ID və ya barmaq izi ilə daxil ol" });
  const signOutAndUsePasskey = async () => {
    await page.getByRole("button", { name: "Çıxış" }).click();
    await expect(signIn).toBeVisible();
    await page.waitForLoadState(); // the button's handler is in a module script
    await signIn.click();
  };
  await signOutAndUsePasskey();
  await expect(home(page)).toBeVisible(); // no password, no code

  // A lost phone: an administrator removes its passkey, and only that.
  const url = `/admin/realms/nebula/users/${userId}/credentials`;
  const credentials = async () => (await (await kc.get(url, { headers })).json()) as { id: string; type: string }[];
  const passkey = (await credentials()).find((c) => c.type === "webauthn-passwordless");
  expect(passkey).toBeDefined();
  expect((await kc.delete(`${url}/${passkey?.id ?? ""}`, { headers })).status()).toBe(204);
  expect((await credentials()).map((c) => c.type).sort()).toEqual(["otp", "password"]);
  await signOutAndUsePasskey();
  await expect(page.getByText("Bu cihaz artıq hesabda yoxdur.")).toBeVisible();
  await ctx.close();
});
