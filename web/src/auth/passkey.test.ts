// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";

import { canAddPasskey, passkeyResult } from "./passkey";

afterEach(() => { vi.unstubAllGlobals(); });

describe("passkeyResult", () => {
  const url = (status: string, action = "webauthn-register-passwordless") => `?code=c&state=s&kc_action=${action}&kc_action_status=${status}`;
  it("reports success and failure, not a cancelled or another action", () => {
    expect(passkeyResult(url("success"))).toBe("added");
    expect(passkeyResult(url("error"))).toBe("failed");
    expect(passkeyResult(url("cancelled"))).toBeNull();
    expect(passkeyResult(url("success", "UPDATE_PASSWORD"))).toBeNull();
    expect(passkeyResult("?code=c&state=s")).toBeNull();
  });
});

describe("canAddPasskey", () => {
  it("needs a device that verifies its user", async () => {
    expect(await canAddPasskey()).toBe(false); // jsdom has no WebAuthn
    const available = vi.fn().mockResolvedValue(true);
    vi.stubGlobal("PublicKeyCredential", { isUserVerifyingPlatformAuthenticatorAvailable: available });
    expect(await canAddPasskey()).toBe(true);
    available.mockRejectedValue(new Error("blocked"));
    expect(await canAddPasskey()).toBe(false);
  });
});
