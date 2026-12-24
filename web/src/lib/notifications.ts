import type { AppNotification } from "../api/notifications";
import { tai } from "../i18n-approval-inbox";
import { tap } from "../i18n-approvals";
import { tmr } from "../i18n-member-requests";
import { tn } from "../i18n-notifications";
import { tsl } from "../i18n-sla";
import { formatDate } from "./format";

/** The sentence before the item reference, e.g. "Alice sizi qeyd etdi". */
export function notificationLead(n: Pick<AppNotification, "kind" | "actor_name" | "changes">): string {
  const actor = n.actor_name ?? tn.someone;
  switch (n.kind) {
    case "mention":
      return tn.mention(actor);
    case "assigned":
      return n.actor_name ? tn.assignedBy(n.actor_name) : tn.assigned;
    case "overdue":
      return tn.overdue;
    case "comment":
      return tn.comment(actor);
    case "approval_requested":
      return tap.notify.requested(actor);
    case "approval_applied":
      return tap.notify.applied;
    case "approval_rejected":
      return tap.notify.rejected(actor);
    case "approval_canceled":
      return tap.notify.canceled(actor);
    case "status_changed":
      return tn.statusChanged(actor);
    case "assignee_changed":
      return tn.assigneeChanged(actor);
    case "due_changed":
      return tn.dueChanged(actor);
    case "link_added":
      return tn.linkAdded(actor);
    case "approval_overdue":
      return tai.notify.overdue;
    case "approval_invalidated":
      return tai.notify.invalidated(actor);
    case "sla_at_risk":
      return tsl.notify.atRisk;
    case "sla_breached":
      return tsl.notify.breached;
    case "anniversary":
      return tn.anniversary;
    case "date_reminder":
      return tn.dateReminder;
    case "document_ready":
      return tn.documentReady;
    case "document_valid":
      return tn.documentValid;
    case "field_changed": {
      const what = (n.changes ?? []).map((c) => `${c.name} ${plainValue(c.from)} → ${plainValue(c.to)}`).join(", ");
      return what ? tn.fieldChanged(actor, what) : tn.fieldChangedPlain(actor);
    }
    case "item_deleted":
      return tn.itemDeleted(actor);
    case "request":
      return tmr.notify.request(actor);
    case "request_replied":
      return tmr.notify.replied(actor);
    case "request_done":
      return tmr.notify.done(actor);
    case "request_accepted":
      return tmr.notifyTrack.accepted(actor);
    case "request_due_proposed":
      return tmr.notifyTrack.dueProposed(actor);
    case "request_proposal_answered":
      return tmr.notifyTrack.proposalAnswered(actor);
    case "request_due_changed":
      return tmr.notifyTrack.dueChanged(actor);
    case "request_waiting":
      return tmr.notifyTrack.waiting(actor);
    case "request_resumed":
      return tmr.notifyTrack.resumed(actor);
    case "request_reopened":
      return tmr.notifyTrack.reopened(actor);
    case "request_confirmed":
      return tmr.notifyTrack.confirmed(actor);
    case "request_due_near":
      return tmr.notifyTrack.dueNear;
    case "request_overdue":
      return tmr.notifyTrack.overdue;
  }
}

const isoDay = /^\d{4}-\d{2}-\d{2}$/;

/** A field's value as people read it; choices already come by label. */
function plainValue(v: unknown): string {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "boolean") return v ? tn.yes : tn.no;
  if (Array.isArray(v)) return v.map(plainValue).join(", ");
  if (typeof v === "string") return isoDay.test(v) ? formatDate(v) : v.length > 60 ? `${v.slice(0, 60)}…` : v;
  return typeof v === "number" ? String(v) : JSON.stringify(v);
}

/** A notification about a member request (ADR-0119), not an item. */
export function isRequestNotification(n: Pick<AppNotification, "request_id">): n is { request_id: string } {
  return typeof n.request_id === "string" && n.request_id !== "";
}

/** Full plain-text message: "Alice sizi qeyd etdi: QA-12 Giriş xətası"; for a request, its text. */
export function notificationText(
  n: Pick<AppNotification, "kind" | "actor_name" | "item_key" | "item_title" | "request_id" | "request_excerpt" | "changes">,
): string {
  if (isRequestNotification(n)) return `${notificationLead(n)}: ${n.request_excerpt ?? ""}`;
  return `${notificationLead(n)}: ${n.item_key} ${n.item_title}`;
}

/** Deep link that opens the item drawer on the project page, or the request. */
export function notificationHref(n: Pick<AppNotification, "workspace_slug" | "project_key" | "item_number" | "request_id"> & Partial<Pick<AppNotification, "kind" | "item_key">>): string {
  if (isRequestNotification(n)) return `/requests/m/${encodeURIComponent(n.request_id)}`;
  // A deleted item has no card: its history says who deleted it and when.
  if (n.kind === "item_deleted") return `/w/${encodeURIComponent(n.workspace_slug)}/settings/changes?item=${encodeURIComponent(n.item_key ?? "")}`;
  return `/w/${encodeURIComponent(n.workspace_slug)}/p/${encodeURIComponent(n.project_key)}?item=${String(n.item_number)}`;
}

/** Badge text: nothing at zero, "99+" above 99 (or when the server capped the count). */
export function badgeText(count: number, capped = false): string | null {
  if (count <= 0) return null;
  return capped || count > 99 ? "99+" : String(count);
}
