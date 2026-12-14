// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { RelatedProject, RelationSettings } from "../api/related";
import { t } from "../i18n";
import { tp } from "../i18n-project";
import { RelatedProjects } from "./RelatedProjects";
import { RelatedProjectsSettings } from "./RelatedProjectsSettings";
import { ToastProvider } from "./toast";

// ADR-0122: quick links between related projects. Synthetic projects.
const rel = (key: string, current = false, visibility: RelatedProject["visibility"] = "workspace"): RelatedProject =>
  ({ key, name: `${key} name`, visibility, current });

let related: RelatedProject[] = [];
let settings: RelationSettings = { auto: [], added: [], hidden: [] };
let calls: { method: string; url: string; body?: unknown }[] = [];
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  calls = [];
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    calls.push({ method, url, body: init.body });
    if (method === "GET" && url.endsWith("/related")) return Promise.resolve(json({ projects: related }));
    if (method === "GET" && url.endsWith("/related/settings")) return Promise.resolve(json(settings));
    if (method === "GET" && url.endsWith("/projects")) {
      return Promise.resolve(json({ projects: ["REY", "MAH", "ETB", "RST", "RSK"].map((key) => ({ key, name: `${key} name`, visibility: "workspace" })) }));
    }
    if (method === "PUT") {
      const body = JSON.parse(init.body as string) as { added: string[]; hidden: string[] };
      settings = { ...settings, ...body };
      return Promise.resolve(json(settings));
    }
    return Promise.resolve(json({}, 404));
  }));
});

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

function renderWith(node: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={qc}><MemoryRouter><ToastProvider>{node}</ToastProvider></MemoryRouter></QueryClientProvider>);
}

describe("RelatedProjects strip", () => {
  it("links every related project and marks the current one", async () => {
    related = [rel("ETB"), rel("MAH"), rel("REY", true), rel("RSK", false, "private"), rel("RST")];
    renderWith(<RelatedProjects ws="acme" project="REY" />);
    const nav = await screen.findByRole("navigation", { name: tp.related.label });
    const links = within(nav).getAllByRole("link");
    expect(links.map((l) => l.textContent.slice(0, 3))).toEqual(["ETB", "MAH", "REY", "RSK", "RST"]);
    const current = within(nav).getByRole("link", { current: "page" });
    expect(current.getAttribute("href")).toBe("/w/acme/p/REY");
    expect(current.getAttribute("aria-label")).toBe("REY — REY name");
    expect(within(nav).getByRole("link", { name: "MAH — MAH name" }).getAttribute("href")).toBe("/w/acme/p/MAH");
  });

  it("renders nothing for a project with no related project", async () => {
    related = [];
    renderWith(<RelatedProjects ws="acme" project="REY" />);
    await waitFor(() => { expect(calls.some((c) => c.url.endsWith("/related"))).toBe(true); });
    expect(screen.queryByRole("navigation")).toBeNull();
  });
});

describe("RelatedProjectsSettings", () => {
  it("shows the derived links and saves additions and hidden projects", async () => {
    settings = { auto: ["ETB", "MAH"], added: [], hidden: [] };
    renderWith(<RelatedProjectsSettings ws="acme" project="REY" />);
    await waitFor(() => { expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["ETB — ETB name", "MAH — MAH name"]); });
    const save = screen.getByRole("button", { name: t.save });
    expect(save.hasAttribute("disabled")).toBe(true);
    // Derived projects are not offered again as additions.
    const add = screen.getByLabelText(tp.related.add);
    expect([...add.querySelectorAll("option")].map((o) => o.getAttribute("value"))).toEqual(["", "RSK", "RST"]);
    fireEvent.change(add, { target: { value: "RST" } });
    fireEvent.change(screen.getByLabelText(tp.related.hide), { target: { value: "MAH" } });
    fireEvent.click(save);
    await waitFor(() => { expect(calls.some((c) => c.method === "PUT")).toBe(true); });
    const put = calls.find((c) => c.method === "PUT");
    expect(put?.url).toContain("/projects/REY/related/settings");
    expect(JSON.parse(put?.body as string)).toEqual({ added: ["RST"], hidden: ["MAH"] });
  });

  it("removes an addition", async () => {
    settings = { auto: [], added: ["RSK"], hidden: [] };
    renderWith(<RelatedProjectsSettings ws="acme" project="REY" />);
    fireEvent.click(await screen.findByRole("button", { name: `${tp.remove}: RSK` }));
    expect(screen.queryByRole("button", { name: `${tp.remove}: RSK` })).toBeNull();
    expect(screen.getByText(tp.related.autoNone)).toBeTruthy();
  });
});
