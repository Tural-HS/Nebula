import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";

import { ApiError } from "../api/client";
import { keys, useAddChoice, useAssignable, useDeleteItem, useMe, useFields, useItem, useItemTypes, useMembers, useProjectRules, useProjects, useTransitions, useUpdateItem, type ItemPatch } from "../api/hooks";
import type { FieldValue, Item } from "../api/types";
import { ActivityFeed } from "../components/ActivityFeed";
import { ApprovalBadge, ApprovalPanel, RequestApprovalDialog } from "../components/Approvals";
import { SlaPanel } from "../components/Sla";
import { Attachments } from "../components/Attachments";
import { Comments } from "../components/Comments";
import { DescriptionField } from "../components/DescriptionField";
import { DocumentsSection } from "../components/Documents";
import { useDocumentInfo } from "../api/documents";
import { ItemEvidenceButton } from "../components/Evidence";
import { FieldEditor } from "../components/FieldEditor";
import { LinksSection } from "../components/Links";
import { PeriodTabs } from "../components/Periods";
import { PassiveBadge } from "../components/PassiveBadge";
import { PassiveDialog } from "../components/PassiveDialog";
import { Arrears } from "../components/Arrears";
import { KeyFacts } from "../components/KeyFacts";
import { CallOutcome } from "../components/CallOutcome";
import { isPhoneField } from "../lib/phone";
import { useLinks } from "../api/links";
import { useAttachments } from "../api/attachments";
import { RequestPanel } from "../components/RequestPanel";
import { ParentCrumb, SubtaskSection } from "../components/Subtasks";
import { useToast } from "../components/toast-context";
import { WatchControl } from "../components/Watchers";
import { Avatar, Button, Dialog, DueChip, ErrorState, Select, Spinner, StatusBadge, touchField } from "../components/ui";
import { t } from "../i18n";
import { tap } from "../i18n-approvals";
import { tps } from "../i18n-passive";
import { approvalErrorCode, approvalErrorText, isLocked } from "../lib/approvals";
import { cn } from "../lib/cn";
import { withFollowed } from "../lib/formula";
import { formatDateTime } from "../lib/format";
import { inlineLink, phoneRows } from "./phoneRows";
import { callHref, paymentOf, type PayFields } from "../lib/phoneCards";
import { daysLate, LATE_CHIP, lateLevel } from "../lib/overdue";
import { amountText, withUnit } from "../lib/views";
import { useCompact, useKeyboardInset, useMediaQuery } from "../lib/responsive";
import { ActionBar, CardTabs, PayPanel } from "../components/PhoneItemCard";
import { useTabCounts, type CardTab } from "../components/cardTabs";
import { Icon } from "../components/icons";
import { WorkflowSteps } from "../components/WorkflowSteps";
import { tlg } from "../i18n-ledger";
import { tm } from "../i18n-mobile";
import { Popover } from "./ViewTools";
import { errorText } from "../lib/errors";
import { useRestoreCancelled } from "../api/deleted";
import { useLastPayment, useRevertLastPayment } from "../api/payments";
import { usePaymentUndo } from "../components/usePaymentUndo";
import { tpm } from "../i18n-payments";
import { revertSummary } from "../lib/payments";

/** Width at which the panel stops being modal (Tailwind lg). */
const WIDE = "(min-width: 1024px)";
/** What a press outside the wide panel may land on without closing it. */
const KEEP_DRAWER = "a, button, input, select, textarea, label, summary, details[open], dialog, [role=row], [role=button], [role=menu], [role=listbox], [role=dialog], [contenteditable=true], [data-keep-drawer]";

/** Previous/next item of the list the panel was opened from (ADR-0050): work through a call list. */
export interface DrawerNav {
  prev: number | null;
  next: number | null;
  /** 1-based place in the loaded list, and its length. */
  index: number;
  total: number;
  go: (n: number) => void;
}

export function ItemDrawer({ ws, project, n, canEdit, isAdmin, onClose, nav, pay = null, today }: {
  ws: string; project: string; n: number; canEdit: boolean; isAdmin: boolean; onClose: () => void; nav?: DrawerNav | undefined;
  /** The payment fields of a project with a monthly report: a phone shows and marks the payment. */
  pay?: PayFields | null; today: string;
}) {
  const item = useItem(ws, project, n);
  const panel = useRef<HTMLElement>(null);
  // iOS does not shrink the layout for the on-screen keyboard: lift the
  // panel's bottom edge above it, then keep the focused field in view.
  const inset = useKeyboardInset();
  // From lg the panel sits beside the table, which stays usable (ADR-0035):
  // no dimming, and clicking another row switches the panel. Below lg it is
  // a modal sheet over the list.
  const wide = useMediaQuery(WIDE);
  // J / K move to the next / previous item, like mail clients; never while typing.
  useEffect(() => {
    if (!nav) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey || e.ctrlKey || e.metaKey || e.repeat) return;
      const el = e.target as HTMLElement | null;
      if (el && (el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName))) return;
      if (document.querySelector("dialog[open]")) return;
      const to = e.key === "j" ? nav.next : e.key === "k" ? nav.prev : null;
      if (to === null) return;
      e.preventDefault();
      nav.go(to);
    };
    document.addEventListener("keydown", onKey);
    return () => { document.removeEventListener("keydown", onKey); };
  }, [nav]);
  useEffect(() => {
    const el = document.activeElement;
    if (inset > 0 && el instanceof HTMLElement && panel.current?.contains(el)) el.scrollIntoView({ block: "nearest" });
  }, [inset]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // A dialog opened from the panel (confirm, approval request, search)
      // handles its own Esc; only the top layer closes.
      if (e.key === "Escape" && !e.defaultPrevented && !document.querySelector("dialog[open]")) onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => { window.removeEventListener("keydown", onKey); };
  }, [onClose]);

  // From lg the panel has no backdrop. A press on empty page space outside it
  // closes it, as the backdrop does below lg. Presses on rows, cards,
  // controls, menus and dialogs keep it: they open another item or act on
  // the page (ADR-0035). A press on a scrollbar keeps it too.
  useEffect(() => {
    if (!wide) return;
    const onDown = (e: PointerEvent) => {
      if (e.button !== 0) return;
      const el = e.target;
      if (!(el instanceof Element) || !el.isConnected || panel.current?.contains(el)) return;
      if (document.querySelector("dialog[open]") || el.closest(KEEP_DRAWER)) return;
      if (el instanceof HTMLElement && (e.offsetX > el.clientWidth || e.offsetY > el.clientHeight)) return;
      onClose();
    };
    document.addEventListener("pointerdown", onDown);
    return () => { document.removeEventListener("pointerdown", onDown); };
  }, [wide, onClose]);

  // Below lg the panel is modal (WCAG 2.4.3): focus moves into it on open,
  // Tab stays inside, and focus returns to what opened it (the row) on close.
  useEffect(() => {
    if (wide) return;
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    panel.current?.focus({ preventScroll: true });
    const trap = (e: KeyboardEvent) => {
      const root = panel.current;
      if (e.key !== "Tab" || !root || document.querySelector("dialog[open]")) return;
      const els = [...root.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.offsetParent !== null);
      const first = els[0], last = els.at(-1);
      if (!first || !last) return;
      const active = document.activeElement;
      if (e.shiftKey && (active === first || active === root)) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && (active === last || !root.contains(active))) { e.preventDefault(); first.focus(); }
    };
    document.addEventListener("keydown", trap);
    return () => {
      document.removeEventListener("keydown", trap);
      if (opener?.isConnected) opener.focus({ preventScroll: true });
    };
  }, [wide]);

  return (
    <>
      {!wide && <div className="fixed inset-0 z-30 bg-zinc-950/20" onClick={onClose} aria-hidden />}
      {/* Full screen on phones, a side panel from md up, a wide panel beside
          the table from lg. Safe-area padding keeps content clear of the
          notch and the home indicator. */}
      <aside
        ref={panel}
        role="dialog"
        aria-modal={wide ? undefined : "true"}
        aria-label={item.data?.key ?? t.loading}
        tabIndex={-1}
        style={inset > 0 ? { bottom: inset } : undefined}
        data-typing={inset > 0 || undefined}
        className="@container fixed inset-y-0 right-0 z-40 flex w-full max-w-xl flex-col overflow-y-auto overscroll-contain bg-white pr-[env(safe-area-inset-right)] shadow-2xl md:pr-0 md:pb-[env(safe-area-inset-bottom)] lg:w-(--drawer-w) lg:max-w-none lg:border-l lg:border-zinc-200 lg:shadow-xl dark:bg-zinc-900 dark:lg:border-zinc-800"
      >
        {item.isPending || item.isError ? (
          <>
            {/* Close is always reachable, also when loading fails (on a phone
                the panel covers the screen and there is no Esc key). */}
            <div className="sticky top-0 flex justify-end border-b border-zinc-200 bg-white px-4 pt-[max(0.5rem,env(safe-area-inset-top))] pb-2 md:px-5 md:py-3 dark:border-zinc-800 dark:bg-zinc-900">
              <CloseButton onClose={onClose} />
            </div>
            {item.isPending ? (
              <Spinner />
            ) : (
              <ErrorState
                error={item.error}
                onRetry={item.error instanceof ApiError && item.error.status === 404 ? undefined : () => { void item.refetch(); }}
              />
            )}
          </>
        ) : (
          <ItemDetails key={item.data.id} ws={ws} project={project} item={item.data} canEdit={canEdit} isAdmin={isAdmin} onClose={onClose} nav={nav} pay={pay} today={today} />
        )}
      </aside>
    </>
  );
}

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])';

function CloseButton({ onClose }: { onClose: () => void }) {
  return (
    <Button variant="ghost" onClick={onClose} aria-label={t.close} title={t.close} className="min-h-11 min-w-11 shrink-0 text-lg md:text-sm">
      <span aria-hidden>✕</span>
    </Button>
  );
}

function ItemDetails({ ws, project, item, canEdit, isAdmin, onClose, nav, pay, today }: {
  pay: PayFields | null; today: string;
  ws: string; project: string; item: Item; canEdit: boolean; isAdmin: boolean; onClose: () => void; nav?: DrawerNav | undefined;
}) {
  const qc = useQueryClient();
  const toast = useToast();
  const update = useUpdateItem(ws, project);
  const del = useDeleteItem(ws, project);
  // A strict project never deletes: items are cancelled instead (ADR-0110).
  const strict = useProjects(ws).data?.find((p) => p.key === project)?.strict_cancel ?? false;
  const members = useMembers(ws);
  const assignable = useAssignable(ws, project);
  const types = useItemTypes(ws);
  const fields = useFields(ws);
  const rules = useProjectRules(ws, project);
  const addChoice = useAddChoice(ws);
  const transitions = useTransitions(ws, project, item.number);
  const me = useMe();
  const [title, setTitle] = useState(item.title);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [passiveOpen, setPassiveOpen] = useState(false);
  // Undo a "paid" tick (ADR-0135): the toast after a tick here, and for
  // admins the item's last payment of today from the "…" menu.
  const paymentUndo = usePaymentUndo(ws, project);
  const lastPayment = useLastPayment(ws, project, item.number, isAdmin);
  const revertLast = useRevertLastPayment(ws, project);
  const [confirmRevert, setConfirmRevert] = useState(false);
  // Phones (ADR-0155): tabs instead of one long page, a bar of daily actions.
  const phone = useCompact();
  const [picked, setPicked] = useState<CardTab | null>(null);
  const [confirmPaid, setConfirmPaid] = useState(false);
  const [paying, setPaying] = useState(false);
  const [called, setCalled] = useState(false);
  const [confirmRestore, setConfirmRestore] = useState(false);
  const restoreCancelled = useRestoreCancelled(ws, project);
  // A cancelled item of a strict project: an admin may bring it back (ADR-0140).
  const restorable = isAdmin && strict && item.status.category === "canceled";
  const revertible = isAdmin && lastPayment.data?.revertible === true;
  const [due, setDue] = useState(item.due_date ?? "");
  // The drawer stays open beside the list: a change made elsewhere (a table
  // cell, the calendar, another person) must show here, and leaving a field
  // the person did not edit must never write the old value back.
  const [titleDirty, setTitleDirty] = useState(false);
  const [dueDirty, setDueDirty] = useState(false);
  const [seen, setSeen] = useState({ title: item.title, due: item.due_date ?? "" });
  if (seen.title !== item.title || seen.due !== (item.due_date ?? "")) {
    setSeen({ title: item.title, due: item.due_date ?? "" });
    if (!titleDirty) setTitle(item.title);
    if (!dueDirty) setDue(item.due_date ?? "");
  }
  // Sections with content always show; empty ones wait behind "+ …" (same queries as the sections: cached once).
  const links = useLinks(ws, project, item.number);
  const files = useAttachments(ws, project, item.number);
  const [opened, setOpened] = useState<ReadonlySet<Extra>>(new Set());
  const filled: Record<Extra, boolean> = {
    description: Boolean(item.description),
    subtasks: (item.subtasks?.count ?? 0) > 0,
    links: (links.data?.length ?? 0) > 0,
    files: (files.data?.attachments.length ?? 0) > 0,
  };
  // A letter's text is written on its sheet, not in the description field (ADR-0115).
  const docInfo = useDocumentInfo(ws, project, item.number).data;
  const isLetter = Boolean(docInfo?.letter);
  const counts = useTabCounts(ws, project, item.number, files.data?.attachments.length ?? 0);
  const show = (x: Extra) => (filled[x] || opened.has(x)) && !(x === "description" && isLetter);
  const collapsed = (["description", "subtasks", "links", "files"] as const)
    .filter((x) => !show(x) && !(x === "subtasks" && item.parent) && !(x === "description" && isLetter));

  const memberName = (id: string | null) => (id ? (members.data?.find((m) => m.user_id === id)?.display_name ?? "…") : null);

  // Edits are applied one after another, each with the version returned by the
  // previous one. Without this, two quick edits (status, then title) both send
  // the same old version and the second is rejected as a conflict with
  // yourself. Real conflicts with other people are still detected.
  const version = useRef(item.version);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  useEffect(() => {
    version.current = Math.max(version.current, item.version);
  }, [item.version]);

  const onSaveError = (err: unknown) => {
    if (approvalErrorCode(err)) {
      // Locked by a pending request, or a guarded move (ADR-0026).
      toast("error", approvalErrorText(err));
      void qc.invalidateQueries({ queryKey: keys.item(ws, project, item.number) });
    } else if (err instanceof ApiError && err.isConflict) {
      // Only version_conflict means "someone else changed it"; other 409s
      // (close_lock, complete_requires, archived…) say their own reason.
      toast("error", err.code === "version_conflict" ? t.conflict : err.message);
      void qc.invalidateQueries({ queryKey: keys.item(ws, project, item.number) });
    } else if (err instanceof ApiError && err.field === "status_id") {
      toast("error", t.transitionNotAllowed);
    } else {
      toast("error", err instanceof ApiError ? err.message : t.errorGeneric);
    }
  };

  // Resolves whether the edit was saved (a letter's sheet shows it, ADR-0115).
  const saveAwaited = (patch: Omit<ItemPatch, "version">, onPlain?: () => void): Promise<boolean> => {
    const done = queue.current.then(async () => {
      try {
        const saved = await update.mutateAsync({ n: item.number, patch: { ...patch, version: version.current } });
        version.current = saved.version;
        if (!paymentUndo(saved)) onPlain?.();
        if (saved.payment) void qc.invalidateQueries({ queryKey: ["last-payment", ws, project, item.number] });
        void qc.invalidateQueries({ queryKey: keys.transitions(ws, project, item.number) });
        return true;
      } catch (err) {
        onSaveError(err);
        return false;
      }
    });
    queue.current = done;
    return done;
  };
  const save = (patch: Omit<ItemPatch, "version">) => { void saveAwaited(patch); };

  const type = types.data?.find((x) => x.id === item.type.id);
  const boundFields = [...(type?.fields ?? [])].sort((a, b) => a.position - b.position);
  const defs = new Map(withFollowed(fields.data ?? [], rules.data?.followed).map((f) => [f.key, f]));
  const memberMap = new Map((members.data ?? []).map((m) => [m.user_id, m]));
  // A strict project removes items only with the red "Sil" above the table
  // (the bulk bar), which moves them to the hidden
  // cancelled status on their first day (ADR-0114, ADR-0116, ADR-0123); the
  // status menu never offers that status.
  const statusOptions = [item.status, ...(transitions.data ?? []).filter((s) => !strict || s.category !== "canceled")];
  // While approval is pending the content approvers sign off on is frozen.
  const locked = isLocked(item);
  const canEditContent = canEdit && !locked;
  const [approvalTarget, setApprovalTarget] = useState<{ id: string; name: string } | null>(null);
  const changeStatus = (id: string) => {
    if (id === item.status.id) return;
    const target = transitions.data?.find((s) => s.id === id);
    if (target?.requires_approval) setApprovalTarget({ id: target.id, name: target.name });
    else save({ status_id: id });
  };

  const workflow = type?.statuses ?? [];

  const statusControl = (
    <>
            {canEditContent ? (
              <Select
                aria-label={t.status}
                value={item.status.id}
                onChange={(e) => { changeStatus(e.target.value); }}
                className="max-w-56"
              >
                {statusOptions.map((s) => (
                  <option key={s.id} value={s.id}>
                    {"requires_approval" in s && s.requires_approval ? `${s.name} (${tap.requiresApproval})` : s.name}
                  </option>
                ))}
              </Select>
            ) : (
              <StatusBadge name={item.status.name} category={item.status.category} />
            )}
            {item.approval && (
              <span className="flex items-center gap-1 text-xs text-amber-700 dark:text-amber-300">
                <ApprovalBadge approval={item.approval} /> → {item.approval.to_status.name}
              </span>
            )}
            {item.sla && <SlaPanel sla={item.sla} />}
    </>
  );
  const plainRows = (
    <>
          <dt className="text-zinc-500 dark:text-zinc-400">{t.assignee}</dt>
          <dd>
            {canEdit ? (
              <Select
                aria-label={t.assignee}
                value={item.assignee_id ?? ""}
                onChange={(e) => { save({ assignee_id: e.target.value || null }); }}
                className="max-w-56"
              >
                <option value="">{t.unassigned}</option>
                {assignable.map((m) => (
                  <option key={m.user_id} value={m.user_id}>
                    {m.display_name}
                  </option>
                ))}
              </Select>
            ) : (
              <span>{memberName(item.assignee_id) ?? t.unassigned}</span>
            )}
          </dd>

          <dt className="text-zinc-500 dark:text-zinc-400">
            <label htmlFor="item-due">{t.dueDate}</label>
          </dt>
          <dd className="flex flex-wrap items-center gap-2">
            {canEdit ? (
              <>
                <input
                  id="item-due"
                  type="date"
                  min="1900-01-01"
                  max="2200-12-31"
                  value={due}
                  onChange={(e) => { setDue(e.target.value); setDueDirty(true); }}
                  // Saved on blur: typing a date fires change events for
                  // half-typed values (year 0002) that must not be stored.
                  onBlur={() => {
                    if (dueDirty && due !== (item.due_date ?? "")) save({ due_date: due || null });
                    else setDue(item.due_date ?? "");
                    setDueDirty(false);
                  }}
                  className={cn(
                    touchField,
                    "rounded-md bg-white px-2 py-1 text-sm ring-1 ring-zinc-500 focus:ring-2 focus:ring-brand-500 dark:bg-zinc-900",
                    item.overdue && "text-red-700 ring-red-300 dark:text-red-300",
                  )}
                />
                {item.due_date && (
                  <Button variant="ghost" aria-label={t.clearDate} onClick={() => { setDue(""); save({ due_date: null }); }}>
                    {phone ? <span aria-hidden>✕</span> : t.clearDate}
                  </Button>
                )}
                {/* A phone says how late in the chip under the name. */}
                {item.overdue && !phone && <span className="text-xs font-medium text-red-700 dark:text-red-300">⏰ {t.overdue}</span>}
              </>
            ) : item.due_date ? (
              <DueChip date={item.due_date} overdue={item.overdue} />
            ) : (
              "—"
            )}
          </dd>

          <dt className="text-zinc-500 dark:text-zinc-400">{t.reporter}</dt>
          <dd className="flex items-center gap-2">
            {item.reporter_id && <Avatar name={memberName(item.reporter_id) ?? "?"} />}
            {memberName(item.reporter_id) ?? "—"}
          </dd>

          <dt className="text-zinc-500 dark:text-zinc-400">{t.updated}</dt>
          <dd className="text-zinc-600 dark:text-zinc-400">{formatDateTime(item.updated_at)}</dd>
    </>
  );
  const fieldRows = (
    <>
              {boundFields.map((b) => {
                const def = defs.get(b.key);
                if (!def) return null;
                const id = `field-${b.key}`;
                return (
                  <FieldRow key={b.key} id={id} label={def.name + (b.required ? " *" : "")} link={phone ? inlineLink(def, item.fields[b.key]) : null}>
                    <FieldEditor
                      id={id}
                      def={def}
                      value={item.fields[b.key]}
                      members={members.data ?? []}
                      disabled={!canEditContent || def.archived}
                      onCommit={(v: FieldValue) => { save({ fields: { [b.key]: v } }); }}
                      onAddChoice={canEditContent && !def.archived && (isAdmin || def.options.member_choices)
                        ? async (label) => (await addChoice.mutateAsync({ key: b.key, label })).choice.id
                        : undefined}
                    />
                  </FieldRow>
                );
              })}
    </>
  );
  const titleBox = (
    <>
        {item.parent && <ParentCrumb parent={item.parent} canEdit={canEdit} onDetach={() => { save({ parent: null }); }} />}
        {/* The invisible copy (CSS only, so the text is on the page once) gives
            the box its height: a long name is never cut off. */}
        <div data-copy={title + " "} className="grid text-xl leading-snug font-semibold tracking-tight [overflow-wrap:anywhere] after:invisible after:col-start-1 after:row-start-1 after:whitespace-pre-wrap after:content-[attr(data-copy)]">
          <textarea
            aria-label={t.title}
            value={title}
            disabled={!canEditContent}
            rows={1}
            maxLength={500}
            onChange={(e) => { setTitle(e.target.value); setTitleDirty(true); }}
            onBlur={() => {
              if (titleDirty && title.trim() && title !== item.title) save({ title });
              else setTitle(item.title);
              setTitleDirty(false);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                e.currentTarget.blur();
              }
            }}
            className="col-start-1 row-start-1 w-full resize-none overflow-hidden rounded-md bg-transparent text-xl leading-snug font-semibold tracking-tight [overflow-wrap:anywhere] hover:bg-zinc-50 focus:bg-zinc-50 dark:hover:bg-zinc-800 dark:focus:bg-zinc-800"
          />
        </div>
    </>
  );
  const dialogs = (
    <>
      {passiveOpen && (
        <PassiveDialog ws={ws} project={project} items={[item]} passive={!item.passive} open onClose={() => { setPassiveOpen(false); }} />
      )}
      {restorable && (
        <Dialog open={confirmRestore} onClose={() => { setConfirmRestore(false); }} title={t.restoreCancelledTitle(item.key)}>
          <p className="text-sm text-zinc-600 dark:text-zinc-300">{t.restoreCancelledBody}</p>
          <div className="mt-5 flex flex-wrap justify-end gap-2">
            <Button onClick={() => { setConfirmRestore(false); }}>{t.cancel}</Button>
            <Button
              variant="primary"
              disabled={restoreCancelled.isPending}
              onClick={() => {
                restoreCancelled.mutate(item.number, {
                  onSuccess: () => { setConfirmRestore(false); toast("success", t.restoredCancelled(item.key)); },
                  onError: (e) => { setConfirmRestore(false); toast("error", errorText(e)); },
                });
              }}
            >
              {t.restoreCancelled}
            </Button>
          </div>
        </Dialog>
      )}
      {lastPayment.data && (
        <Dialog open={confirmRevert} onClose={() => { setConfirmRevert(false); }} title={tpm.revertTitle(item.key)}>
          <p className="text-sm text-zinc-600 dark:text-zinc-300">{tpm.revertBody(lastPayment.data.due_date, lastPayment.data.paid_on)}</p>
          <div className="mt-5 flex flex-wrap justify-end gap-2">
            <Button onClick={() => { setConfirmRevert(false); }}>{t.cancel}</Button>
            <Button
              variant="danger"
              disabled={revertLast.isPending}
              onClick={() => {
                revertLast.mutate(item.number, {
                  onSuccess: (r) => {
                    setConfirmRevert(false);
                    version.current = Math.max(version.current, r.item.version);
                    toast("success", revertSummary(item.key, r));
                  },
                  onError: (e) => { toast("error", errorText(e)); },
                });
              }}
            >
              {tpm.confirm}
            </Button>
          </div>
        </Dialog>
      )}
      <Dialog open={confirmDelete} onClose={() => { setConfirmDelete(false); }} title={t.deleteItemTitle(item.key)}>
        <p className="text-sm text-zinc-600 dark:text-zinc-300">{t.deleteItemBody}</p>
        <div className="mt-5 flex flex-wrap justify-end gap-2">
          <Button onClick={() => { setConfirmDelete(false); }}>{t.cancel}</Button>
          <Button
            variant="danger"
            disabled={del.isPending}
            onClick={() => {
              del.mutate(item.number, {
                onSuccess: () => {
                  setConfirmDelete(false);
                  toast("success", t.deleted);
                  onClose();
                },
                onError: (e) => { toast("error", errorText(e)); },
              });
            }}
          >
            {t.deleteItemAction(item.key)}
          </Button>
        </div>
      </Dialog>

          <RequestApprovalDialog ws={ws} project={project} item={item} version={() => version.current} target={approvalTarget} onClose={() => { setApprovalTarget(null); }} />
    </>
  );
  const lockedNote = locked && (<p role="status" className="rounded-md bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-200">{tap.locked}</p>);
  const approvals = <ApprovalPanel ws={ws} project={project} item={item} />;
  const callable = canEdit && boundFields.some((b) => isPhoneField(defs.get(b.key)));
  const callOutcome = (onDone?: () => void) => (
    <CallOutcome ws={ws} project={project} n={item.number} onPromise={(d) => { setDue(d); save({ due_date: d }); }} {...(onDone && { onDone })} />
  );
  const documents = (
    <DocumentsSection ws={ws} project={project} item={item} canEdit={canEditContent} onSaveDescription={(v) => saveAwaited({ description: v })} />
  );
  const description = show("description") && (
    <DescriptionField value={item.description} canEdit={canEditContent} onSave={(v) => { save({ description: v }); }} />
  );
  // One level only: a subtask has no subtasks of its own (ADR-0021).
  const subtasks = !item.parent && show("subtasks") && <SubtaskSection ws={ws} project={project} item={item} canEdit={canEdit} />;
  const linked = show("links") && <LinksSection ws={ws} project={project} item={item} canEdit={canEdit} />;
  const request = <RequestPanel ws={ws} project={project} n={item.number} canWrite={canEdit} />;
  const attachments = show("files") && <Attachments ws={ws} project={project} n={item.number} meId={me.data?.id} canWrite={canEditContent} isAdmin={isAdmin} />;
  // Empty sections fold into one row, so a record opens on its data.
  const addMore = (list: readonly Extra[]) => canEditContent && list.length > 0 && (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <span className="text-zinc-500 dark:text-zinc-400">{tlg.addMore}</span>
      {list.map((x) => (
        <Button key={x} variant="ghost" onClick={() => { setOpened((o) => new Set(o).add(x)); }}>
          + {EXTRA_LABEL[x]}
        </Button>
      ))}
    </div>
  );

  const planDef = pay ? defs.get(pay.plan) : undefined;
  const money = (v: number) => withUnit(amountText(v, planDef), planDef).replace(/[.,]00(?=\D|$)/, "");

  if (phone) {
    const has = (k: string | null | undefined) => k != null && boundFields.some((b) => b.key === k);
    const payment = pay && has(pay.plan) ? paymentOf(item, pay) : null;
    const closed = item.status.category === "canceled";
    const paidField = pay?.paid;
    const canPay = canEditContent && payment !== null && !payment.paid && !closed && !item.approval && paidField != null && has(paidField);
    const late = item.overdue && item.due_date && !payment?.paid ? Math.max(1, daysLate(item.due_date, today)) : 0;
    const level = lateLevel(late);
    // Documents can be made here, or on the lease this report belongs to (ADR-0109).
    const issues = canEditContent && ((docInfo?.templates.length ?? 0) > 0 || (docInfo?.sources?.length ?? 0) > 0);
    // A document or a letter opens on itself, anything else on its data.
    const tab = picked ?? (docInfo?.letter || docInfo?.document ? "docs" : "info");
    const markPaid = async () => {
      if (paidField == null) return;
      setPaying(true);
      const ok = await saveAwaited({ fields: { [paidField]: true } }, () => { toast("success", tm.list.marked(item.key)); });
      setPaying(false);
      if (ok) setConfirmPaid(false);
    };
    return (
      <div className="flex min-h-full flex-col">
        <div className="sticky top-0 z-10 flex items-center gap-1 border-b border-zinc-200 bg-white px-2 pt-[max(0.25rem,env(safe-area-inset-top))] pb-1 dark:border-zinc-800 dark:bg-zinc-900">
          <CloseButton onClose={onClose} />
          <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 text-sm text-zinc-600 tabular-nums dark:text-zinc-300">
            <span className="font-medium whitespace-nowrap">{item.key}</span>
            {nav && nav.total > 1 && <span className="text-xs whitespace-nowrap">{nav.index} / {nav.total}</span>}
            {item.passive && <PassiveBadge title={item.passive_at ? `${tps.since(formatDateTime(item.passive_at))}. ${tps.badgeTitle}` : undefined} />}
          </span>
          {nav && nav.total > 1 && (
            <span className="flex shrink-0" role="group" aria-label={tlg.listNav}>
              <Button variant="ghost" className="min-w-11 justify-center px-2" disabled={nav.prev === null} aria-label={tlg.prevItem} onClick={() => { if (nav.prev !== null) nav.go(nav.prev); }}><Icon name="up" /></Button>
              <Button variant="ghost" className="min-w-11 justify-center px-2" disabled={nav.next === null} aria-label={tlg.nextItem} onClick={() => { if (nav.next !== null) nav.go(nav.next); }}><Icon name="down" /></Button>
            </span>
          )}
          <Popover plain align="right" summaryLabel={tm.moreActions} label={<Icon name="more" />}>
            <div className="flex flex-col items-stretch gap-1 [&>button]:justify-start">
              <WatchControl ws={ws} project={project} n={item.number} isAdmin={isAdmin} stacked />
              {canEdit && <Button variant="ghost" onClick={() => { setPassiveOpen(true); }}>{item.passive ? tps.makeActive : tps.makePassive}</Button>}
              {isAdmin && <ItemEvidenceButton ws={ws} project={project} n={item.number} />}
              {restorable && <Button variant="ghost" onClick={() => { setConfirmRestore(true); }}>{t.restoreCancelled}</Button>}
              {revertible && (
                <Button variant="ghost" className="w-full justify-start" onClick={() => { setConfirmRevert(true); }}>
                  {tpm.revertLast}
                </Button>
              )}
              {canEditContent && !strict && (
                <Button variant="dangerGhost" className="w-full justify-start" onClick={() => { setConfirmDelete(true); }}>
                  {t.delete}
                </Button>
              )}
            </div>
          </Popover>
        </div>
        <PeriodTabs ws={ws} project={project} n={item.number} />
        <div className="space-y-3 px-4 pt-3 pb-2">
          {titleBox}
          <div className="flex flex-wrap items-center gap-2 text-sm">
            {level > 0 && <span className={cn("rounded-full px-3 py-1", LATE_CHIP[level as 1 | 2 | 3])}>{tm.list.daysLate(late)}</span>}
            <div className="flex flex-wrap items-center gap-2 [&_select]:w-auto [&_select]:rounded-full [&_select]:pl-3">{statusControl}</div>
          </div>
          {payment && !closed && <PayPanel pay={payment} money={money} />}
          <Arrears ws={ws} project={project} item={item} canEdit={canEdit} money={money} />
          {lockedNote}
          {approvals}
        </div>
        <CardTabs tab={tab} onTab={setPicked} counts={counts} panels={{
          info: (
            <>
              <section aria-label={tlg.details} className="-mt-4 text-sm">
                {boundFields.length > 0 && <div className={phoneRows}>{fieldRows}</div>}
                <dl className={phoneRows}>{plainRows}</dl>
              </section>
              {description}
              {subtasks}
              {request}
              {addMore(collapsed.filter((x) => x === "description" || x === "subtasks"))}
            </>
          ),
          docs: (
            <>
              {documents}
              {attachments}
              {linked}
              {addMore(collapsed.filter((x) => x === "files" || x === "links"))}
            </>
          ),
          comments: (
            <>
              {callable && callOutcome()}
              <Comments ws={ws} project={project} n={item.number} members={members.data ?? []} mentionable={assignable} meId={me.data?.id} canWrite={canEdit} isAdmin={isAdmin} />
            </>
          ),
          activity: tab === "activity" && <ActivityFeed ws={ws} project={project} n={item.number} />,
        }} />
        <ActionBar
          callHref={callHref(item, defs)}
          onCall={() => { if (callable) setCalled(true); }}
          onDocs={issues ? () => {
            setPicked("docs");
            requestAnimationFrame(() => { document.querySelector("[data-card-tabs]")?.scrollIntoView({ block: "start" }); });
          } : undefined}
          onPay={canPay ? () => { setConfirmPaid(true); } : undefined}
        />
        {dialogs}
        <Dialog variant="sheet" open={confirmPaid} onClose={() => { setConfirmPaid(false); }} title={tm.list.confirmTitle}>
          <p className="font-medium [overflow-wrap:anywhere]">{item.title}</p>
          <p className="mt-1 text-sm text-zinc-600 tabular-nums dark:text-zinc-300">{item.key}{payment && ` · ${money(payment.remaining)}`}</p>
          <div className="mt-5 grid grid-cols-2 gap-3">
            <Button className="min-h-12 justify-center" onClick={() => { setConfirmPaid(false); }}>{tm.list.cancel}</Button>
            <Button variant="primary" className="min-h-12 justify-center" disabled={paying} onClick={() => { void markPaid(); }}>{tm.list.confirm}</Button>
          </div>
        </Dialog>
        {/* Waiting when the person comes back from the call. */}
        <Dialog variant="sheet" open={called} onClose={() => { setCalled(false); }} title={tm.card.afterCall}>
          {called && callOutcome(() => { setCalled(false); })}
          <Button className="mt-4 min-h-12 w-full justify-center" onClick={() => { setCalled(false); }}>{tm.card.later}</Button>
        </Dialog>
      </div>
    );
  }

  return (
    <div className="flex flex-col">
      {/* Sticky, so closing never needs scrolling back up on a phone. */}
      {/* Phones: the actions take their own line under the key and close. */}
      {/* The close button has its own slot and the actions wrap, so a narrow
          panel (tablet side panel) never pushes or covers close. */}
      <div className="sticky top-0 z-10 flex items-start justify-between gap-2 border-b border-zinc-200 bg-white px-4 pt-[max(0.5rem,env(safe-area-inset-top))] pb-2 max-sm:flex-wrap max-sm:gap-y-1 md:px-5 md:py-3 dark:border-zinc-800 dark:bg-zinc-900">
        <span className="flex min-w-0 items-center gap-2 self-center text-sm">
          <span className="shrink-0 font-medium text-zinc-500 dark:text-zinc-400 tabular-nums">{item.key}</span>
          <span className="truncate rounded bg-zinc-100 px-1.5 py-0.5 text-xs text-zinc-600 max-sm:hidden dark:bg-zinc-800 dark:text-zinc-300">{item.type.name}</span>
          {item.passive && <PassiveBadge title={item.passive_at ? `${tps.since(formatDateTime(item.passive_at))}. ${tps.badgeTitle}` : undefined} />}
          {nav && nav.total > 1 && (
            <span className="flex shrink-0 items-center gap-0.5" role="group" aria-label={tlg.listNav}>
              <Button variant="ghost" className="px-2" disabled={nav.prev === null} aria-label={tlg.prevItem} title={`${tlg.prevItem} (K)`} onClick={() => { if (nav.prev !== null) nav.go(nav.prev); }}>
                <span aria-hidden>←</span>
              </Button>
              <span className="text-xs text-zinc-500 tabular-nums dark:text-zinc-400">{nav.index} / {nav.total}</span>
              <Button variant="ghost" className="px-2" disabled={nav.next === null} aria-label={tlg.nextItem} title={`${tlg.nextItem} (J)`} onClick={() => { if (nav.next !== null) nav.go(nav.next); }}>
                <span aria-hidden>→</span>
              </Button>
            </span>
          )}
        </span>
        <div className="ml-auto flex min-w-0 flex-wrap items-center justify-end gap-2 max-sm:order-last max-sm:ml-0 max-sm:basis-full max-sm:justify-start">
          <WatchControl ws={ws} project={project} n={item.number} isAdmin={isAdmin} />
          {/* Active / passive (ADR-0131): members and admins, reversible. */}
          {canEdit && (
            <Button onClick={() => { setPassiveOpen(true); }}>{item.passive ? tps.makeActive : tps.makePassive}</Button>
          )}
          {isAdmin && <ItemEvidenceButton ws={ws} project={project} n={item.number} />}
          {restorable && <Button variant="primary" onClick={() => { setConfirmRestore(true); }}>{t.restoreCancelled}</Button>}
          {/* Destructive, so not the most visible button (ADR-0050): in the "…" menu. */}
          {((canEditContent && !strict) || revertible) && (
            <Popover align="right" summaryLabel={tm.moreActions} label={<span aria-hidden>⋯</span>}>
              {revertible && (
                <Button variant="ghost" className="w-full justify-start" onClick={() => { setConfirmRevert(true); }}>
                  {tpm.revertLast}
                </Button>
              )}
              {canEditContent && !strict && (
                <Button variant="dangerGhost" className="w-full justify-start" onClick={() => { setConfirmDelete(true); }}>
                  {t.delete}
                </Button>
              )}
            </Popover>
          )}
        </div>
        <CloseButton onClose={onClose} />
      </div>
      <PeriodTabs ws={ws} project={project} n={item.number} />
      {dialogs}
      {/* Title and workflow span the panel; below, content on the left and
          the properties on the right once the panel is wide enough (a
          container query), properties first in one column on phones (ADR-0035). */}
      <div className="space-y-3 px-4 pt-4 md:px-5">
        {titleBox}
        <WorkflowSteps statuses={workflow} item={item} />
        {/* Above the two columns: first on phones, full width on desktop. */}
        <KeyFacts keys={boundFields.map((b) => b.key)} defs={defs} values={item.fields} members={memberMap} />
        <Arrears ws={ws} project={project} item={item} canEdit={canEdit} money={money} />
      </div>

      <div className="grid grid-cols-[minmax(0,1fr)] gap-5 p-4 md:p-5 @2xl:grid-cols-[minmax(0,1fr)_16.5rem] @2xl:gap-6">
        <aside aria-label={tlg.details} className="space-y-4 rounded-lg bg-zinc-50 p-3 text-sm @2xl:col-start-2 @2xl:row-start-1 @2xl:self-start dark:bg-zinc-950/40">
          <dl className="grid grid-cols-[6.5rem_minmax(0,1fr)] items-center gap-x-3 gap-y-3 @2xl:grid-cols-1 @2xl:gap-y-1 @2xl:[&>dd]:mb-2">
          <dt className="text-zinc-500 dark:text-zinc-400">{t.status}</dt>
          <dd className="flex flex-wrap items-center gap-2">
            {statusControl}
          </dd>

          {plainRows}
          </dl>

          {boundFields.length > 0 && (
            <section className="border-t border-zinc-200 pt-3 dark:border-zinc-800">
              <h3 className="mb-3 text-xs font-semibold text-zinc-500 dark:text-zinc-400">{t.customFields}</h3>
              <div className="grid grid-cols-[6.5rem_minmax(0,1fr)] items-center gap-x-3 gap-y-3 @2xl:grid-cols-1 @2xl:gap-y-1 @2xl:[&>div]:mb-2">
              {fieldRows}
              </div>
            </section>
          )}
        </aside>

        <div className="min-w-0 space-y-5 @2xl:col-start-1 @2xl:row-start-1">
          {lockedNote}

          {/* Ledger records with a phone field: one-click call results (ADR-0050). */}
          {callable && callOutcome()}

          {approvals}

          {description}

          {subtasks}

          {documents}

          {linked}

          {request}

          {attachments}

          {addMore(collapsed)}

          <CollabTabs ws={ws} project={project} n={item.number} canWrite={canEdit} isAdmin={isAdmin} />
        </div>
      </div>
    </div>
  );
}

type Extra = "description" | "subtasks" | "links" | "files";
const EXTRA_LABEL: Record<Extra, string> = { description: tlg.addDescription, subtasks: tlg.addSubtask, links: tlg.addLink, files: tlg.addFile };

function FieldRow({ id, label, link, children }: {
  id: string; label: string; children: React.ReactNode;
  /** Calls the number or opens the address beside its editor (phones). */
  link: { href: string; call: boolean } | null;
}) {
  return (
    <>
      <label htmlFor={id} className="text-zinc-500 dark:text-zinc-400">
        {label}
      </label>
      <div>
        {children}
        {link && (
          <a href={link.href} aria-label={link.call ? `${tm.list.call}: ${label}` : tm.card.open(label)} {...(link.href.startsWith("http") ? { target: "_blank", rel: "noopener noreferrer" } : {})}
            className="grid size-11 shrink-0 place-items-center text-brand-700 dark:text-brand-300">
            <Icon name={link.call ? "phone" : "open"} />
          </a>
        )}
      </div>
    </>
  );
}

const TABS = ["comments", "activity"] as const;

function CollabTabs({ ws, project, n, canWrite, isAdmin }: { ws: string; project: string; n: number; canWrite: boolean; isAdmin: boolean }) {
  const [tab, setTab] = useState<(typeof TABS)[number]>("comments");
  const base = useId();
  const members = useMembers(ws);
  const mentionable = useAssignable(ws, project);
  const me = useMe();
  return (
    <section className="border-t border-zinc-200 pt-4 dark:border-zinc-800">
      <div role="tablist" aria-label={tlg.collab} className="mb-4 flex gap-4 text-sm">
        {TABS.map((x) => (
          <button
            key={x}
            id={`${base}-tab-${x}`}
            type="button"
            role="tab"
            aria-selected={tab === x}
            aria-controls={`${base}-panel`}
            tabIndex={tab === x ? 0 : -1}
            onClick={() => { setTab(x); }}
            onKeyDown={(e) => {
              // Tabs pattern: arrows move between tabs, Home/End to the ends.
              const i = TABS.indexOf(x);
              const next = e.key === "ArrowRight" ? TABS[(i + 1) % TABS.length] : e.key === "ArrowLeft" ? TABS[(i + TABS.length - 1) % TABS.length]
                : e.key === "Home" ? TABS[0] : e.key === "End" ? TABS[TABS.length - 1] : undefined;
              if (!next) return;
              e.preventDefault();
              setTab(next);
              document.getElementById(`${base}-tab-${next}`)?.focus();
            }}
            className={
              "-mb-px border-b-2 pb-1.5 font-medium pointer-coarse:min-h-11 " +
              (tab === x ? "border-brand-600 text-zinc-900 dark:text-zinc-100" : "border-transparent text-zinc-500 dark:text-zinc-400 hover:text-zinc-800 dark:hover:text-zinc-200")
            }
          >
            {x === "comments" ? t.comments : t.activity}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${base}-panel`} aria-labelledby={`${base}-tab-${tab}`}>
        {tab === "comments" ? (
          <Comments ws={ws} project={project} n={n} members={members.data ?? []} mentionable={mentionable} meId={me.data?.id} canWrite={canWrite} isAdmin={isAdmin} />
        ) : (
          <ActivityFeed ws={ws} project={project} n={n} />
        )}
      </div>
    </section>
  );
}
