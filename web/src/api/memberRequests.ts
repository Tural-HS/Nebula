import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, path } from "./client";
import { notificationKeys } from "./notifications";

/** A request from one member to another (ADR-0119), as its sender or recipient sees it. */
export interface MemberRequest {
  id: string;
  workspace_slug: string;
  workspace_name: string;
  sender: { id: string; display_name: string };
  recipient: { id: string; display_name: string };
  body: string;
  timezone: string;
  status: RequestStatus;
  reply: string | null;
  replied_at: string | null;
  done_at: string | null;
  /** Only when the viewer can see the item's project right now. */
  item: { workspace_slug: string; project_key: string; number: number; key: string; title: string } | null;
  /** The viewer's side. */
  box: "inbox" | "sent";
  /** Recipient: not opened yet. Sender: an answer not opened yet. */
  unseen: boolean;
  created_at: string;
  updated_at: string;
  // Tracking (ADR-0126); false for requests sent before it.
  kind: RequestKind;
  tracked: boolean;
  due_at: string | null;
  effective_due_at: string | null;
  proposed_due_at: string | null;
  first_seen_at: string | null;
  accepted_at: string | null;
  confirmed_at: string | null;
  waiting_since: string | null;
  reopen_count: number;
  overdue: boolean;
  late_minutes: number | null;
  late_reason: string | null;
  excused: boolean;
  /** Only when one request is read. */
  steps?: RequestStep[];
  pauses?: RequestPause[];
}

export type RequestStatus = "open" | "accepted" | "waiting" | "done" | "confirmed";
export type RequestKind = "urgent" | "normal";

export type StepAction =
  | "sent" | "seen" | "accepted" | "due_proposed" | "proposal_accepted" | "proposal_rejected" | "due_changed"
  | "waiting" | "resumed" | "replied" | "resolved" | "confirmed" | "reopened" | "excused" | "unexcused"
  | "due_near" | "overdue";

export interface RequestStep {
  action: StepAction;
  at: string;
  actor_id: string | null;
  actor_name: string | null;
  due_at: string | null;
  prev_due_at: string | null;
}

export interface RequestPause {
  started_at: string;
  ended_at: string | null;
  work_minutes: number;
}

export const isOpenStatus = (s: RequestStatus) => s === "open" || s === "accepted" || s === "waiting";

export interface DueSuggestions {
  urgent: string;
  normal: string;
  work_hours: { start: string; end: string };
  timezone: string;
}

/** Default deadlines of both kinds for a request sent now (ADR-0126). */
export const useDueSuggestions = (workspace: string) =>
  useQuery({
    enabled: workspace !== "",
    queryKey: ["member-requests", "due-suggestions", workspace],
    queryFn: () => api<DueSuggestions>("GET", path`/workspaces/${workspace}/member-requests/due-suggestions`),
    staleTime: 60_000,
  });

export interface MemberRequestPage {
  requests: MemberRequest[];
  next_cursor: string | null;
}

export interface MemberRequestCounts {
  inbox_open: number;
  inbox_unseen: number;
  sent_unseen: number;
}

export type RequestBox = "inbox" | "sent";

export const memberRequestKeys = {
  all: ["member-requests"] as const,
  box: (box: RequestBox) => ["member-requests", "box", box] as const,
  one: (id: string) => ["member-requests", "one", id] as const,
  counts: ["member-requests", "counts"] as const,
};

export const useMemberRequests = (box: RequestBox) =>
  useInfiniteQuery({
    queryKey: memberRequestKeys.box(box),
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) =>
      api<MemberRequestPage>("GET", `/me/member-requests?box=${box}&limit=50` + (pageParam ? "&cursor=" + encodeURIComponent(pageParam) : "")),
    getNextPageParam: (last) => last.next_cursor,
  });

/** Badges of "My requests": refreshed now and then and whenever a request notification arrives. */
export const useMemberRequestCounts = () =>
  useQuery({
    queryKey: memberRequestKeys.counts,
    queryFn: () => api<MemberRequestCounts>("GET", "/me/member-requests/counts"),
    refetchInterval: 120_000,
    staleTime: 30_000,
  });

export const useMemberRequest = (id: string) =>
  useQuery({ queryKey: memberRequestKeys.one(id), queryFn: () => api<MemberRequest>("GET", path`/me/member-requests/${id}`) });

export interface NewMemberRequest {
  workspace: string;
  recipient_id: string;
  body: string;
  item_key?: string;
  kind?: RequestKind;
  due_at?: string;
}

export function useSendMemberRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ workspace, ...body }: NewMemberRequest) =>
      api<MemberRequest>("POST", path`/workspaces/${workspace}/member-requests`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberRequestKeys.all }),
  });
}

/** Opening a request marks it seen and its notifications read. */
export function useMarkMemberRequestSeen() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<undefined>("POST", path`/me/member-requests/${id}/seen`),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: memberRequestKeys.all }),
        qc.invalidateQueries({ queryKey: notificationKeys.all }),
      ]);
    },
  });
}

export function useAnswerMemberRequest(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { reply?: string; done?: boolean; late_reason?: string }) =>
      api<MemberRequest>("POST", path`/me/member-requests/${id}/answer`, body),
    onSuccess: (r) => {
      qc.setQueryData(memberRequestKeys.one(id), r);
      return qc.invalidateQueries({ queryKey: memberRequestKeys.all });
    },
  });
}

export function useWithdrawMemberRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<undefined>("DELETE", path`/me/member-requests/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: memberRequestKeys.all }),
  });
}

export type RequestAction =
  | { step: "accept"; proposed_due_at?: string }
  | { step: "proposal"; accept: boolean }
  | { step: "due"; due_at: string }
  | { step: "wait" | "resume" | "confirm" | "reopen" };

/** A step of the tracked life cycle (ADR-0126); the server checks who may take it. */
export function useRequestAction(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: RequestAction) => {
      const base = path`/me/member-requests/${id}`;
      switch (a.step) {
        case "accept":
          return api<MemberRequest>("POST", base + "/accept", a.proposed_due_at ? { proposed_due_at: a.proposed_due_at } : {});
        case "proposal":
          return api<MemberRequest>("POST", base + "/proposal", { accept: a.accept });
        case "due":
          return api<MemberRequest>("PUT", base + "/due", { due_at: a.due_at });
        default:
          return api<MemberRequest>("POST", base + "/" + a.step);
      }
    },
    onSuccess: (r) => {
      qc.setQueryData(memberRequestKeys.one(id), r);
      return qc.invalidateQueries({ queryKey: memberRequestKeys.all });
    },
  });
}
