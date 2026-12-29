import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";

import { useMarkSeen, useMyRequest, useMyRequests, useMyRequestsUnseen, type MyRequest } from "../api/forms";
import {
  isOpenStatus,
  useAnswerMemberRequest,
  useMarkMemberRequestSeen,
  useMemberRequest,
  useMemberRequestCounts,
  useMemberRequests,
  useWithdrawMemberRequest,
  type MemberRequest,
  type RequestBox,
} from "../api/memberRequests";
import { ApiError } from "../api/client";
import { useWorkspaces } from "../api/hooks";
import { useMyRequestStats } from "../api/requestStats";
import { useConfirm } from "../components/confirm-context";
import { Layout } from "../components/Layout";
import { DeadlineChips, MemberRequestStatus, RequestTimeline, TrackingActions } from "../components/MemberRequestTracking";
import { NewMemberRequest } from "../components/NewMemberRequest";
import { PeriodPicker, StatsTable } from "../components/RequestStatsView";
import { useToast } from "../components/toast-context";
import { Icon } from "../components/icons";
import { Button, EmptyState, ErrorState, FieldError, Label, Select, Spinner, StatusBadge, Textarea } from "../components/ui";
import { t } from "../i18n";
import { tf } from "../i18n-forms";
import { tmr } from "../i18n-member-requests";
import { cn } from "../lib/cn";
import { defaultPeriod, type Period } from "../lib/requestStats";
import { formatBytes, formatDateTime, formatRelative } from "../lib/format";

type Tab = "inbox" | "sent" | "forms" | "stats";
const TABS: readonly Tab[] = ["inbox", "sent", "forms", "stats"];

/**
 * /requests — "Tələblərim": requests sent to me and by me (ADR-0119), and the
 * requester's own form submissions (ADR-0032). Works without any workspace
 * membership (then only the forms tab has anything).
 */
export function MyRequestsPage() {
  const [params, setParams] = useSearchParams();
  const raw = params.get("tab");
  const [creating, setCreating] = useState(false);
  const countsQ = useMemberRequestCounts();
  const formsQ = useMyRequestsUnseen();
  const counts = countsQ.data;
  const forms = formsQ.data ?? 0;
  const badge = { inbox: counts?.inbox_unseen ?? 0, sent: counts?.sent_unseen ?? 0, forms, stats: 0 };
  // A bare /requests (the header link) opens where the news is: the first tab
  // with something unseen, else the inbox. Until both counts settle we show
  // nothing rather than flash the wrong tab.
  const explicit = TABS.includes(raw as Tab) ? (raw as Tab) : null;
  const settled = !countsQ.isPending && !formsQ.isPending;
  const tab: Tab = explicit ?? (TABS.find((k) => badge[k] > 0) ?? "inbox");
  const label = { inbox: tmr.tabInbox, sent: tmr.tabSent, forms: tmr.tabForms, stats: tmr.stats.mine };
  const tabsRef = useRef<HTMLDivElement>(null);
  const select = (next: Tab, focus = false) => {
    setParams({ tab: next }, { replace: true });
    if (focus) tabsRef.current?.querySelector<HTMLElement>(`[data-tab="${next}"]`)?.focus();
  };
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const i = TABS.indexOf(tab);
    const next = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: TABS.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    select(TABS[(next + TABS.length) % TABS.length] ?? "inbox", true);
  };
  return (
    <Layout crumbs={[{ label: tf.myRequests }]}>
      <div className="h-full overflow-y-auto">
        <div className="mx-auto max-w-3xl space-y-4 p-4 md:p-6">
          <div className="flex flex-wrap items-start gap-3">
            <div className="min-w-0 flex-1">
              <h1 className="text-lg font-semibold">{tf.myRequests}</h1>
              <p className="text-sm text-zinc-500 dark:text-zinc-400">{tmr.hint}</p>
            </div>
            <Button variant="primary" onClick={() => { setCreating(true); }}>
              <Icon name="mail" className="size-4" /> {tmr.newRequest}
            </Button>
          </div>
          <div ref={tabsRef} role="tablist" aria-label={tf.myRequests} onKeyDown={onKeyDown} className="flex gap-1 overflow-x-auto border-b border-zinc-200 [scrollbar-width:none] dark:border-zinc-800">
            {TABS.map((k) => (
              <button
                key={k}
                type="button"
                role="tab"
                id={`req-tab-${k}`}
                data-tab={k}
                aria-selected={tab === k}
                aria-controls={`req-panel-${k}`}
                tabIndex={tab === k ? 0 : -1}
                onClick={() => { select(k); }}
                className={cn(
                  "inline-flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2 text-sm whitespace-nowrap max-sm:px-2.5 pointer-coarse:min-h-11",
                  tab === k
                    ? "border-brand-600 font-medium text-zinc-900 dark:text-zinc-100"
                    : "border-transparent text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-100",
                )}
              >
                {label[k]}
                {badge[k] > 0 && (
                  <span className={cn("rounded-full px-1.5 text-2xs font-semibold text-white", k === "inbox" ? "bg-amber-500" : "bg-brand-600")}>
                    {badge[k] > 99 ? "99+" : badge[k]}
                  </span>
                )}
              </button>
            ))}
          </div>
          <div role="tabpanel" id={`req-panel-${tab}`} aria-labelledby={`req-tab-${tab}`}>
            {!explicit && !settled ? <Spinner /> : tab === "forms" ? <FormRequests /> : tab === "stats" ? <MyStats /> : <MemberRequests box={tab} />}
          </div>
        </div>
      </div>
      <NewMemberRequest open={creating} onClose={() => { setCreating(false); }} />
    </Layout>
  );
}

/** Requests between members (ADR-0119), one box. */
function MemberRequests({ box }: { box: RequestBox }) {
  const q = useMemberRequests(box);
  const list = q.data?.pages.flatMap((p) => p.requests) ?? [];
  if (q.isPending) return <Spinner />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />;
  if (list.length === 0) return <EmptyState>{box === "inbox" ? tmr.noInbox : tmr.noSent}</EmptyState>;
  return (
    <>
      <ul className="divide-y divide-zinc-100 rounded-xl bg-white ring-1 ring-zinc-200 dark:divide-zinc-800 dark:bg-zinc-900 dark:ring-zinc-800">
        {list.map((r) => <MemberRequestRow key={r.id} r={r} />)}
      </ul>
      {q.hasNextPage && (
        <Button className="mt-4" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          {q.isFetchingNextPage ? t.loadingMore : tmr.loadMore}
        </Button>
      )}
    </>
  );
}

function MemberRequestRow({ r }: { r: MemberRequest }) {
  const incoming = r.box === "inbox";
  const who = incoming ? tmr.from(r.sender.display_name) : tmr.to(r.recipient.display_name);
  return (
    <li>
      <Link
        to={`/requests/m/${encodeURIComponent(r.id)}`}
        data-request={r.id}
        className={cn(
          "flex flex-col gap-1 p-3 hover:bg-zinc-50 sm:flex-row sm:items-center sm:gap-3 dark:hover:bg-zinc-800/50",
          incoming && isOpenStatus(r.status) && "border-l-4 border-amber-500",
          r.unseen && incoming && "bg-amber-50/70 dark:bg-amber-950/30",
        )}
      >
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="flex min-w-0 items-center gap-2">
            <span className="shrink-0 text-xs text-zinc-500 dark:text-zinc-400">{who}</span>
            {r.unseen && (
              <span className="shrink-0 rounded-full bg-amber-500 px-1.5 text-2xs font-medium text-white">
                {incoming ? tmr.newBadge : tmr.newAnswer}
              </span>
            )}
          </span>
          <span className="truncate text-sm font-medium">{r.body}</span>
        </span>
        <span className="flex shrink-0 flex-wrap items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
          <DeadlineChips r={r} />
          <MemberRequestStatus r={r} />
          <time dateTime={r.created_at} title={formatDateTime(r.created_at)}>{formatRelative(r.created_at)}</time>
        </span>
      </Link>
    </li>
  );
}

/** The member's own request numbers (ADR-0127), one workspace at a time. */
function MyStats() {
  const id = useId();
  const workspaces = (useWorkspaces().data ?? []).filter((w) => w.role !== "guest");
  const [picked, setPicked] = useState("");
  const current = workspaces.find((w) => w.slug === picked) ?? workspaces[0];
  const ws = current?.slug ?? "";
  const [period, setPeriod] = useState<Period | null>(null);
  const p = period ?? defaultPeriod(current?.timezone);
  const q = useMyRequestStats(ws, p.from, p.to);
  return (
    <div className="space-y-3">
      <p className="text-sm text-zinc-500 dark:text-zinc-400">{tmr.stats.mineHint}</p>
      <div className="flex flex-wrap items-end gap-3">
        {workspaces.length > 1 && (
          <div>
            <Label htmlFor={`${id}-ws`}>{tmr.stats.workspace}</Label>
            <Select id={`${id}-ws`} value={ws} onChange={(e) => { setPicked(e.target.value); }}>
              {workspaces.map((w) => <option key={w.slug} value={w.slug}>{w.name}</option>)}
            </Select>
          </div>
        )}
        <PeriodPicker value={p} onChange={setPeriod} tz={current?.timezone} />
      </div>
      {ws === "" ? null : q.isPending ? (
        <Spinner />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : (
        <StatsTable stats={q.data} showTotal={false} />
      )}
    </div>
  );
}

/** The requester's own form submissions (ADR-0032). */
function FormRequests() {
  const q = useMyRequests();
  const list = q.data?.pages.flatMap((p) => p.requests) ?? [];
  if (q.isPending) return <Spinner />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => void q.refetch()} />;
  if (list.length === 0) return <EmptyState>{tf.noRequests}</EmptyState>;
  return (
    <>
      <p className="mb-2 text-sm text-zinc-500 dark:text-zinc-400">{tf.myRequestsHint}</p>
      <ul className="divide-y divide-zinc-100 rounded-xl bg-white ring-1 ring-zinc-200 dark:divide-zinc-800 dark:bg-zinc-900 dark:ring-zinc-800">
        {list.map((r) => <Row key={r.id} r={r} />)}
      </ul>
      {q.hasNextPage && (
        <Button className="mt-4" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          {q.isFetchingNextPage ? t.loadingMore : tf.loadMore}
        </Button>
      )}
    </>
  );
}

/** /requests/m/:id — one member request (ADR-0119): read it, answer it, or withdraw it. */
export function MemberRequestPage() {
  const { id = "" } = useParams();
  const q = useMemberRequest(id);
  const seen = useMarkMemberRequestSeen();
  const { mutate } = seen;
  const unseen = q.data?.unseen === true;
  useEffect(() => {
    if (unseen) mutate(id);
  }, [unseen, id, mutate]);

  let body;
  if (q.isPending) body = <Spinner />;
  else if (q.isError) body = <ErrorState error={q.error} />;
  else body = <MemberRequestView r={q.data} />;
  return (
    <Layout crumbs={[{ label: tf.myRequests, to: "/requests" }, { label: tmr.badge }]}>
      <div className="h-full overflow-y-auto">
        <div className="mx-auto max-w-2xl space-y-4 p-4 md:p-6">
          <Link to={q.data?.box === "sent" ? "/requests?tab=sent" : "/requests"} className="text-sm text-brand-700 hover:underline dark:text-brand-300">
            ← {tmr.back}
          </Link>
          {body}
        </div>
      </div>
    </Layout>
  );
}

function MemberRequestView({ r }: { r: MemberRequest }) {
  const incoming = r.box === "inbox";
  const answer = useAnswerMemberRequest(r.id);
  const withdraw = useWithdrawMemberRequest();
  const confirm = useConfirm();
  const toast = useToast();
  const navigate = useNavigate();
  const [reply, setReply] = useState("");
  const [lateReason, setLateReason] = useState("");
  const replyId = useId();
  const reasonId = useId();
  const open = isOpenStatus(r.status);
  // A late resolve needs a reason (ADR-0126): asked for when the request is
  // overdue now, or when the server says the deadline passed meanwhile.
  const askedReason = answer.error instanceof ApiError && answer.error.field === "late_reason";
  const needReason = open && (r.overdue || askedReason);

  const send = (done: boolean) => {
    const text = reply.trim();
    const reason = lateReason.trim();
    answer.mutate(
      { ...(text ? { reply: text } : {}), ...(done ? { done: true } : {}), ...(done && reason ? { late_reason: reason } : {}) },
      {
        onSuccess: () => {
          setReply("");
          setLateReason("");
          toast("success", done ? tmr.closed : tmr.replied);
        },
      },
    );
  };

  return (
    <article aria-labelledby="mreq-title" className="space-y-5">
      <header className="space-y-1">
        <p className="text-xs text-zinc-500 dark:text-zinc-400">
          {r.workspace_name} · {incoming ? tmr.from(r.sender.display_name) : tmr.to(r.recipient.display_name)}
        </p>
        <h1 id="mreq-title" className="sr-only">{tmr.badge}</h1>
        <p className="flex flex-wrap items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
          <MemberRequestStatus r={r} />
          <DeadlineChips r={r} />
          <span>{tmr.sentAt(formatDateTime(r.created_at))}</span>
          {r.done_at && <span>{tmr.doneAt(formatDateTime(r.done_at))}</span>}
        </p>
      </header>
      <section className="rounded-xl border-l-4 border-amber-500 bg-amber-50 p-4 ring-1 ring-amber-200 dark:bg-amber-950/40 dark:ring-amber-900">
        <p className="text-sm whitespace-pre-line [overflow-wrap:anywhere]">{r.body}</p>
        {r.item && (
          <p className="mt-3 text-sm">
            <span className="text-xs text-zinc-500 dark:text-zinc-400">{tmr.linkedItem}: </span>
            <Link
              className="text-brand-700 hover:underline dark:text-brand-300"
              to={`/w/${encodeURIComponent(r.item.workspace_slug)}/p/${encodeURIComponent(r.item.project_key)}?item=${String(r.item.number)}`}
            >
              <span className="font-mono text-xs">{r.item.key}</span> {r.item.title}
            </Link>
          </p>
        )}
      </section>
      <TrackingActions r={r} />
      <section aria-labelledby="mreq-reply" className="rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
        <h2 id="mreq-reply" className="text-sm font-semibold">{tmr.reply}</h2>
        {r.reply ? (
          <>
            <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tmr.replyBy(r.recipient.display_name)}</p>
            <p className="mt-1 text-sm whitespace-pre-line [overflow-wrap:anywhere]">{r.reply}</p>
            {r.replied_at && <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{formatDateTime(r.replied_at)}</p>}
          </>
        ) : (
          <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">{tmr.noReply}</p>
        )}
        {incoming && (
          <div className="mt-4 space-y-2 border-t border-zinc-100 pt-4 dark:border-zinc-800">
            <Label htmlFor={replyId}>{tmr.replyLabel}</Label>
            <Textarea
              id={replyId}
              rows={3}
              maxLength={4000}
              placeholder={tmr.replyPlaceholder}
              value={reply}
              onChange={(e) => { setReply(e.target.value); }}
            />
            {needReason && (
              <div>
                <Label htmlFor={reasonId}>{tmr.lateReason}</Label>
                <Textarea
                  id={reasonId}
                  rows={2}
                  maxLength={1000}
                  value={lateReason}
                  onChange={(e) => { setLateReason(e.target.value); }}
                />
                <p className="mt-1 text-xs text-amber-700 dark:text-amber-400">{tmr.lateReasonHint}</p>
              </div>
            )}
            <FieldError error={answer.error} />
            <div className="flex flex-wrap items-center gap-2">
              <Button disabled={answer.isPending || reply.trim() === ""} onClick={() => { send(false); }}>
                {tmr.sendReply}
              </Button>
              {open && (
                <Button variant="primary" disabled={answer.isPending || (needReason && lateReason.trim() === "")} onClick={() => { send(true); }}>
                  ✓ {tmr.done}
                </Button>
              )}
            </div>
            {open && <p className="text-xs text-zinc-500 dark:text-zinc-400">{tmr.doneHint}</p>}
          </div>
        )}
      </section>
      <RequestTimeline r={r} />
      {!incoming && (r.status === "open" || !r.tracked) && (
        <div>
          <Button
            variant="dangerGhost"
            disabled={withdraw.isPending}
            onClick={() => {
              void confirm({ title: tmr.withdraw, body: tmr.withdrawConfirm, action: tmr.withdraw, danger: true }).then((ok) => {
                if (!ok) return;
                withdraw.mutate(r.id, {
                  onSuccess: () => {
                    toast("success", tmr.withdrawn);
                    void navigate("/requests?tab=sent");
                  },
                });
              });
            }}
          >
            {tmr.withdraw}
          </Button>
          <FieldError error={withdraw.error} />
        </div>
      )}
    </article>
  );
}

function Row({ r }: { r: MyRequest }) {
  return (
    <li>
      <Link to={`/requests/${encodeURIComponent(r.id)}`} className="flex flex-col gap-1 p-3 hover:bg-zinc-50 sm:flex-row sm:items-center sm:gap-3 dark:hover:bg-zinc-800/50">
        <span className="flex min-w-0 flex-1 items-center gap-2">
          <span className="shrink-0 font-mono text-xs text-zinc-500 dark:text-zinc-400">{r.key}</span>
          <span className="truncate text-sm font-medium">{r.title}</span>
          {r.unseen && <span className="shrink-0 rounded-full bg-brand-100 px-1.5 text-2xs font-medium text-brand-700 dark:bg-brand-700 dark:text-brand-50">{tf.newBadge}</span>}
        </span>
        <span className="flex shrink-0 items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
          <RequestStatus r={r} />
          <time dateTime={r.updated_at} title={formatDateTime(r.updated_at)}>{formatRelative(r.updated_at)}</time>
        </span>
      </Link>
    </li>
  );
}

function RequestStatus({ r }: { r: MyRequest }) {
  if (r.removed || !r.status) return <StatusBadge name={tf.removed} category="canceled" />;
  return <StatusBadge name={r.status.name} category={r.status.category} />;
}

/** /requests/:id — one request: what was sent, the status and the team's message. */
export function MyRequestPage() {
  const { id = "" } = useParams();
  const q = useMyRequest(id);
  const seen = useMarkSeen();
  const unseen = q.data?.unseen === true;
  const { mutate } = seen;
  useEffect(() => {
    if (unseen) mutate(id);
  }, [unseen, id, mutate]);

  let body;
  if (q.isPending) body = <Spinner />;
  else if (q.isError) body = <ErrorState error={q.error} />;
  else {
    const d = q.data;
    body = (
      <article aria-labelledby="req-title" className="space-y-5">
        <header className="space-y-1">
          <p className="font-mono text-xs text-zinc-500 dark:text-zinc-400">{d.key} · {d.form_title} · {d.workspace}</p>
          <h1 id="req-title" className="text-lg font-semibold">{d.title}</h1>
          <p className="flex flex-wrap items-center gap-2 text-xs text-zinc-500 dark:text-zinc-400">
            <RequestStatus r={d} />
            <span>{tf.submittedAt(formatDateTime(d.created_at))}</span>
            <span>{tf.colUpdated}: {formatRelative(d.updated_at)}</span>
          </p>
        </header>
        <section aria-labelledby="req-msg" className="rounded-xl bg-brand-50 p-4 ring-1 ring-brand-100 dark:bg-zinc-900 dark:ring-zinc-800">
          <h2 id="req-msg" className="text-sm font-semibold">{tf.messageFromTeam}</h2>
          {d.message ? (
            <>
              <p className="mt-1 text-sm whitespace-pre-line">{d.message}</p>
              {d.message_at && <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{formatDateTime(d.message_at)}</p>}
            </>
          ) : (
            <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">{tf.noMessage}</p>
          )}
        </section>
        <section aria-labelledby="req-answers" className="rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
          <h2 id="req-answers" className="mb-2 text-sm font-semibold">{tf.answers}</h2>
          <dl className="space-y-3 text-sm">
            {d.answers.map((a) => (
              <div key={a.key}>
                <dt className="text-xs text-zinc-500 dark:text-zinc-400">{a.label}</dt>
                <dd className="whitespace-pre-line break-words">{a.display}</dd>
              </div>
            ))}
            {d.files.length > 0 && (
              <div>
                <dt className="text-xs text-zinc-500 dark:text-zinc-400">{tf.files}</dt>
                <dd>
                  <ul>
                    {d.files.map((f, i) => (
                      <li key={`${f.filename}-${String(i)}`}>{f.filename} <span className="text-xs text-zinc-500 dark:text-zinc-400">({formatBytes(f.size)})</span></li>
                    ))}
                  </ul>
                </dd>
              </div>
            )}
          </dl>
        </section>
      </article>
    );
  }
  return (
    <Layout crumbs={[{ label: tf.myRequests, to: "/requests?tab=forms" }, { label: q.data?.key ?? "…" }]}>
      <div className="h-full overflow-y-auto">
        <div className="mx-auto max-w-2xl space-y-4 p-4 md:p-6">
          <Link to="/requests?tab=forms" className="text-sm text-brand-700 hover:underline dark:text-brand-300">← {tf.back}</Link>
          {body}
        </div>
      </div>
    </Layout>
  );
}
