import { createHmac } from "node:crypto";

import { request, type Page } from "@playwright/test";

import { apiAs, authFile, expect, KEYCLOAK_URL, MAILPIT, test } from "./fixtures";

/*
 * ADR-0046 against the dev Keycloak: an admin invites an address that has no
 * account; Nebula creates it through the nebula-provisioner client, Keycloak
 * mails the set-password link (via Mailpit), the new person sets a password
 * and OTP, signs in and accepts. Existing accounts are only invited.
 *
 * Needs the provisioner client and the nebula_provisioned user profile
 * attribute in the dev realm (deploy/keycloak/nebula-realm.json, re-import:
 * docker compose rm -sf keycloak && docker volume rm nebula_kcdata) and the
 * api service with NEBULA_KEYCLOAK_* (docker-compose.yml). Account creation
 * is opt-in per workspace, so this spec uses the one fixed workspace the dev
 * config lists (NEBULA_KEYCLOAK_PROVISION_WORKSPACES); it outlives the run.
 */

const run = process.env.E2E_RUN ?? "manual";
const ws = "e2e-accounts";
// Synthetic address on a reserved domain; Keycloak and Nebula mail go to Mailpit.
const newcomer = `kc-${run}-${Math.random().toString(36).slice(2, 8)}@example.com`;
const password = `E2e-${Math.random().toString(36).slice(2)}-Pw!`;

test.beforeAll(async () => {
  const alice = await apiAs("alice");
  const created = await alice.post("workspaces", { data: { slug: ws, name: "Hesab testi" } });
  expect([201, 409]).toContain(created.status()); // 409: kept from an earlier run
  const list = (await (await alice.get(`workspaces/${ws}/invitations`)).json()) as { account_provisioning: boolean };
  await alice.dispose();
  test.skip(!list.account_provisioning, "the API runs without NEBULA_KEYCLOAK_ADMIN_URL / _PROVISION_WORKSPACES (docker-compose.yml)");
});

/** Text of the newest message to an address matching a Mailpit query, after since. */
async function mailText(to: string, query: string, since: number): Promise<string> {
  const mail = await request.newContext();
  let text = "";
  await expect
    .poll(async () => {
      const q = encodeURIComponent(`to:${to} ${query}`);
      const found = (await (await mail.get(`${MAILPIT}/search?query=${q}`)).json()) as { messages: { ID: string; Created: string }[] };
      const newest = found.messages.find((m) => Date.parse(m.Created) >= since);
      if (!newest) return "";
      text = ((await (await mail.get(`${MAILPIT}/message/${newest.ID}`)).json()) as { Text: string }).Text;
      return text;
    }, { timeout: 30_000 })
    .not.toBe("");
  await mail.dispose();
  return text;
}

/** RFC 6238 TOTP (SHA-1, 6 digits, 30 s), Keycloak's default OTP policy. */
function totp(secret: string, at = Date.now()): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secret.replace(/[\s=]/g, "").toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const h = createHmac("sha1", key).update(counter).digest();
  const off = (h[h.length - 1] ?? 0) & 0xf;
  return String((h.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

/** Keycloak rejects a code used twice: wait for the next 30 s window. */
async function freshCode(page: Page, secret: string, used: string): Promise<string> {
  let code = totp(secret);
  while (code === used) {
    await page.waitForTimeout(1000);
    code = totp(secret);
  }
  return code;
}

test("an admin invites a person without an account; they set a password and OTP, then accept", async ({ browser }) => {
  test.setTimeout(150_000);
  const since = Date.now() - 1000;
  const alice = await (await browser.newContext({ storageState: authFile("alice") })).newPage();
  await alice.goto(`/w/${ws}/settings/members`);
  const create = alice.getByRole("checkbox", { name: /Hesabı yoxdursa, giriş hesabı yarat/ });
  await expect(create).toBeChecked();
  await alice.getByLabel("Email").fill(newcomer);
  await alice.getByRole("button", { name: "Dəvət et" }).click();
  await expect(alice.getByText("Dəvət göndərildi. Hesabı yox idisə, parol təyini linki də göndərildi.").first()).toBeVisible();
  const pending = alice.getByRole("region", { name: "Gözləyən dəvətlər" });
  await expect(pending.getByRole("listitem").filter({ hasText: newcomer }).getByTestId("invite-account-status")).toHaveText("Giriş hesabı hazırdır");

  // Keycloak's email: one link with an action token for this realm.
  const kcMail = await mailText(newcomer, "from:keycloak@localhost.test", since);
  const actionLink = new RegExp(`${KEYCLOAK_URL}/realms/nebula/login-actions/action-token\\?\\S+`).exec(kcMail)?.[0];
  expect(actionLink, "set-password link in Keycloak's email").toBeTruthy();

  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(actionLink ?? "");
  // Keycloak runs the required actions in its own order (OTP first today),
  // sometimes after an info page with a "proceed" link: handle each page.
  let secret = "";
  let first = "";
  const pwField = page.locator("#password-new");
  const otpField = page.locator("#totp");
  const proceed = page.locator('a[href*="login-actions"]');
  for (let step = 0; step < 4; step++) {
    await page.locator('#password-new, #totp, a[href*="login-actions"], #kc-info-message, #kc-page-title').first().waitFor();
    if (await pwField.isVisible()) {
      await pwField.fill(password);
      await page.locator("#password-confirm").fill(password);
      await page.locator('[type="submit"]').first().click();
    } else if (await otpField.isVisible()) {
      // Authenticator app: read the manual key and answer with a computed code.
      await page.locator("#mode-manual").click();
      secret = (await page.locator("#kc-totp-secret-key").innerText()).trim();
      expect(secret).toMatch(/^[A-Z2-7 ]{16,}$/);
      first = totp(secret);
      await otpField.fill(first);
      await page.locator("#saveTOTPBtn").click();
    } else if ((await proceed.count()) > 0) {
      await proceed.first().click();
    } else {
      break;
    }
    await page.waitForLoadState();
  }
  expect(secret, "Keycloak asked for an authenticator app").not.toBe("");
  await expect(pwField).toHaveCount(0);
  await expect(otpField).toHaveCount(0);

  // Nebula's own invitation; the new account signs in (password + OTP) and accepts.
  const nebulaMail = await mailText(newcomer, 'subject:"Hesab testi"', since);
  const invite = /http:\/\/localhost:5173(\/invite\/[A-Za-z0-9_-]{43})/.exec(nebulaMail)?.[1];
  expect(invite, "invitation link in Nebula's email").toBeTruthy();
  await page.goto(invite ?? "");
  const accept = page.getByRole("button", { name: "Qəbul et" });
  // The SPA redirects to Keycloak's sign-in (password, then OTP) unless a session exists.
  await page.locator("#username").or(accept).first().waitFor();
  if (await page.locator("#username").isVisible()) {
    await page.locator("#username").fill(newcomer);
    await page.locator("#password").fill(password);
    await page.locator("#kc-login").click();
  }
  await page.locator("#otp").or(accept).first().waitFor();
  if (await page.locator("#otp").isVisible()) {
    await page.locator("#otp").fill(await freshCode(page, secret, first));
    await page.locator("#kc-login").click();
  }
  // Nebula sets no name: Keycloak's user profile asks the person for their own once.
  await page.locator("#firstName").or(accept).first().waitFor();
  if (await page.locator("#firstName").isVisible()) {
    await page.locator("#firstName").fill("Yeni");
    await page.locator("#lastName").fill("Əməkdaş");
    await page.locator('[type="submit"]').first().click();
  }
  await accept.click();
  await expect(page).toHaveURL(new RegExp(`/w/${ws}$`));

  // The admin now sees the newcomer as a member; the invitation is gone.
  await alice.goto(`/w/${ws}/settings/members`);
  await expect(alice.getByText(newcomer).first()).toBeVisible();
  await expect(alice.getByText("Yeni Əməkdaş").first()).toBeVisible();
  await expect(alice.getByRole("region", { name: "Gözləyən dəvətlər" }).getByText(newcomer)).toHaveCount(0);

  await ctx.close();
  await alice.context().close();
});

test("an existing account is only invited, never changed", async () => {
  const alice = await apiAs("alice");
  const res = await alice.post(`workspaces/${ws}/invitations`, { data: { email: "bob@example.com", role: "guest", create_account: true } });
  expect(res.status()).toBe(201);
  const inv = (await res.json()) as { id: string; account: { status: string } };
  // The same answer as for a new account: admins cannot probe who has one.
  expect(inv.account.status).toBe("account_ensured");
  expect((await alice.delete(`workspaces/${ws}/invitations/${inv.id}`)).status()).toBe(204); // the workspace outlives the run
  await alice.dispose();
  // Bob's password and settings are untouched: he still gets a token as before.
  const bob = await apiAs("bob");
  expect((await bob.get("me")).status()).toBe(200);
  // Not a member of this workspace: no route to create accounts in it.
  const denied = await bob.post(`workspaces/${ws}/invitations`, { data: { email: "x@example.com", role: "guest", create_account: true } });
  expect(denied.status()).toBe(404);
  await bob.dispose();
});
