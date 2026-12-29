/*
 * Face ID / fingerprint sign-in (ADR-0152). Keycloak owns the passkeys: Nebula
 * only sends the person there with an application-initiated action and reads
 * how it ended from the callback URL.
 */

export const PASSKEY_ACTION = "webauthn-register-passwordless";

export type PasskeyResult = "added" | "failed" | null;

/** How a passkey registration ended, from the callback's query string.
 *  Cancelling is a choice, not news. */
export function passkeyResult(search: string): PasskeyResult {
  const q = new URLSearchParams(search);
  if (q.get("kc_action") !== PASSKEY_ACTION) return null;
  const status = q.get("kc_action_status");
  if (status === "success") return "added";
  return status === "error" ? "failed" : null;
}

/** Whether this device itself can hold a passkey (screen lock, Face ID, …). */
export async function canAddPasskey(): Promise<boolean> {
  if (!("PublicKeyCredential" in window)) return false;
  return PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable().catch(() => false);
}
