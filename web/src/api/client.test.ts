import { describe, expect, it, vi } from "vitest";

import { terr } from "../i18n-errors";
import { api, apiBlob, ApiError, describeError, path, retryRateLimited, setTokenProvider, setUnauthorizedHandler } from "./client";
import { itemsQueryString } from "./hooks";

function fakeFetch(status: number, body?: unknown) {
  return vi.fn<typeof fetch>(() =>
    Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status })),
  );
}

describe("api", () => {
  it("sends the bearer token and JSON body, never cookies", async () => {
    setTokenProvider(() => Promise.resolve("tok-123"));
    const f = fakeFetch(200, { ok: true });
    await api("POST", "/workspaces", { slug: "x" }, f);
    const [url, init] = f.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/workspaces");
    const headers = init?.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer tok-123");
    expect(headers["Content-Type"]).toBe("application/json");
    expect(init?.credentials).toBe("omit");
    expect(init?.body).toBe('{"slug":"x"}');
  });

  it("maps the API error shape to ApiError", async () => {
    const f = fakeFetch(422, { error: { code: "validation_failed", message: "is required", field: "title" } });
    const err = await api("POST", "/x", {}, f).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 422, code: "validation_failed", field: "title", detail: "is required" });
    expect((err as ApiError).message).toBe(terr.withDetail(terr.status[422], "is required"));
  });

  it("flags conflicts and handles non-JSON errors", async () => {
    const conflict = await api("PATCH", "/x", {}, fakeFetch(409, { error: { code: "version_conflict", message: "m" } })).catch((e: unknown) => e);
    expect((conflict as ApiError).isConflict).toBe(true);
    const gw = await api("GET", "/x", undefined, vi.fn<typeof fetch>(() => Promise.resolve(new Response("<html>", { status: 502 })))).catch((e: unknown) => e);
    expect(gw).toMatchObject({ status: 502, code: "http_502", message: terr.status[502] });
  });

  it("calls the unauthorized handler on 401", async () => {
    const onUnauth = vi.fn();
    setUnauthorizedHandler(onUnauth);
    await api("GET", "/me", undefined, fakeFetch(401, { error: { code: "invalid_token", message: "m" } })).catch(() => undefined);
    expect(onUnauth).toHaveBeenCalledOnce();
  });

  it("reports a lost connection in words people understand", async () => {
    const down = vi.fn<typeof fetch>(() => Promise.reject(new TypeError("Failed to fetch")));
    const err = await api("GET", "/x", undefined, down).catch((e: unknown) => e);
    expect(err).toMatchObject({ status: 0, code: "network", message: terr.network, detail: "Failed to fetch" });
  });

  it("returns undefined for 204", async () => {
    await expect(api("DELETE", "/x", undefined, fakeFetch(204))).resolves.toBeUndefined();
  });

  it("rejects relative paths", async () => {
    await expect(api("GET", "me", undefined, fakeFetch(200, {}))).rejects.toThrow();
  });
});

describe("retryRateLimited", () => {
  const limited = () => new Response(JSON.stringify({ error: { code: "rate_limited", message: "slow down" } }), { status: 429, headers: { "Retry-After": "0" } });

  it("downloads a file after a 429 instead of failing (ADR-0004)", async () => {
    const f = vi.fn<typeof fetch>()
      .mockResolvedValueOnce(limited())
      .mockResolvedValueOnce(new Response("PDF", { status: 200 }));
    const blob = await apiBlob("/x/content", f);
    expect(await blob.text()).toBe("PDF");
    expect(f).toHaveBeenCalledTimes(2);
  });

  it("gives up after three retries and never retries other errors", async () => {
    const always = vi.fn<typeof fetch>(() => Promise.resolve(limited()));
    await expect(apiBlob("/x", always)).rejects.toMatchObject({ status: 429 });
    expect(always).toHaveBeenCalledTimes(4);
    // A long wait is a deliberate limit (exports): the caller explains it at once.
    const exports = vi.fn(() => Promise.reject(new ApiError(429, "rate_limited", "x", undefined, 30)));
    await expect(retryRateLimited(exports)).rejects.toMatchObject({ status: 429 });
    expect(exports).toHaveBeenCalledTimes(1);
    const gone = vi.fn(() => Promise.reject(new ApiError(404, "not_found", "x")));
    await expect(retryRateLimited(gone)).rejects.toMatchObject({ status: 404 });
    expect(gone).toHaveBeenCalledTimes(1);
  });
});

describe("path", () => {
  it("encodes every interpolated segment", () => {
    expect(path`/workspaces/${"a/../b"}/projects/${"K?x=1"}`).toBe("/workspaces/a%2F..%2Fb/projects/K%3Fx%3D1");
  });
});

describe("itemsQueryString", () => {
  it("builds filters and cursor", () => {
    const qs = new URLSearchParams(itemsQueryString({ q: " login ", assignee: "me" }, "abc"));
    expect(Object.fromEntries(qs)).toEqual({ limit: "100", q: "login", assignee: "me", cursor: "abc" });
    expect(itemsQueryString({ q: "", assignee: "" }, null)).toBe("limit=100");
  });
});

describe("describeError", () => {
  it("translates known codes instead of showing the server's English", () => {
    expect(describeError(409, "approval_pending", "this item is waiting for approval")).toBe(terr.codes.approval_pending);
    expect(describeError(409, "status_in_use", "items still use this status; move them first")).toBe(terr.codes.status_in_use);
  });

  it("keeps the list the person needs", () => {
    expect(describeError(409, "close_lock", "these fields are all set, clear one before reopening: Ödədi, Portal"))
      .toBe(terr.withDetail(terr.codes.close_lock, "Ödədi, Portal"));
  });

  it("falls back to the status, with the detail only for input errors", () => {
    expect(describeError(422, "new_code", "title is too long")).toBe(terr.withDetail(terr.status[422], "title is too long"));
    expect(describeError(500, "internal", "internal server error")).toBe(terr.codes.internal);
    expect(describeError(503, "x", "pq: connection refused")).toBe(terr.status[503]); // no internals
    expect(describeError(418, "x", undefined)).toBe(terr.status[400]);
  });

  it("says when to retry", () => {
    expect(describeError(429, "rate_limited", "slow down", 7)).toBe(`${terr.codes.rate_limited} ${terr.retryIn(7)}`);
  });
});
