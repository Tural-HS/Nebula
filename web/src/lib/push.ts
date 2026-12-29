// Push notifications on this device (ADR-0151): opt-in per device, tied to
// the person who turned them on.
import { deletePushSubscription, getPushInfo, savePushSubscription } from "../api/push";
import { activeLocale } from "../i18n/locale";
import { isIos, isStandalone } from "./install";

/** Who turned push on here. On a shared phone the next person must not
 *  receive (or silently inherit) someone else's notifications. */
const OWNER_KEY = "nebula.push.user";

/** Who turned push off here on purpose: never turned on again by itself. */
const OFF_KEY = "nebula.push.off";
/** When "not now" was last chosen (ms). */
const LATER_KEY = "nebula.push.later";
const ASK_AGAIN_MS = 7 * 24 * 3600 * 1000;

/** install: iOS only delivers to the installed app; unsupported: say nothing. */
export type PushState = "unsupported" | "install" | "denied" | "off" | "on";

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // storage blocked: the next start sees no owner and turns push off
  }
}

const owner = () => read(OWNER_KEY);
const setOwner = (id: string | null) => { write(OWNER_KEY, id); };

/** May the app offer notifications by itself? Not after "turn off", and not
 *  within a week of "not now". */
export function pushAskDue(userId: string, now = Date.now()): boolean {
  return read(OFF_KEY) !== userId && now - Number(read(LATER_KEY) ?? 0) > ASK_AGAIN_MS;
}

export function askLater(now = Date.now()): void {
  write(LATER_KEY, String(now));
}

/** The registration this page started, until it is done. */
let registering: Promise<ServiceWorkerRegistration | null> | null = null;

/** The page's service worker, or null (not supported, or `vite dev`). On the
 *  very first start it is still being registered: that is waited for, not
 *  taken for "not supported". */
async function registration(): Promise<ServiceWorkerRegistration | null> {
  if (!("serviceWorker" in navigator)) return null;
  return (await navigator.serviceWorker.getRegistration()) ?? (await registering);
}

/** Subscribing needs an active worker; a new one takes a moment. */
async function whenActive(reg: ServiceWorkerRegistration, limitMs = 15_000): Promise<ServiceWorkerRegistration> {
  if (reg.active) return reg;
  return Promise.race([
    navigator.serviceWorker.ready,
    new Promise<never>((_, reject) => { setTimeout(() => { reject(new Error("the service worker did not start")); }, limitMs); }),
  ]);
}

export function decodeKey(b64url: string): Uint8Array<ArrayBuffer> {
  const bin = atob(b64url.replaceAll("-", "+").replaceAll("_", "/"));
  return Uint8Array.from(bin, (c) => c.charCodeAt(0));
}

function sameKey(sub: PushSubscription, key: Uint8Array): boolean {
  const current = sub.options.applicationServerKey;
  if (!current) return false;
  const a = new Uint8Array(current);
  return a.length === key.length && a.every((b, i) => b === key[i]);
}

export async function pushState(userId: string): Promise<PushState> {
  if (isIos() && !isStandalone()) return "install";
  if (!("PushManager" in window) || !("Notification" in window)) return "unsupported";
  const reg = await registration();
  if (!reg) return "unsupported";
  if (Notification.permission === "denied") return "denied";
  return owner() === userId && (await reg.pushManager.getSubscription()) ? "on" : "off";
}

async function subscribe(found: ServiceWorkerRegistration, publicKey: string): Promise<void> {
  const reg = await whenActive(found);
  const key = decodeKey(publicKey);
  let sub = await reg.pushManager.getSubscription();
  if (sub && !sameKey(sub, key)) {
    await sub.unsubscribe(); // made for an earlier server key
    sub = null;
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  await savePushSubscription(sub.toJSON(), activeLocale());
}

/** Turns push on for this device. Call it straight from a tap: Safari shows
 *  the permission question only then, so nothing is awaited before it. */
export async function enablePush(userId: string): Promise<PushState> {
  const permission = await Notification.requestPermission();
  if (permission !== "granted") return permission === "denied" ? "denied" : "off";
  const reg = await registration();
  const info = await getPushInfo();
  if (!reg || !info.enabled) return "unsupported";
  await subscribe(reg, info.public_key);
  setOwner(userId);
  if (read(OFF_KEY) === userId) write(OFF_KEY, null);
  return "on";
}

/** The person's own "turn off": remembered, unlike signing out. */
export async function turnOffPush(userId: string): Promise<void> {
  write(OFF_KEY, userId);
  await disablePush();
}

/** Turns push off here and on the server; also part of signing out. The
 *  browser side goes first: it alone already stops the messages. */
export async function disablePush(): Promise<void> {
  setOwner(null);
  const reg = await registration();
  if (!reg) return;
  for (const n of await reg.getNotifications()) n.close();
  if ("clearAppBadge" in navigator) await navigator.clearAppBadge().catch(() => undefined);
  const sub = "pushManager" in reg ? await reg.pushManager.getSubscription() : null;
  if (!sub) return;
  await sub.unsubscribe();
  await deletePushSubscription(sub.endpoint);
}

/** disablePush for signing out: bounded, and never in the way of it. */
export async function disablePushForSignOut(limitMs = 3000): Promise<void> {
  await Promise.race([
    disablePush().catch((err: unknown) => { console.error("push off", err); }),
    new Promise((resolve) => setTimeout(resolve, limitMs)),
  ]);
}

/**
 * Once per start: refreshes this device on the server (a browser may replace
 * its subscription at any time), or drops a subscription that is not the
 * signed-in person's, e.g. after a session that ended without signing out.
 * Where the browser already allows notifications they are on by default:
 * signing in again turns them back on, unless the person turned them off.
 */
export async function syncPush(userId: string): Promise<void> {
  const reg = await registration();
  if (!reg || !("pushManager" in reg)) return;
  if (owner() !== userId) {
    if (owner() !== null || (await reg.pushManager.getSubscription())) await disablePush();
    if (read(OFF_KEY) === userId || (await pushState(userId)) !== "off") return;
  }
  if (Notification.permission !== "granted") return;
  const info = await getPushInfo();
  if (!info.enabled) return;
  await subscribe(reg, info.public_key);
  setOwner(userId);
}

/** Registers the service worker (production builds only, see vite.config.ts). */
export function registerServiceWorker(): void {
  if (!import.meta.env.PROD || !("serviceWorker" in navigator)) return;
  registering = navigator.serviceWorker.register("/sw.js").catch((err: unknown) => {
    console.error("service worker", err);
    return null;
  });
}

/**
 * The notification this page was opened from (?push=<id>, set by the service
 * worker). Removes the parameter; call it before the router reads the URL.
 */
export function takeOpenedPush(): number | null {
  const url = new URL(window.location.href);
  const raw = url.searchParams.get("push");
  if (raw === null) return null;
  url.searchParams.delete("push");
  window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
  return /^\d{1,15}$/.test(raw) ? Number(raw) : null;
}
