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
  status: "open" | "done";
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
}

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
    mutationFn: (body: { reply?: string; done?: boolean }) => api<MemberRequest>("POST", path`/me/member-requests/${id}/answer`, body),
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
