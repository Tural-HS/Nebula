import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { Link, useNavigate } from "react-router";

import { useQueryClient } from "@tanstack/react-query";

import { memberRequestKeys } from "../api/memberRequests";
import { latestNotifications, useMarkAllRead, useMarkRead, useNotifications, useUnreadCount, type AppNotification } from "../api/notifications";
import { chime, requestChime, setSoundEnabled, soundEnabled } from "../lib/chime";
import { cn } from "../lib/cn";
import { formatDateTime, formatRelative } from "../lib/format";
import { badgeText, isRequestNotification, notificationHref, notificationLead, notificationText } from "../lib/notifications";
import { tmr } from "../i18n-member-requests";
import { tn } from "../i18n-notifications";
import { Icon } from "./icons";
import { PushSettings } from "./PushSettings";
import { useToast } from "./toast-context";
import { EmptyState, ErrorState, Spinner } from "./ui";

/** At most this many toasts for one poll: a burst is read in the bell. */
const MAX_ALERTS = 3;

/**
 * Incoming notifications as toasts at the top, with a chime (ADR-0097).
 * The unread count is polled anyway; when it grows, the latest page is read
 * and every unread notification newer than the last one seen is shown. The
 * first load only sets that mark: old notifications never pop up.
 * A new member request (ADR-0119) has its own sound and toast; one sound per
 * poll, the request's when there is one.
 */
function useIncomingAlerts(unread: number | undefined) {
  const toast = useToast();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const lastId = useRef<number | null>(null);
  const lastCount = useRef<number | undefined>(undefined);
  useEffect(() => {
    if (unread === undefined) return;
    const prev = lastCount.current;
    lastCount.current = unread;
    if (lastId.current !== null && (prev === undefined || unread <= prev)) return;
    let cancelled = false;
    void latestNotifications().then((page) => {
      if (cancelled) return;
      const newest = page.notifications.reduce((m, n) => Math.max(m, n.id), 0);
      const mark = lastId.current;
      lastId.current = Math.max(mark ?? 0, newest);
      if (mark === null) return;
      const fresh = page.notifications.filter((n) => !n.read && n.id > mark).reverse().slice(-MAX_ALERTS);
      if (fresh.length === 0) return;
      const requests = fresh.filter((n) => n.kind === "request");
      if (requests.length > 0) requestChime();
      else chime();
      if (fresh.some(isRequestNotification)) void qc.invalidateQueries({ queryKey: memberRequestKeys.all });
      for (const n of fresh) {
        toast(n.kind === "request" ? "request" : "info", notificationText(n), { label: tn.open, run: () => { void navigate(notificationHref(n)); } });
      }
    }, () => undefined); // a failed poll shows nothing; the bell still counts
    return () => { cancelled = true; };
  }, [unread, toast, navigate, qc]);
}

/**
 * Header bell with the unread badge and a dropdown of the latest
 * notifications (ADR-0017). The count is polled every 30 s and on focus.
 */
export function NotificationBell() {
  const [open, setOpen] = useState(false);
  const count = useUnreadCount();
  const list = useNotifications(open);
  const markRead = useMarkRead();
  const markAll = useMarkAllRead();
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const panelId = useId();
  const headingId = useId();

  useIncomingAlerts(count.data?.unread);
  const [sound, setSound] = useState(soundEnabled);
  const unread = count.data?.unread ?? 0;
  const capped = count.data?.capped ?? false;
  const badge = badgeText(unread, capped);

  // Announce changes of the count (not the first load) to screen readers.
  const [seen, setSeen] = useState<number | undefined>(undefined);
  const [announcement, setAnnouncement] = useState("");
  const current = count.data?.unread;
  if (current !== seen) {
    setSeen(current);
    if (seen !== undefined && current !== undefined) setAnnouncement(tn.liveCount(current, capped));
  }

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) buttonRef.current?.focus();
  };

  // Click outside closes the panel.
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => {
      document.removeEventListener("mousedown", onDown);
    };
  }, [open]);

  // Move focus into the list once it has loaded.
  const loaded = open && list.isSuccess;
  useEffect(() => {
    if (loaded) listRef.current?.querySelector<HTMLElement>("[data-notification]")?.focus();
  }, [loaded]);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!open) return;
    if (e.key === "Escape") {
      e.preventDefault();
      close(true);
      return;
    }
    const links = Array.from(listRef.current?.querySelectorAll<HTMLElement>("[data-notification]") ?? []);
    if (links.length === 0) return;
    const i = links.indexOf(document.activeElement as HTMLElement);
    const next = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: links.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    links[(next + links.length) % links.length]?.focus();
  };

  const items = list.data?.notifications ?? [];
  return (
    <div ref={rootRef} className="relative" onKeyDown={onKeyDown}>
      <button
        ref={buttonRef}
        type="button"
        aria-label={tn.bellLabel(unread, capped)}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => {
          if (open) close(false);
          else {
            setOpen(true);
            void count.refetch();
          }
        }}
        className="relative inline-flex size-8 items-center justify-center rounded-md pointer-coarse:size-11 text-zinc-600 hover:bg-zinc-100 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:text-zinc-300 dark:hover:bg-zinc-800"
      >
        <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden>
          <path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9" strokeLinecap="round" strokeLinejoin="round" />
          <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
        {badge && (
          <span
            aria-hidden
            className="absolute -top-0.5 -right-0.5 min-w-4 pointer-coarse:top-1 pointer-coarse:right-0.5 rounded-full bg-red-600 px-1 text-center text-2xs leading-4 font-semibold text-white"
          >
            {badge}
          </span>
        )}
      </button>
      <span className="sr-only" role="status" aria-live="polite">
        {announcement}
      </span>

      {open && (
        <div
          id={panelId}
          role="dialog"
          aria-labelledby={headingId}
          className="absolute top-full right-0 z-30 mt-2 w-96 max-w-[calc(100vw-2rem)] max-sm:fixed max-sm:inset-x-2 max-sm:top-auto max-sm:w-auto max-sm:max-w-none overflow-hidden rounded-lg bg-white shadow-xl ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-700"
        >
          <div className="flex items-center gap-1 border-b border-zinc-200 px-3 py-2 dark:border-zinc-800">
            <h2 id={headingId} className="text-sm font-semibold text-zinc-900 dark:text-zinc-100">
              {tn.title}
            </h2>
            <button
              type="button"
              aria-pressed={sound}
              title={sound ? tn.soundOn : tn.soundOff}
              aria-label={sound ? tn.soundOn : tn.soundOff}
              onClick={() => {
                setSoundEnabled(!sound);
                setSound(!sound);
                if (!sound) chime();
              }}
              className="ml-auto inline-flex items-center justify-center rounded px-2 py-1 text-xs text-zinc-600 pointer-coarse:min-h-11 pointer-coarse:min-w-11 hover:bg-zinc-100 dark:text-zinc-300 dark:hover:bg-zinc-800"
            >
              <Icon name={sound ? "sound" : "muted"} className="size-4" />
            </button>
            <button
              type="button"
              disabled={unread === 0 || markAll.isPending}
              onClick={() => {
                markAll.mutate();
              }}
              className="rounded px-2 py-1 text-xs font-medium text-brand-700 pointer-coarse:min-h-11 hover:bg-brand-50 disabled:cursor-not-allowed disabled:text-zinc-400 disabled:hover:bg-transparent dark:text-brand-300 dark:hover:bg-zinc-800"
            >
              {tn.markAllRead}
            </button>
          </div>
          <div className="max-h-[70vh] overflow-y-auto max-sm:max-h-[60dvh]">
            {list.isPending ? (
              <Spinner />
            ) : list.isError ? (
              <ErrorState error={list.error} onRetry={() => void list.refetch()} />
            ) : items.length === 0 ? (
              <EmptyState>{tn.empty}</EmptyState>
            ) : (
              <ul ref={listRef} className="divide-y divide-zinc-100 dark:divide-zinc-800">
                {items.map((n) => (
                  <NotificationRow
                    key={n.id}
                    n={n}
                    onOpen={() => {
                      if (!n.read) markRead.mutate(n.id);
                      close(false);
                    }}
                  />
                ))}
              </ul>
            )}
          </div>
          <PushSettings />
        </div>
      )}
    </div>
  );
}

function NotificationRow({ n, onOpen }: { n: AppNotification; onOpen: () => void }) {
  const request = isRequestNotification(n);
  // A new request (ADR-0119) looks different: amber, an envelope, its text.
  const incoming = n.kind === "request";
  return (
    <li>
      <Link
        to={notificationHref(n)}
        data-notification
        data-kind={n.kind}
        onClick={onOpen}
        className={cn(
          "flex gap-2 px-3 py-2.5 text-sm focus-visible:bg-zinc-100 focus-visible:-outline-offset-2 hover:bg-zinc-50 dark:hover:bg-zinc-800 dark:focus-visible:bg-zinc-800",
          !n.read && !incoming && "bg-brand-50/60 dark:bg-brand-950/40",
          incoming && "border-l-4 border-amber-500 pl-2",
          incoming && !n.read && "bg-amber-50 dark:bg-amber-950/50",
        )}
      >
        {request ? (
          <span aria-hidden className="mt-0.5 shrink-0 text-base leading-5">{requestIcon(n.kind)}</span>
        ) : (
          <span
            aria-hidden
            className={cn("mt-1.5 size-2 shrink-0 rounded-full", n.read ? "bg-transparent" : "bg-brand-600")}
          />
        )}
        <span className="min-w-0 flex-1">
          {incoming && (
            <span className="mb-0.5 inline-block rounded bg-amber-500 px-1.5 text-2xs font-semibold tracking-wide text-white uppercase">
              {tmr.badge}
            </span>
          )}
          <span className={cn("block text-zinc-800 dark:text-zinc-200", !n.read && "font-medium")}>
            {!n.read && <span className="sr-only">{tn.unread}: </span>}
            {request ? (
              <>
                {notificationLead(n)}: <span className="[overflow-wrap:anywhere]">{n.request_excerpt}</span>
              </>
            ) : (
              <>
                {notificationLead(n)}: <span className="font-mono text-xs text-zinc-500 dark:text-zinc-400">{n.item_key}</span> {n.item_title}
              </>
            )}
          </span>
          <span className="mt-0.5 block text-xs text-zinc-500 dark:text-zinc-400">
            {n.workspace_name} · <time dateTime={n.created_at} title={formatDateTime(n.created_at)}>{formatRelative(n.created_at)}</time>
          </span>
        </span>
      </Link>
    </li>
  );
}

/** The icon of a request notification (ADR-0119, ADR-0126). */
function requestIcon(kind: AppNotification["kind"]): string {
  switch (kind) {
    case "request":
      return "📨";
    case "request_done":
    case "request_confirmed":
      return "✅";
    case "request_due_near":
      return "⏰";
    case "request_overdue":
      return "⚠️";
    case "request_waiting":
      return "⏸️";
    case "request_reopened":
      return "↩️";
    case "request_due_proposed":
    case "request_due_changed":
    case "request_proposal_answered":
      return "📅";
    default:
      return "💬";
  }
}
