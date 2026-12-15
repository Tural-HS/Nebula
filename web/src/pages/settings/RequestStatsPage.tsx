import { useId, useState } from "react";
import { Link } from "react-router";

import { useWorkspace } from "../../api/hooks";
import {
  downloadRequestStats, useExcuseRequest, useRequestStats, useScoreSettings, useSetScoreSettings, useStatsRequests,
  type RequestStatsRow, type ScoreSettings, type StatsRequest,
} from "../../api/requestStats";
import { MemberRequestStatus, RequestTimeline } from "../../components/MemberRequestTracking";
import { PeriodPicker, StatsTable } from "../../components/RequestStatsView";
import { useToast } from "../../components/toast-context";
import { Button, EmptyState, ErrorState, FieldError, Input, Label, Spinner } from "../../components/ui";
import { tmr } from "../../i18n-member-requests";
import { activeLocale } from "../../i18n/locale";
import { defaultPeriod, type Period } from "../../lib/requestStats";
import { formatWorkMinutes, formatZoned } from "../../lib/zonedTime";
import { Card, SettingsLayout } from "./SettingsLayout";

/** /w/:ws/settings/request-stats — the request performance panel (ADR-0127), admins only. */
export function RequestStatsPage() {
  return <SettingsLayout title={tmr.stats.title}>{(ws) => <Panel ws={ws} />}</SettingsLayout>;
}

function Panel({ ws }: { ws: string }) {
  const tz = useWorkspace(ws).data?.timezone;
  const [period, setPeriod] = useState<Period>(() => defaultPeriod(tz));
  const [picked, setPicked] = useState<RequestStatsRow | null>(null);
  const [exporting, setExporting] = useState(false);
  const toast = useToast();
  const q = useRequestStats(ws, period.from, period.to);

  const exportXlsx = async () => {
    setExporting(true);
    try {
      await downloadRequestStats(ws, period.from, period.to, activeLocale());
    } catch {
      toast("error", tmr.stats.exportFailed);
    } finally {
      setExporting(false);
    }
  };

  return (
    <div className="space-y-4">
      <p className="text-sm text-zinc-500 dark:text-zinc-400">{tmr.stats.hint}</p>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <PeriodPicker value={period} onChange={(p) => { setPeriod(p); }} tz={tz} />
        <Button disabled={exporting || !q.isSuccess} onClick={() => void exportXlsx()}>
          <span aria-hidden>⬇</span> {tmr.stats.export}
        </Button>
      </div>
      {q.isPending ? (
        <Spinner />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : q.data.rows.length === 0 ? (
        <EmptyState>{tmr.stats.noRows}</EmptyState>
      ) : (
        <StatsTable admin stats={q.data} picked={picked?.user_id} onPick={(r) => { setPicked((p) => (p?.user_id === r.user_id ? null : r)); }} />
      )}
      {picked && q.isSuccess && (
        <MemberRequests ws={ws} row={picked} period={period} tz={q.data.timezone} onClose={() => { setPicked(null); }} />
      )}
      <ScoreSettingsCard ws={ws} />
    </div>
  );
}

const SCORE_FIELDS = [
  ["on_time_weight", tmr.stats.onTimeWeight, 0, 100],
  ["response_weight", tmr.stats.responseWeight, 0, 100],
  ["quality_weight", tmr.stats.qualityWeight, 0, 100],
  ["urgent_response_min", tmr.stats.urgentNorm, 5, 1440],
  ["normal_response_min", tmr.stats.normalNorm, 5, 1440],
] as const;

/** The score's weights and response norms (ADR-0128). */
function ScoreSettingsCard({ ws }: { ws: string }) {
  const q = useScoreSettings(ws);
  return (
    <Card label={tmr.stats.scoreTitle}>
      <h2 className="text-sm font-semibold">{tmr.stats.scoreTitle}</h2>
      <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tmr.stats.scoreHint}</p>
      {q.isPending ? <Spinner /> : q.isError ? <ErrorState error={q.error} /> : <ScoreForm ws={ws} initial={q.data} />}
    </Card>
  );
}

function ScoreForm({ ws, initial }: { ws: string; initial: ScoreSettings }) {
  const id = useId();
  const [v, setV] = useState<Record<keyof ScoreSettings, string>>(() => ({
    on_time_weight: String(initial.on_time_weight), response_weight: String(initial.response_weight),
    quality_weight: String(initial.quality_weight), urgent_response_min: String(initial.urgent_response_min),
    normal_response_min: String(initial.normal_response_min),
  }));
  const save = useSetScoreSettings(ws);
  const toast = useToast();
  const num = (k: keyof ScoreSettings) => Number.parseInt(v[k], 10);
  const sum = num("on_time_weight") + num("response_weight") + num("quality_weight");
  const valid = SCORE_FIELDS.every(([k, , min, max]) => Number.isInteger(num(k)) && num(k) >= min && num(k) <= max) && sum === 100;
  return (
    <form
      className="mt-3 space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (!valid) return;
        save.mutate({
          on_time_weight: num("on_time_weight"), response_weight: num("response_weight"), quality_weight: num("quality_weight"),
          urgent_response_min: num("urgent_response_min"), normal_response_min: num("normal_response_min"),
        }, { onSuccess: () => { toast("success", tmr.stats.saved); } });
      }}
    >
      <div className="grid gap-3 sm:grid-cols-3">
        {SCORE_FIELDS.map(([k, label, min, max]) => (
          <div key={k}>
            <Label htmlFor={`${id}-${k}`}>{label}</Label>
            <Input id={`${id}-${k}`} type="number" inputMode="numeric" min={min} max={max} step={1} required value={v[k]}
              onChange={(e) => { setV((old) => ({ ...old, [k]: e.target.value })); }} />
          </div>
        ))}
      </div>
      <p data-weight-sum className={sum === 100 ? "text-xs text-zinc-500 dark:text-zinc-400" : "text-xs font-medium text-red-700 dark:text-red-400"}>
        {tmr.stats.weightSum(Number.isNaN(sum) ? 0 : sum)}
      </p>
      <FieldError error={save.error} />
      <Button type="submit" variant="primary" disabled={!valid || save.isPending}>{tmr.stats.save}</Button>
    </form>
  );
}

/** One member's requests in the period, each with its minute-level timeline. */
function MemberRequests({ ws, row, period, tz, onClose }: { ws: string; row: RequestStatsRow; period: Period; tz: string; onClose: () => void }) {
  const q = useStatsRequests(ws, row.user_id, period.from, period.to);
  return (
    <section aria-label={tmr.stats.requestsOf(row.display_name)} className="space-y-3">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-semibold">{tmr.stats.requestsOf(row.display_name)}</h2>
        <Button onClick={onClose}>{tmr.stats.close}</Button>
      </div>
      {q.isPending ? (
        <Spinner />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : q.data.length === 0 ? (
        <EmptyState>{tmr.stats.noRequests}</EmptyState>
      ) : (
        <ul className="space-y-2">
          {q.data.map((r) => <StatsRequestItem key={r.id} ws={ws} r={r} tz={tz} />)}
        </ul>
      )}
    </section>
  );
}

const hm = (v: number | null) => (v == null ? "—" : formatWorkMinutes(v));

function StatsRequestItem({ ws, r, tz }: { ws: string; r: StatsRequest; tz: string }) {
  const excuse = useExcuseRequest(ws);
  const toast = useToast();
  const zoned = (iso: string | null) => (iso ? formatZoned(iso, tz) : "—");
  const late = r.late_minutes != null && r.late_minutes > 0;
  const setExcused = (excused: boolean) => {
    excuse.mutate({ id: r.id, excused }, {
      onSuccess: () => { toast("success", excused ? tmr.stats.toastExcused : tmr.stats.toastUnexcused); },
    });
  };
  return (
    <li data-stats-request={r.id} className="rounded-xl bg-white ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <details>
        <summary className="flex cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 p-3 text-sm">
          {r.kind === "urgent" && (
            <span className="rounded bg-red-100 px-1.5 text-2xs font-semibold text-red-800 dark:bg-red-950 dark:text-red-200">{tmr.kindUrgent}</span>
          )}
          <span className="font-medium">{r.sender.display_name} → {r.recipient.display_name}</span>
          <MemberRequestStatus r={r} />
          {r.overdue && <span className="rounded bg-red-600 px-1.5 text-2xs font-semibold text-white">{tmr.overdueBadge}</span>}
          {late && (
            <span className="text-xs font-medium text-red-700 dark:text-red-400">
              {tmr.stats.late(formatWorkMinutes(r.late_minutes ?? 0))}
              {r.excused && <span className="ml-1.5 rounded bg-emerald-100 px-1.5 text-2xs font-semibold text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200">{tmr.excusedBadge}</span>}
            </span>
          )}
          <span className="flex w-full flex-wrap gap-x-4 text-xs text-zinc-500 tabular-nums dark:text-zinc-400">
            <span>{tmr.stats.created}: {zoned(r.created_at)}</span>
            <span>{tmr.stats.due}: {zoned(r.effective_due_at ?? r.due_at)}</span>
            <span data-response>{tmr.stats.response}: {hm(r.response_minutes)}</span>
            <span data-resolution>{tmr.stats.resolution}: {hm(r.resolution_minutes)}</span>
          </span>
        </summary>
        <div className="space-y-2 border-t border-zinc-100 p-3 dark:border-zinc-800">
          <RequestTimeline r={{ ...r, timezone: tz, tracked: true }} />
          <div className="flex flex-wrap gap-2">
            {late && (
              <Button disabled={excuse.isPending} onClick={() => { setExcused(!r.excused); }}>
                {r.excused ? tmr.stats.unexcuse : tmr.stats.excuse}
              </Button>
            )}
            {r.party && (
              <Link to={`/requests/m/${encodeURIComponent(r.id)}`} className="self-center text-sm text-brand-700 hover:underline dark:text-brand-300">
                {tmr.stats.openRequest}
              </Link>
            )}
          </div>
          <FieldError error={excuse.error} />
        </div>
      </details>
    </li>
  );
}
