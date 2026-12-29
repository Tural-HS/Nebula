// The service worker (ADR-0151): push messages, and a cache of the build's
// own content-hashed files. Nothing else is ever cached or intercepted:
// pages, /config.json and /api always come from the network, so a release is
// live on the next load and no customer data is stored on the device.
import { describePush } from "./payload";

declare const self: ServiceWorkerGlobalScope;
/** This build's /assets/* paths, filled in by the build (vite.config.ts). */
declare const __ASSETS__: readonly string[];

const CACHE = "nebula-assets";
const assets = new Set(__ASSETS__);

// No state is shared with open pages, so a new version takes over at once.
self.addEventListener("install", () => { void self.skipWaiting(); });

self.addEventListener("activate", (e) => {
  e.waitUntil((async () => {
    const cache = await caches.open(CACHE);
    // Files of earlier releases go; unchanged ones keep their name and stay.
    for (const req of await cache.keys()) {
      if (!assets.has(new URL(req.url).pathname)) await cache.delete(req);
    }
    await self.clients.claim();
  })());
});

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (e.request.method !== "GET" || url.origin !== self.location.origin || !assets.has(url.pathname)) return;
  e.respondWith((async () => {
    const cache = await caches.open(CACHE).catch(() => null);
    const hit = await cache?.match(url.pathname);
    if (hit) return hit;
    const res = await fetch(e.request);
    // An SPA fallback page must never be stored under a script's name.
    if (cache && res.status === 200 && !(res.headers.get("Content-Type") ?? "").includes("text/html")) {
      e.waitUntil(cache.put(url.pathname, res.clone()).catch(() => undefined)); // storage full: just not cached
    }
    return res;
  })());
});

function read(data: PushMessageData | null): unknown {
  try {
    return data?.json();
  } catch {
    return null;
  }
}

self.addEventListener("push", (e) => {
  const n = describePush(read(e.data), self.location.origin);
  e.waitUntil(Promise.all([
    self.registration.showNotification(n.title, {
      body: n.body, tag: n.tag, icon: "/icons/icon-192.png", badge: "/icons/badge-96.png", data: { url: n.url, id: n.id },
    }),
    setBadge(n.unread),
    // Open pages refresh their bell instead of waiting for the next poll.
    self.clients.matchAll({ type: "window" }).then((list) => { for (const c of list) c.postMessage({ type: "nebula.push" }); }),
  ]));
});

async function setBadge(unread: number | null): Promise<void> {
  if (unread === null || !("setAppBadge" in self.navigator)) return;
  await self.navigator.setAppBadge(unread).catch(() => undefined);
}

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const { url, id } = e.notification.data as { url: string; id: number | null };
  e.waitUntil((async () => {
    const open = await self.clients.matchAll({ type: "window" });
    const client = open.find((c) => c.visibilityState === "visible") ?? open[0];
    if (client) {
      // The page navigates itself: a real navigation would reload it, and
      // tokens live in memory only (a detour through sign-in).
      client.postMessage({ type: "nebula.open", url, id });
      await client.focus().catch(() => undefined);
      return;
    }
    const target = new URL(url, self.location.origin);
    if (id !== null) target.searchParams.set("push", String(id));
    await self.clients.openWindow(target.pathname + target.search);
  })());
});
