// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { tp } from "../i18n-project";
import { ProjectApprovers, type ProjectApproverRule } from "./ProjectApprovers";
import { ToastProvider } from "./toast";

// ADR-0091: a project picks its own approvers for a guarded status. Synthetic people.
const rule = (patch: Partial<ProjectApproverRule> = {}): ProjectApproverRule => ({
  workflow_id: "wf", workflow_name: "Post", status_id: "st", status_name: "Təsdiqləndi", min_approvals: 1,
  workflow: { approver_roles: [], approver_user_ids: ["u1"] }, project: null, in_use: true, ...patch,
});
const members = [
  { user_id: "u1", email: "a@example.com", display_name: "Aysel", role: "admin" },
  { user_id: "u2", email: "b@example.com", display_name: "Babək", role: "member" },
  { user_id: "u3", email: "c@example.com", display_name: "Qonaq", role: "guest" },
];

let rules: ProjectApproverRule[] = [];
let calls: { method: string; url: string; body?: unknown }[] = [];
const json = (body: unknown, status = 200) =>
  new Response(status === 204 ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  rules = [rule()];
  calls = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    calls.push({ method, url, body: init.body });
    if (method === "GET" && url.endsWith("/approvers")) return Promise.resolve(json({ approvers: rules }));
    if (method === "GET" && url.endsWith("/members")) return Promise.resolve(json({ members }));
    if (method === "GET" && url.endsWith("/projects")) return Promise.resolve(json({ projects: [{ key: "SMM", visibility: "workspace" }] }));
    if (method === "PUT") return Promise.resolve(json(rule({ project: JSON.parse(init.body as string) as ProjectApproverRule["project"] })));
    if (method === "DELETE") return Promise.resolve(json(null, 204));
    return Promise.resolve(json({}, 404));
  }));
});

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function setup(canEdit = true) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><ToastProvider><ProjectApprovers ws="acme" project="SMM" canEdit={canEdit} /></ToastProvider></QueryClientProvider>);
}

describe("ProjectApprovers", () => {
  it("shows the workflow's approvers and saves the project's own", async () => {
    setup();
    await screen.findByText("Post → Təsdiqləndi");
    await waitFor(() => { expect(screen.getByTestId("approvers-current").textContent).toBe("Aysel"); });
    expect(screen.getByText(new RegExp(tp.approversFromWorkflow))).toBeTruthy();
    expect(screen.queryByLabelText("Qonaq")).toBeNull(); // guests never approve
    fireEvent.click(screen.getByLabelText("Babək"));
    fireEvent.click(screen.getByRole("button", { name: tp.approversSave }));
    await waitFor(() => { expect(calls.some((c) => c.method === "PUT")).toBe(true); });
    const put = calls.find((c) => c.method === "PUT");
    expect(put?.url).toContain("/projects/SMM/approvers/st");
    expect(JSON.parse(put?.body as string)).toEqual({ approver_user_ids: ["u2"], approver_roles: [] });
  });

  it("offers going back to the workflow's approvers", async () => {
    rules = [rule({ project: { approver_roles: [], approver_user_ids: ["u2"] } })];
    setup();
    await waitFor(() => { expect(screen.getByTestId("approvers-current").textContent).toBe("Babək"); });
    fireEvent.click(screen.getByRole("button", { name: tp.approversReset }));
    await waitFor(() => { expect(calls.some((c) => c.method === "DELETE")).toBe(true); });
  });

  it("collapses rules of workflows the project does not use", async () => {
    rules = [rule({ in_use: false, workflow_name: "Digər", status_id: "st2" })];
    setup();
    expect(await screen.findByText(tp.approversNoneUsed)).toBeTruthy();
    expect(screen.getByText(tp.approversOther(1))).toBeTruthy();
  });

  it("is read-only without admin rights", async () => {
    setup(false);
    await screen.findByText("Post → Təsdiqləndi");
    expect(screen.queryByRole("button", { name: tp.approversSave })).toBeNull();
  });
});
