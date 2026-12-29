// What a push message says on the lock screen (ADR-0151). Shared by the
// service worker and its tests; free of DOM and React.
import { tpush as az } from "../locales/az/push";
import { tpush as en } from "../locales/en/push";
import { tpush as ru } from "../locales/ru/push";
import { tpush as tr } from "../locales/tr/push";

const TEXTS = { az, en, tr, ru };

/** Mirrors store.PushMessage. */
export interface PushPayload {
  id?: number;
  kind?: string;
  key?: string;
  count?: number;
  url: string;
  unread: number;
  locale: keyof typeof TEXTS;
}

export interface Shown {
  title: string;
  body: string;
  tag: string;
  url: string;
  id: number | null;
  unread: number | null;
}

/** Same-origin path or "/": a payload never opens another site. */
export function safePath(url: unknown, origin: string): string {
  if (typeof url !== "string" || !url.startsWith("/")) return "/";
  try {
    const u = new URL(url, origin);
    return u.origin === origin ? u.pathname + u.search : "/";
  } catch {
    return "/";
  }
}

/** Every push must show something (Safari revokes the permission
 *  otherwise), so a payload we cannot read still gives a plain message. */
export function describePush(data: unknown, origin: string): Shown {
  const p = (typeof data === "object" && data !== null ? data : {}) as Partial<PushPayload>;
  const t = p.locale !== undefined && Object.hasOwn(TEXTS, p.locale) ? TEXTS[p.locale] : az;
  const url = safePath(p.url, origin);
  const unread = typeof p.unread === "number" ? p.unread : null;
  if (typeof p.count === "number" && p.count > 0) {
    return { title: t.many(p.count), body: t.openBell, tag: "nebula-many", url, id: null, unread };
  }
  const kinds: Readonly<Record<string, string>> = t.kinds;
  const lead = p.kind !== undefined && Object.hasOwn(kinds, p.kind) ? kinds[p.kind] : undefined;
  const id = typeof p.id === "number" ? p.id : null;
  return { title: lead ?? t.one, body: p.key ?? t.openBell, tag: id === null ? "nebula" : `nebula-${String(id)}`, url, id, unread };
}
