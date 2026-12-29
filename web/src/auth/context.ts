import type { User } from "oidc-client-ts";
import { createContext, use } from "react";

import type { PasskeyResult } from "./passkey";

export interface AuthState {
  user: User | null;
  /** True while redirecting to the IdP's logout: nothing may start a new login. */
  signingOut: boolean;
  login: (returnTo?: string) => Promise<void>;
  logout: () => Promise<void>;
  /** Sends the person to Keycloak to add this device, then back here (ADR-0152). */
  addPasskey: () => Promise<void>;
  /** How that ended, on the page load that came back from it. */
  passkeyResult: PasskeyResult;
}

export const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const ctx = use(AuthContext);
  if (!ctx) throw new Error("useAuth outside AuthProvider");
  return ctx;
}
