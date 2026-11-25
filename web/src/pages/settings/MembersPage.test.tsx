// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Invitation } from "../../api/admin";
import { ToastContext } from "../../components/toast-context";
import { MembersPage } from "./MembersPage";

// The settings chrome (navigation, admin gate) is not under test.
vi.mock("./SettingsLayout", () => ({
  SettingsLayout: ({ children }: { children: (ws: string) => ReactNode }) => <main>{children("acme")}</main>,
  Card: ({ children, label }: { children: ReactNode; label?: string }) => <section aria-label={label}>{children}</section>,
}));

// Synthetic data only.
const pending = (patch: Partial<Invitation>): Invitation => ({
  id: "inv-1", email: "new@example.com", role: "member", invited_by: "Alice", expires_at: "2031-03-17T10:00:00Z",
  created_at: "2031-03-10T10:00:00Z", account_status: null, account_error: null, ...patch,
});

let provisioning: boolean;
let invitations: Invitation[];
let posts: { url: string; body: unknown }[];
let toasts: string[];
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  provisioning = true;
  invitations = [];
  posts = [];
  toasts = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init?: RequestInit) => {
    if (init?.method === "POST") {
      posts.push({ url, body: init.body ? JSON.parse(init.body as string) as unknown : null });
      if (url.endsWith("/account")) return Promise.resolve(json({ account: { status: "account_ensured" } }));
      return Promise.resolve(json({
        ...pending({ account_status: "email_failed", account_error: "idp_email_failed" }),
        account: { status: "email_failed", code: "idp_email_failed", message: "server text" },
      }, 201));
    }
    if (url.endsWith("/invitations")) return Promise.resolve(json({ invitations, account_provisioning: provisioning }));
    if (url.endsWith("/members")) return Promise.resolve(json({ members: [] }));
    if (url.includes("/absences")) return Promise.resolve(json({ absences: [] }));
    if (url.endsWith("/me")) return Promise.resolve(json({ id: "u", email: "alice@example.com", display_name: "Alice" }));
    if (url.endsWith("/workspaces/acme")) return Promise.resolve(json({ id: "w", slug: "acme", name: "Acme", role: "admin" }));
    return Promise.resolve(json({}));
  }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderPage() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ToastContext value={(_kind, text) => { toasts.push(text); }}>
        <MemoryRouter><MembersPage /></MemoryRouter>
      </ToastContext>
    </QueryClientProvider>,
  );
}

describe("MembersPage invitations with Keycloak accounts (ADR-0046)", () => {
  it("offers account creation, sends create_account and explains a missing SMTP", async () => {
    renderPage();
    const box = await screen.findByRole("checkbox", { name: /Hesabı yoxdursa, giriş hesabı yarat/ });
    expect((box as HTMLInputElement).checked).toBe(true);
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: " new@example.com " } });
    fireEvent.click(screen.getByRole("button", { name: "Dəvət et" }));
    await waitFor(() => { expect(posts).toHaveLength(1); });
    expect(posts[0]?.body).toEqual({ email: "new@example.com", role: "member", create_account: true });
    // The localized recovery text, not the server's English message.
    await waitFor(() => { expect(toasts[0]).toMatch(/realm SMTP-sini qursun/); });
  });

  it("shows the account state of pending invitations and retries a failed email", async () => {
    invitations = [
      pending({ account_status: "email_failed", account_error: "idp_email_failed" }),
      pending({ id: "inv-2", email: "known@example.com", account_status: "account_ensured" }),
    ];
    renderPage();
    const list = await screen.findByRole("region", { name: "Gözləyən dəvətlər" });
    const rows = within(list).getAllByRole("listitem");
    expect(within(rows[0] as HTMLElement).getByTestId("invite-account-status").textContent).toBe("Parol linki göndərilmədi");
    expect(within(rows[0] as HTMLElement).getByRole("alert").textContent).toMatch(/Test connection/);
    expect(within(rows[1] as HTMLElement).getByTestId("invite-account-status").textContent).toBe("Giriş hesabı hazırdır");
    expect(within(rows[1] as HTMLElement).queryByRole("button", { name: "Hesab məktubunu göndər" })).toBeNull();

    fireEvent.click(within(rows[0] as HTMLElement).getByRole("button", { name: "Hesab məktubunu göndər" }));
    await waitFor(() => { expect(posts.map((p) => p.url)).toEqual(["/api/v1/workspaces/acme/invitations/inv-1/account"]); });
    await waitFor(() => { expect(toasts).toEqual(["Dəvət göndərildi. Hesabı yox idisə, parol təyini linki də göndərildi."]); });
  });

  it("hides the option and sends a plain invitation when the server cannot create accounts", async () => {
    provisioning = false;
    renderPage();
    await screen.findByRole("button", { name: "Dəvət et" });
    await waitFor(() => { expect(screen.queryByRole("checkbox")).toBeNull(); });
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "x@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Dəvət et" }));
    await waitFor(() => { expect(posts[0]?.body).toEqual({ email: "x@example.com", role: "member" }); });
  });
});
