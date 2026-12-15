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
  /** Waits of the resolves (ADR-0128). */
  pauses: number;
  response_in_norm: number;
  response_measured: number;
  /** First responses within the kind's norm, of those measured. */
  response_pct: number | null;
  /** Resolves not reopened. */
  quality_pct: number | null;
  /** The weighted "Ümumi bal"; empty below min_resolved resolves. */
  score: number | null;
}

/** The score's weights (percent, sum 100) and response norms (working minutes). */
export interface ScoreSettings {
  on_time_weight: number;
  response_weight: number;
  quality_weight: number;
  urgent_response_min: number;
  normal_response_min: number;
}

export interface RequestStats {
  from: string;
  to: string;
  timezone: string;
  total: RequestStatsRow;
  rows: RequestStatsRow[];
  score_settings: ScoreSettings;
  min_resolved: number;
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

const scoreKey = (ws: string) => ["ws", ws, "request-score-settings"] as const;

export const useScoreSettings = (ws: string) =>
  useQuery({
    enabled: ws !== "",
    queryKey: scoreKey(ws),
    queryFn: () => api<ScoreSettings>("GET", path`/workspaces/${ws}/member-requests/score-settings`),
  });

/** Admins change the weights and norms; every score is recomputed (ADR-0128). */
export function useSetScoreSettings(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: ScoreSettings) => api<ScoreSettings>("PUT", path`/workspaces/${ws}/member-requests/score-settings`, body),
    onSuccess: (data) => {
      qc.setQueryData(scoreKey(ws), data);
      return qc.invalidateQueries({ queryKey: statsKey(ws) });
    },
  });
}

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
