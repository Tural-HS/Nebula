import { t } from "../../i18n";
import { useState } from "react";

import { useAbsences } from "../../api/absences";
import { useAdminApi, useInvitations, type AccountErrorCode, type AccountResult, type Invitation } from "../../api/admin";
import { useMe, useMembers, useWorkspace } from "../../api/hooks";
import { roleAtLeast, type Role } from "../../api/types";
import { AbsenceDialog, AbsenceList } from "../../components/Absence";
import { useToast } from "../../components/toast-context";
import { Avatar, Button, ErrorState, Input, Select, Spinner } from "../../components/ui";
import { tab } from "../../i18n-absences";
import { ta } from "../../i18n-admin";
import { absenceOf, canBeAbsent } from "../../lib/absences";
import { formatDate, formatDateTime } from "../../lib/format";
import { Card, SettingsLayout } from "./SettingsLayout";
import { useFeedback } from "./useErrorToast";
import { useConfirm } from "../../components/confirm-context";

const ROLES: Role[] = ["guest", "member", "admin", "owner"];

export function MembersPage() {
  return <SettingsLayout title={ta.nav.members} adminOnly={false}>{(ws) => <Members ws={ws} />}</SettingsLayout>;
}

function Members({ ws }: { ws: string }) {
  const confirm = useConfirm();
  const members = useMembers(ws);
  const me = useMe();
  const workspace = useWorkspace(ws);
  const adm = useAdminApi(ws);
  const fb = useFeedback();
  const myRole = workspace.data?.role;
  const isAdmin = roleAtLeast(myRole, "admin");
  const isOwner = myRole === "owner";
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("member");
  const invitations = useInvitations(ws, isAdmin);
  // ADR-0046: offered only when the server can create Keycloak accounts.
  const canCreateAccounts = invitations.data?.account_provisioning === true;
  const [createAccount, setCreateAccount] = useState(true);
  const toast = useToast();
  const accountFeedback = (a: AccountResult | undefined) => {
    if (!a) toast("success", ta.invited);
    else if (a.status === "email_sent") toast("success", ta.account.sent);
    else if (a.status === "existing") toast("success", ta.account.existing);
    else toast("error", accountErrorText(a.code));
  };
  // ADR-0042: who is away (members and up see it), admins manage it.
  const absences = useAbsences(ws, myRole !== undefined && myRole !== "guest");
  const [recording, setRecording] = useState(false);

  if (members.isPending) return <Spinner />;
  if (members.isError) return <ErrorState error={members.error} />;

  return (
    <div className="space-y-4">
      <p className="text-xs text-zinc-500 dark:text-zinc-400">{ta.roleHelp}</p>
      {isAdmin && (
        <Card>
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              const withAccount = canCreateAccounts && createAccount;
              adm.invite.mutate(
                { email: email.trim(), role, ...(withAccount && { create_account: true }) },
                { onSuccess: (inv) => { setEmail(""); accountFeedback(inv.account); }, onError: fb.fail },
              );
            }}
          >
            <div className="min-w-56 flex-1">
              <label htmlFor="m-email" className="mb-1 block text-xs text-zinc-500 dark:text-zinc-400">{ta.email}</label>
              <Input id="m-email" type="email" required value={email} onChange={(e) => { setEmail(e.target.value); }} />
            </div>
            <Select aria-label="role" value={role} onChange={(e) => { setRole(e.target.value as Role); }} className="w-36">
              {ROLES.filter((r) => isOwner || r !== "owner").map((r) => <option key={r} value={r}>{ta.roles[r]}</option>)}
            </Select>
            <Button type="submit" variant="primary" disabled={adm.invite.isPending}>{ta.invite}</Button>
            <Button
              variant="ghost"
              disabled={adm.addMember.isPending || !email.trim()}
              onClick={() => { adm.addMember.mutate({ email: email.trim(), role }, { onSuccess: () => { setEmail(""); fb.ok()(); }, onError: fb.fail }); }}
            >
              {ta.addDirectly}
            </Button>
          </form>
          {canCreateAccounts && (
            <label className="mt-3 flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                className="mt-0.5 accent-brand-600 pointer-coarse:size-5"
                checked={createAccount}
                onChange={(e) => { setCreateAccount(e.target.checked); }}
              />
              <span>
                {ta.account.create}
                <span className="block text-xs text-zinc-500 dark:text-zinc-400">{ta.account.createHint}</span>
              </span>
            </label>
          )}
          <p className="mt-2 text-xs text-zinc-500 dark:text-zinc-400">{ta.memberHint}</p>
        </Card>
      )}
      {isAdmin && invitations.data && invitations.data.invitations.length > 0 && (
        <Card label={ta.pendingInvites}>
          <h2 className="mb-2 text-sm font-semibold">{ta.pendingInvites}</h2>
          <ul className="divide-y divide-zinc-100 dark:divide-zinc-800">
            {invitations.data.invitations.map((inv) => (
              <li key={inv.id} className="flex flex-wrap items-center gap-3 py-2 text-sm">
                <span className="min-w-0 flex-1 truncate">{inv.email}</span>
                <span className="text-xs text-zinc-500 dark:text-zinc-400">
                  {ta.roles[inv.role]} · {ta.expires} {formatDateTime(inv.expires_at)}
                </span>
                <AccountBadge inv={inv} />
                {canCreateAccounts && (inv.account_status === "email_failed" || inv.account_status === "failed") && (
                  <Button
                    variant="ghost"
                    disabled={adm.retryAccount.isPending}
                    onClick={() => { adm.retryAccount.mutate(inv.id, { onSuccess: (r) => { accountFeedback(r.account); }, onError: fb.fail }); }}
                  >
                    {ta.account.resend}
                  </Button>
                )}
                <Button variant="ghost" onClick={() => { adm.resendInvite.mutate(inv.id, { onSuccess: fb.ok(ta.resent), onError: fb.fail }); }}>
                  {ta.resend}
                </Button>
                <Button
                  variant="ghost"
                  className="text-red-600"
                  onClick={() => { void confirm({ title: t.areYouSure, body: ta.confirmRevoke, action: t.proceed, danger: true }).then((ok) => { if (ok) adm.revokeInvite.mutate(inv.id, { onSuccess: fb.ok(), onError: fb.fail }); }); }}
                >
                  {ta.revoke}
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      )}
      {isAdmin && (
        <Card label={tab.admin.title}>
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0 flex-1">
              <h2 className="text-sm font-semibold">{tab.admin.title}</h2>
              <p className="text-xs text-zinc-500 dark:text-zinc-400">{tab.admin.hint}</p>
            </div>
            <Button onClick={() => { setRecording(true); }}>{tab.admin.set}</Button>
          </div>
          {absences.isError && <ErrorState error={absences.error} onRetry={() => void absences.refetch()} />}
          {absences.data && absences.data.length > 0 && <AbsenceList ws={ws} list={absences.data} showUser />}
          <AbsenceDialog ws={ws} open={recording} onClose={() => { setRecording(false); }} members={members.data.filter(canBeAbsent)} />
        </Card>
      )}
      <Card className="p-0">
        <ul className="divide-y divide-zinc-200 dark:divide-zinc-800">
          {members.data.map((m) => {
            const self = m.user_id === me.data?.id;
            const canChange = isAdmin && (isOwner || m.role !== "owner");
            return (
              <li key={m.user_id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                <Avatar name={m.display_name} size="md" />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{m.display_name}{self && <span className="text-zinc-500 dark:text-zinc-400"> ({ta.you})</span>}</p>
                  <p className="truncate text-xs text-zinc-500 dark:text-zinc-400">{m.email}</p>
                  <AwayLine absence={absenceOf(absences.data, m.user_id)} />
                </div>
                {canChange ? (
                  <Select
                    aria-label={`${m.display_name} role`}
                    value={m.role}
                    className="w-32"
                    onChange={(e) => { adm.setRole.mutate({ id: m.user_id, role: e.target.value as Role }, { onSuccess: fb.ok(), onError: fb.fail }); }}
                  >
                    {ROLES.filter((r) => isOwner || r !== "owner").map((r) => <option key={r} value={r}>{ta.roles[r]}</option>)}
                  </Select>
                ) : (
                  <span className="rounded-full bg-zinc-100 px-2 py-0.5 text-xs dark:bg-zinc-800">{ta.roles[m.role]}</span>
                )}
                {(canChange || self) && (
                  <Button
                    variant="ghost"
                    className="text-red-600"
                    onClick={() => {
                      void confirm({ title: t.areYouSure, body: ta.confirmRemoveMember(m.display_name), action: t.proceed, danger: true }).then((ok) => { if (ok) adm.removeMember.mutate(m.user_id, { onSuccess: fb.ok(), onError: fb.fail }); });
                    }}
                  >
                    {self ? ta.leave : ta.remove}
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      </Card>
    </div>
  );
}

function accountErrorText(code: AccountErrorCode | null | undefined): string {
  return (code && ta.account.errors[code]) || ta.account.errors.idp_error;
}

/** The Keycloak account state of a pending invitation (ADR-0046), with the
 *  recovery hint when the password email did not go out. */
function AccountBadge({ inv }: { inv: Invitation }) {
  const status = inv.account_status;
  if (!status) return null;
  const bad = status === "email_failed" || status === "failed";
  return (
    <span className="basis-full text-xs sm:basis-auto">
      <span
        data-testid="invite-account-status"
        className={bad
          ? "rounded-full bg-amber-100 px-2 py-0.5 text-amber-900 dark:bg-amber-950 dark:text-amber-200"
          : "rounded-full bg-zinc-100 px-2 py-0.5 dark:bg-zinc-800"}
      >
        {ta.account.status[status]}
      </span>
      {bad && <span role="alert" className="mt-1 block text-amber-900 dark:text-amber-200 [overflow-wrap:anywhere]">{accountErrorText(inv.account_error)}</span>}
    </span>
  );
}

/** "Away until 28 Nov" / "Away from 1 Dec" under a member's name (ADR-0042). */
function AwayLine({ absence }: { absence: ReturnType<typeof absenceOf> }) {
  if (!absence) return null;
  return (
    <p data-testid="member-away" className="text-xs text-sky-800 dark:text-sky-200 [overflow-wrap:anywhere]">
      <span aria-hidden>🌴 </span>
      {absence.active ? tab.admin.awayUntil(formatDate(absence.ends_on)) : tab.admin.awayFrom(formatDate(absence.starts_on))}
      {absence.delegate && <> · {tab.panelDelegate(absence.delegate.display_name)}</>}
    </p>
  );
}
