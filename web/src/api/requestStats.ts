// Request performance (ADR-0127): admins see every member, a member their own.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api, apiGetFile, path } from "./client";
import { saveBlob } from "./evidence";
import type { RequestPause, RequestStatus, RequestStep } from "./memberRequests";

/** One person's numbers; times are working minutes, empty when nothing to measure. */
export interface RequestStatsRow {
  user_id: string;
  display_name: string;
  received: number;
  resolved: number;
  open: number;
  overdue_now: number;
  on_time: number;
  late: number;
  excused: number;
  reopened: number;
  on_time_pct: number | null;
  response_median: number | null;
  response_avg: number | null;
  resolution_median: number | null;
  resolution_avg: number | null;
  paused_minutes: number;
}

export interface RequestStats {
  from: string;
  to: string;
  timezone: string;
  total: RequestStatsRow;
  rows: RequestStatsRow[];
}

/** One request of a person's list: times and lateness, never its text. */
export interface StatsRequest {
  id: string;
  sender: { id: string; display_name: string };
  recipient: { id: string; display_name: string };
  kind: "urgent" | "normal";
  status: RequestStatus;
  created_at: string;
  due_at: string | null;
  effective_due_at: string | null;
  first_seen_at: string | null;
  accepted_at: string | null;
  done_at: string | null;
  confirmed_at: string | null;
  response_minutes: number | null;
  resolution_minutes: number | null;
  paused_minutes: number;
  overdue: boolean;
  late_minutes: number | null;
  late_reason: string | null;
  excused: boolean;
  reopen_count: number;
  /** The viewer sent or received it: they may open it. */
  party: boolean;
  steps: RequestStep[];
  pauses: RequestPause[];
}

const statsKey = (ws: string) => ["ws", ws, "request-stats"] as const;
const range = (from: string, to: string) => `?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`;

export const useRequestStats = (ws: string, from: string, to: string) =>
  useQuery({
    enabled: ws !== "" && from !== "" && to !== "",
    queryKey: [...statsKey(ws), "all", from, to],
    queryFn: () => api<RequestStats>("GET", path`/workspaces/${ws}/member-requests/stats` + range(from, to)),
  });

export const useMyRequestStats = (ws: string, from: string, to: string) =>
  useQuery({
    enabled: ws !== "" && from !== "" && to !== "",
    queryKey: [...statsKey(ws), "me", from, to],
    queryFn: () => api<RequestStats>("GET", path`/workspaces/${ws}/member-requests/stats/me` + range(from, to)),
  });

export const useStatsRequests = (ws: string, user: string, from: string, to: string) =>
  useQuery({
    enabled: ws !== "" && user !== "" && from !== "" && to !== "",
    queryKey: [...statsKey(ws), "user", user, from, to],
    queryFn: () =>
      api<{ requests: StatsRequest[] }>("GET", path`/workspaces/${ws}/member-requests/stats/users/${user}/requests` + range(from, to))
        .then((r) => r.requests),
  });

/** An admin marks a late resolve excused, or takes it back (ADR-0126). */
export function useExcuseRequest(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, excused }: { id: string; excused: boolean }) =>
      api<undefined>("POST", path`/workspaces/${ws}/member-requests/${id}/excuse`, { excused }),
    onSuccess: () => qc.invalidateQueries({ queryKey: statsKey(ws) }),
  });
}

/** Downloads the panel's table as .xlsx in the UI language. */
export async function downloadRequestStats(ws: string, from: string, to: string, lang: string): Promise<void> {
  const res = await apiGetFile(path`/workspaces/${ws}/member-requests/stats/export` + range(from, to) + "&lang=" + encodeURIComponent(lang));
  saveBlob(res.blob, `requests-${from}_${to}.xlsx`);
}
