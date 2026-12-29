import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useNavigate } from "react-router";

import { useMe } from "../api/hooks";
import { notificationKeys, useMarkRead, useUnreadCount } from "../api/notifications";
import { syncPush } from "../lib/push";
import { safePath } from "../sw/payload";

/**
 * Connects the app with its service worker (ADR-0151): opens what a tapped
 * notification points to, refreshes the bell when a push arrives and keeps
 * the icon's badge equal to the unread count. Renders nothing.
 */
export function PushBridge({ opened }: { opened: number | null }) {
  const me = useMe().data?.id;
  const unread = useUnreadCount().data?.unread;
  const { mutate: markRead } = useMarkRead();
  const navigate = useNavigate();
  const qc = useQueryClient();

  useEffect(() => {
    if (opened !== null) markRead(opened);
  }, [opened, markRead]);

  useEffect(() => {
    if (me) syncPush(me).catch((err: unknown) => { console.error("push sync", err); });
  }, [me]);

  useEffect(() => {
    if (!("serviceWorker" in navigator)) return;
    const onMessage = (e: MessageEvent<unknown>) => {
      const m = e.data as { type?: unknown; url?: unknown; id?: unknown } | null;
      if (m?.type === "nebula.push") void qc.invalidateQueries({ queryKey: notificationKeys.all });
      if (m?.type !== "nebula.open") return;
      if (typeof m.id === "number") markRead(m.id);
      void navigate(safePath(m.url, window.location.origin));
    };
    navigator.serviceWorker.addEventListener("message", onMessage);
    return () => { navigator.serviceWorker.removeEventListener("message", onMessage); };
  }, [qc, navigate, markRead]);

  useEffect(() => {
    if (unread === undefined || !("setAppBadge" in navigator)) return;
    navigator.setAppBadge(unread).catch(() => undefined); // 0 clears it
  }, [unread]);

  return null;
}
