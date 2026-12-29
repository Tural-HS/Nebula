import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, path } from "./client";

export type NotificationKind =
  | "mention"
  | "assigned"
  | "overdue"
  | "comment"
  // Approvals (ADR-0026)
  | "approval_requested"
  | "approval_applied"
  | "approval_rejected"
  | "approval_canceled"
  // Watchers (ADR-0028)
  | "status_changed"
  | "assignee_changed"
  | "due_changed"
  | "link_added"
  // Approval deadlines and re-approval (ADR-0034)
  | "approval_overdue"
  | "approval_invalidated"
  // SLA targets (ADR-0045)
  | "sla_at_risk"
  | "sla_breached"
  // Yearly date reminders, e.g. birthdays (ADR-0054)
  | "anniversary"
  // Dates announced ahead of time, e.g. KASKO end dates (ADR-0069)
  | "date_reminder"
  // A document approved automatically and ready to download (ADR-0097)
  | "document_ready"
  // A customer in the risk project still holds a document in force (ADR-0134)
  | "document_valid"
  // To admins: a marked field changed, an item was deleted (ADR-0149)
  | "field_changed"
  | "item_deleted"
  // Member requests (ADR-0119): a new one to its recipient; a reply or
  // "done" to its sender. These have no item.
  | "request"
  | "request_replied"
  | "request_done"
  | "request_accepted"
  | "request_due_proposed"
  | "request_proposal_answered"
  | "request_due_changed"
  | "request_waiting"
  | "request_resumed"
  | "request_reopened"
  | "request_confirmed"
  | "request_due_near"
  | "request_overdue";

/** One entry of GET /me/notifications; item key and title are current. */
export interface AppNotification {
  id: number;
  kind: NotificationKind;
  read: boolean;
  created_at: string;
  workspace_slug: string;
  workspace_name: string;
  project_key: string;
  item_number: number;
  item_key: string;
  item_title: string;
  actor_id: string | null;
  actor_name: string | null;
  /** Member requests (ADR-0119): the request, and the start of its text; item fields are empty. */
  request_id?: string | null;
  request_excerpt?: string;
  /** field_changed only: the marked fields, choices by label (ADR-0149). */
  changes?: readonly { name: string; from: unknown; to: unknown }[];
}

export interface NotificationPage {
  notifications: AppNotification[];
  next_cursor: string | null;
}

export interface UnreadCount {
  unread: number;
  capped: boolean;
}

export const notificationKeys = {
  all: ["notifications"] as const,
  count: ["notifications", "count"] as const,
  list: ["notifications", "list"] as const,
};

/** Polling interval of the unread badge (ADR-0017); a push refreshes it at once (ADR-0151). */
export const COUNT_POLL_MS = 30_000;

export const useUnreadCount = () =>
  useQuery({
    queryKey: notificationKeys.count,
    queryFn: () => api<UnreadCount>("GET", "/me/notifications/unread-count"),
    refetchInterval: COUNT_POLL_MS, // paused while the tab is hidden; refetched on focus
    refetchOnWindowFocus: true,
    staleTime: 10_000,
  });

/** The latest page of notifications, newest first. */
export const latestNotifications = () => api<NotificationPage>("GET", "/me/notifications?limit=20");

export const useNotifications = (enabled: boolean) =>
  useQuery({
    enabled,
    queryKey: notificationKeys.list,
    queryFn: latestNotifications,
    staleTime: 0,
  });

export function useMarkRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: number) => api<undefined>("POST", path`/me/notifications/${id}/read`),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.all }),
  });
}

export function useMarkAllRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<{ marked: number }>("POST", "/me/notifications/read-all"),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.all }),
  });
}
