// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { isIos } from "./install";
import { askLater, decodeKey, disablePush, disablePushForSignOut, enablePush, pushAskDue, pushState, syncPush, registerServiceWorker, takeOpenedPush, turnOffPush } from "./push";

const KEY = "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8";

let sub: { endpoint: string; key: Uint8Array } | null;
let made: number;
let calls: { method: string; url: string; body: unknown }[];
let permission: NotificationPermission;

const wrap = (s: { endpoint: string; key: Uint8Array }) => ({
  endpoint: s.endpoint,
  options: { applicationServerKey: s.key.buffer },
  toJSON: () => ({ endpoint: s.endpoint, keys: { p256dh: "p", auth: "a" } }),
  unsubscribe: () => { sub = null; return Promise.resolve(true); },
});

beforeEach(() => {
  sub = null;
  made = 0;
  calls = [];
  permission = "default";
  localStorage.clear();
  vi.stubGlobal("PushManager", vi.fn());
  vi.stubGlobal("Notification", {
    get permission() { return permission; },
    requestPermission: () => { if (permission === "default") permission = "granted"; return Promise.resolve(permission); },
  });
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  const pushManager = {
    getSubscription: () => Promise.resolve(sub && wrap(sub)),
    subscribe: (o: { applicationServerKey: Uint8Array }) => {
      made++;
      sub = { endpoint: `https://push.test/${String(made)}`, key: o.applicationServerKey };
      return Promise.resolve(wrap(sub));
    },
  };
  Object.defineProperty(navigator, "serviceWorker", {
    configurable: true,
    value: { getRegistration: () => Promise.resolve({ active: {}, pushManager, getNotifications: () => Promise.resolve([]) }) },
  });
  vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit) => {
    calls.push({ method: init.method ?? "GET", url, body: typeof init.body === "string" ? JSON.parse(init.body) : null });
    return Promise.resolve(url.endsWith("/me/push") ? new Response(JSON.stringify({ enabled: true, public_key: KEY })) : new Response(null, { status: 204 }));
  }));
});

afterEach(() => {
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

const sent = () => calls.filter((c) => c.method !== "GET").map((c) => `${c.method} ${c.url.replace("/api/v1/me/push", "")}`);

describe("push on this device", () => {
  it("is off until the person turns it on, and off again on sign-out", async () => {
    expect(await pushState("u1")).toBe("off");
    expect(await enablePush("u1")).toBe("on");
    expect(calls.at(-1)?.body).toEqual({ endpoint: "https://push.test/1", keys: { p256dh: "p", auth: "a" }, locale: "az" });
    expect(await pushState("u1")).toBe("on");
    await disablePushForSignOut();
    expect(sub).toBeNull();
    expect(sent()).toEqual(["PUT /subscription", "POST /unsubscribe"]);
    expect(await pushState("u1")).toBe("off");
  });

  it("does not subscribe when the person says no", async () => {
    permission = "denied";
    expect(await enablePush("u1")).toBe("denied");
    expect(made).toBe(0);
    expect(calls).toEqual([]);
  });

  it("never carries over to the next person on a shared device", async () => {
    await enablePush("u1");
    expect(await pushState("u2")).toBe("off");
    await syncPush("u2");
    // The first person's subscription is gone; the second has their own.
    expect(sent()).toEqual(["PUT /subscription", "POST /unsubscribe", "PUT /subscription"]);
    expect(sub?.endpoint).toBe("https://push.test/2");
    expect(await pushState("u1")).toBe("off");
    expect(await pushState("u2")).toBe("on");
  });

  it("is on by default where notifications are allowed, unless turned off on purpose", async () => {
    permission = "granted";
    await syncPush("u1");
    expect(await pushState("u1")).toBe("on");
    await disablePushForSignOut();
    await syncPush("u1"); // signed in again
    expect(await pushState("u1")).toBe("on");
    await turnOffPush("u1");
    await syncPush("u1");
    expect(await pushState("u1")).toBe("off");
    expect(pushAskDue("u1")).toBe(false);
    expect(pushAskDue("u2")).toBe(true);
    await enablePush("u1");
    expect(pushAskDue("u1")).toBe(true);
  });

  it("offers again a week after \"not now\"", () => {
    const day = 24 * 3600 * 1000;
    const now = Date.UTC(2026, 11, 29);
    expect(pushAskDue("u1", now)).toBe(true);
    askLater(now);
    expect(pushAskDue("u1", now + 6 * day)).toBe(false);
    expect(pushAskDue("u1", now + 8 * day)).toBe(true);
  });

  it("refreshes itself on start: replaced subscription, new server key", async () => {
    await syncPush("u1");
    expect(calls).toEqual([]); // not turned on: not a single request
    await enablePush("u1");
    sub = null; // the browser dropped it
    await syncPush("u1");
    expect(sent()).toEqual(["PUT /subscription", "PUT /subscription"]);
    expect(made).toBe(2);
    sub = { endpoint: "https://push.test/old", key: new Uint8Array(65) };
    await syncPush("u1");
    expect(made).toBe(3);
  });

  it("does not hold up signing out", async () => {
    await enablePush("u1");
    vi.stubGlobal("fetch", vi.fn(() => new Promise(() => undefined)));
    await disablePushForSignOut(10);
    expect(sub).toBeNull(); // the browser side is already off
  });

  it("waits for the worker on the very first start", async () => {
    vi.stubEnv("PROD", true);
    const real = await navigator.serviceWorker.getRegistration();
    Object.defineProperty(navigator, "serviceWorker", {
      configurable: true,
      value: {
        getRegistration: () => Promise.resolve(undefined),
        register: () => new Promise((resolve) => { setTimeout(() => { resolve(Object.assign(Object.create(real ?? null) as object, { active: null })); }, 20); }),
        ready: new Promise((resolve) => { setTimeout(() => { resolve(real); }, 40); }),
      },
    });
    registerServiceWorker();
    expect(await pushState("u1")).toBe("off");
    expect(await enablePush("u1")).toBe("on");
    vi.unstubAllEnvs();
  });

  it("is nothing without a service worker", async () => {
    Reflect.deleteProperty(navigator, "serviceWorker");
    expect(await pushState("u1")).toBe("unsupported");
    await disablePush();
    await syncPush("u1");
  });
});

describe("takeOpenedPush", () => {
  it("takes the id out of the address once", () => {
    window.history.replaceState(null, "", "/w/a/p/QA?item=1&push=42");
    expect(takeOpenedPush()).toBe(42);
    expect(window.location.search).toBe("?item=1");
    expect(takeOpenedPush()).toBeNull();
    window.history.replaceState(null, "", "/?push=x");
    expect(takeOpenedPush()).toBeNull();
    expect(window.location.search).toBe("");
  });
});

it("decodes the server key and recognises iPads", () => {
  expect(decodeKey(KEY)).toHaveLength(65);
  expect(isIos({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", maxTouchPoints: 5 })).toBe(true);
  expect(isIos({ userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", maxTouchPoints: 0 })).toBe(false);
});
