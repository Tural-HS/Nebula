import { api } from "./client";

/** GET /me/push: the key a browser subscribes with (ADR-0151). */
export interface PushInfo {
  enabled: boolean;
  public_key: string;
}

export const getPushInfo = () => api<PushInfo>("GET", "/me/push");

export const savePushSubscription = (sub: PushSubscriptionJSON, locale: string) =>
  api<undefined>("PUT", "/me/push/subscription", { endpoint: sub.endpoint, keys: { p256dh: sub.keys?.p256dh, auth: sub.keys?.auth }, locale });

export const deletePushSubscription = (endpoint: string) => api<undefined>("POST", "/me/push/unsubscribe", { endpoint });
