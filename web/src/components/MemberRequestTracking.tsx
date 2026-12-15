import { useId, useState } from "react";

import { isOpenStatus, useRequestAction, type MemberRequest, type RequestAction } from "../api/memberRequests";
import { tmr } from "../i18n-member-requests";
import { formatWorkMinutes, formatZoned, fromZonedInput, toZonedInput } from "../lib/zonedTime";
import { useConfirm } from "./confirm-context";
import { useToast } from "./toast-context";
import { Button, FieldError, Input, Label, StatusBadge } from "./ui";

/** The status badge of a member request (ADR-0119, ADR-0126). */
export function MemberRequestStatus({ r }: { r: Pick<MemberRequest, "status"> }) {
  switch (r.status) {
    case "done":
      return <StatusBadge name={tmr.statusDone} category="done" />;
    case "confirmed":
      return <StatusBadge name={tmr.statusConfirmed} category="done" />;
    case "accepted":
      return <StatusBadge name={tmr.statusAccepted} category="in_progress" />;
    case "waiting":
      return <StatusBadge name={tmr.statusWaiting} category="todo" />;
    default:
      return <StatusBadge name={tmr.statusOpen} category="in_progress" />;
  }
}

/** Kind, deadline and "overdue" chips of a request, for its row and its page. */
export function DeadlineChips({ r }: { r: MemberRequest }) {
  if (!r.tracked) return null;
  return (
    <>
      {r.kind === "urgent" && (
        <span className="rounded bg-red-100 px-1.5 text-2xs font-semibold text-red-800 dark:bg-red-950 dark:text-red-200">{tmr.kindUrgent}</span>
      )}
      {r.effective_due_at && isOpenStatus(r.status) && (
        <span data-due className="text-xs text-zinc-600 dark:text-zinc-300">
          {tmr.dueAt(formatZoned(r.effective_due_at, r.timezone))}
        </span>
      )}
      {r.overdue && (
        <span data-overdue className="rounded bg-red-600 px-1.5 text-2xs font-semibold text-white">{tmr.overdueBadge}</span>
      )}
    </>
  );
}

const toastFor: Record<RequestAction["step"], string> = {
  accept: tmr.toastAccepted,
  proposal: tmr.toastProposal,
  due: tmr.toastDue,
  wait: tmr.toastWaiting,
  resume: tmr.toastResumed,
  confirm: tmr.toastConfirmed,
  reopen: tmr.toastReopened,
};

/**
 * The tracked life cycle (ADR-0126): the recipient accepts (optionally
 * proposing another deadline), waits on the sender and resumes; the sender
 * answers a proposal, changes the deadline, ends a wait, and confirms or
 * reopens a resolved request. The server checks every step.
 */
export function TrackingActions({ r }: { r: MemberRequest }) {
  const act = useRequestAction(r.id);
  const toast = useToast();
  const confirm = useConfirm();
  const incoming = r.box === "inbox";
  const [proposing, setProposing] = useState(false);
  const [proposal, setProposal] = useState("");
  const [editingDue, setEditingDue] = useState(false);
  const [due, setDue] = useState("");
  const propId = useId();
  const dueId = useId();
  const run = (a: RequestAction, after?: () => void) => {
    act.mutate(a, {
      onSuccess: () => {
        toast("success", toastFor[a.step]);
        after?.();
      },
    });
  };
  const open = isOpenStatus(r.status);
  const zoned = (iso: string) => formatZoned(iso, r.timezone);

  return (
    <div className="space-y-3">
      {r.proposed_due_at && (
        <div role="status" className="rounded-lg bg-sky-50 p-3 text-sm ring-1 ring-sky-200 dark:bg-sky-950/40 dark:ring-sky-900">
          <p>{tmr.proposalPending(zoned(r.proposed_due_at))}</p>
          {!incoming && open && (
            <div className="mt-2 flex flex-wrap gap-2">
              <Button variant="primary" disabled={act.isPending} onClick={() => { run({ step: "proposal", accept: true }); }}>
                {tmr.proposalAccept}
              </Button>
              <Button disabled={act.isPending} onClick={() => { run({ step: "proposal", accept: false }); }}>
                {tmr.proposalReject}
              </Button>
            </div>
          )}
        </div>
      )}
      {r.waiting_since && (
        <p className="text-sm text-zinc-600 dark:text-zinc-300">⏸️ {tmr.waitingSince(zoned(r.waiting_since))}</p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {incoming && r.status === "open" && !proposing && (
          <>
            <Button variant="primary" disabled={act.isPending} onClick={() => { run({ step: "accept" }); }}>{tmr.accept}</Button>
            {r.tracked && (
              <Button
                variant="ghost"
                onClick={() => {
                  setProposing(true);
                  setProposal(r.effective_due_at ? toZonedInput(r.effective_due_at, r.timezone) : "");
                }}
              >
                {tmr.proposeDue}
              </Button>
            )}
          </>
        )}
        {incoming && (r.status === "open" || r.status === "accepted") && (
          <Button disabled={act.isPending} onClick={() => { run({ step: "wait" }); }} title={tmr.waitHint}>⏸️ {tmr.wait}</Button>
        )}
        {r.status === "waiting" && (
          <Button variant={incoming ? "secondary" : "primary"} disabled={act.isPending} onClick={() => { run({ step: "resume" }); }}>
            ▶️ {incoming ? tmr.resume : tmr.resumeSender}
          </Button>
        )}
        {!incoming && open && r.tracked && !editingDue && (
          <Button
            variant="ghost"
            onClick={() => {
              setEditingDue(true);
              setDue(r.due_at ? toZonedInput(r.due_at, r.timezone) : "");
            }}
          >
            {tmr.changeDue}
          </Button>
        )}
        {!incoming && r.status === "done" && (
          <>
            <Button variant="primary" disabled={act.isPending} onClick={() => { run({ step: "confirm" }); }}>✓ {tmr.confirm}</Button>
            <Button
              disabled={act.isPending}
              onClick={() => {
                void confirm({ title: tmr.reopen, body: tmr.reopenConfirm, action: tmr.reopen }).then((ok) => {
                  if (ok) run({ step: "reopen" });
                });
              }}
            >
              ↩️ {tmr.reopen}
            </Button>
          </>
        )}
      </div>
      {incoming && r.status === "open" && <p className="text-xs text-zinc-500 dark:text-zinc-400">{tmr.waitHint}</p>}
      {proposing && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const iso = fromZonedInput(proposal, r.timezone);
            if (iso) run({ step: "accept", proposed_due_at: iso }, () => { setProposing(false); });
          }}
        >
          <div>
            <Label htmlFor={propId}>{tmr.proposeDue}</Label>
            <Input id={propId} type="datetime-local" step={60} required value={proposal} onChange={(e) => { setProposal(e.target.value); }} />
          </div>
          <Button type="submit" variant="primary" disabled={act.isPending || proposal === ""}>{tmr.accept}</Button>
          <Button variant="ghost" onClick={() => { setProposing(false); }}>{tmr.cancel}</Button>
        </form>
      )}
      {editingDue && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const iso = fromZonedInput(due, r.timezone);
            if (iso) run({ step: "due", due_at: iso }, () => { setEditingDue(false); });
          }}
        >
          <div>
            <Label htmlFor={dueId}>{tmr.due}</Label>
            <Input id={dueId} type="datetime-local" step={60} required value={due} onChange={(e) => { setDue(e.target.value); }} />
          </div>
          <Button type="submit" variant="primary" disabled={act.isPending || due === ""}>{tmr.saveDue}</Button>
          <Button variant="ghost" onClick={() => { setEditingDue(false); }}>{tmr.cancel}</Button>
        </form>
      )}
      <FieldError error={act.error} />
    </div>
  );
}

/** What the timeline reads: never the request's text, so the admin panel
 * (ADR-0127) can show it too. */
export type TimelineFields = Pick<MemberRequest, "timezone" | "tracked" | "steps" | "pauses" | "late_minutes" | "late_reason" | "excused">;

/** The minute-level timeline and the waits of a request. */
export function RequestTimeline({ r }: { r: TimelineFields }) {
  const headingId = useId();
  const zoned = (iso: string) => formatZoned(iso, r.timezone);
  const steps = r.steps ?? [];
  const pauses = r.pauses ?? [];
  return (
    <section aria-labelledby={headingId} className="rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <h2 id={headingId} className="text-sm font-semibold">{tmr.timeline}</h2>
      {!r.tracked && <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tmr.untracked}</p>}
      <ol className="mt-2 space-y-1.5 text-sm">
        {steps.map((s, i) => (
          <li key={`${s.action}-${String(i)}`} data-step={s.action} className="flex flex-wrap gap-x-2">
            <time dateTime={s.at} className="shrink-0 font-mono text-xs leading-5 text-zinc-500 tabular-nums dark:text-zinc-400">
              {zoned(s.at)}
            </time>
            <span>{tmr.steps[s.action]}</span>
            {s.due_at && (s.action === "due_proposed" || s.action === "due_changed" || s.action === "sent" || s.action.startsWith("proposal")) && (
              <span className="text-xs leading-5 text-zinc-500 dark:text-zinc-400">→ {zoned(s.due_at)}</span>
            )}
            <span className="text-xs leading-5 text-zinc-500 dark:text-zinc-400">· {s.actor_name ?? tmr.system}</span>
          </li>
        ))}
      </ol>
      {pauses.length > 0 && (
        <>
          <h3 className="mt-3 text-xs font-semibold text-zinc-600 dark:text-zinc-300">{tmr.pauses}</h3>
          <ul className="mt-1 space-y-1 text-xs text-zinc-600 dark:text-zinc-300">
            {pauses.map((p) => (
              <li key={p.started_at} data-pause>
                {tmr.pauseLine(zoned(p.started_at), p.ended_at ? zoned(p.ended_at) : tmr.pauseRunning, formatWorkMinutes(p.work_minutes))}
              </li>
            ))}
          </ul>
        </>
      )}
      {r.late_minutes != null && r.late_minutes > 0 && (
        <p className="mt-3 text-sm">
          <span className="font-medium text-red-700 dark:text-red-400">{tmr.lateBy(formatWorkMinutes(r.late_minutes))}</span>
          {r.excused && <span className="ml-2 rounded bg-emerald-100 px-1.5 text-2xs font-semibold text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200">{tmr.excusedBadge}</span>}
          {r.late_reason && <span className="block text-zinc-600 dark:text-zinc-300">{tmr.lateReason}: {r.late_reason}</span>}
        </p>
      )}
    </section>
  );
}
