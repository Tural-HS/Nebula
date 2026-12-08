import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import type { ApproverRole } from "../api/admin";
import { api, path } from "../api/client";
import { useAssignable, useMembers } from "../api/hooks";
import type { Member } from "../api/types";
import { ta } from "../i18n-admin";
import { tp } from "../i18n-project";
import { APPROVER_ROLES } from "../lib/approvals";
import { useToast } from "./toast-context";
import { Button, ErrorState, FieldError, Spinner } from "./ui";


interface ApproverSet {
  approver_roles: ApproverRole[];
  approver_user_ids: string[];
}

export interface ProjectApproverRule {
  workflow_id: string;
  workflow_name: string;
  status_id: string;
  status_name: string;
  min_approvals: number;
  workflow: ApproverSet;
  project: ApproverSet | null;
  /** The project uses this workflow or has its own approvers; others are collapsed. */
  in_use: boolean;
}

const queryKey = (ws: string, project: string) => ["ws", ws, "p", project, "approvers"] as const;

/** Project settings: who approves in this project (ADR-0091). Admins edit; others read. */
export function ProjectApprovers({ ws, project, canEdit }: { ws: string; project: string; canEdit: boolean }) {
  const rules = useQuery({
    queryKey: queryKey(ws, project),
    queryFn: async () => (await api<{ approvers: ProjectApproverRule[] }>("GET", path`/workspaces/${ws}/projects/${project}/approvers`)).approvers,
  });
  const members = useMembers(ws);
  const assignable = useAssignable(ws, project).filter((m) => m.role !== "guest");
  const names = new Map((members.data ?? []).map((m) => [m.user_id, m.display_name]));

  let body;
  if (rules.isPending) body = <Spinner />;
  else if (rules.isError) body = <ErrorState error={rules.error} onRetry={() => void rules.refetch()} />;
  else if (rules.data.length === 0) body = <p className="text-sm text-zinc-500 dark:text-zinc-400">{tp.approversEmpty}</p>;
  else {
    const list = (rs: ProjectApproverRule[]) => (
      <ul className="space-y-3">
        {rs.map((r) => (
          <li key={r.status_id} className="rounded-lg p-3 ring-1 ring-zinc-200 dark:ring-zinc-800">
            <RuleEditor
              key={JSON.stringify(r.project)}
              ws={ws}
              project={project}
              rule={r}
              people={assignable}
              names={names}
              canEdit={canEdit}
            />
          </li>
        ))}
      </ul>
    );
    const used = rules.data.filter((r) => r.in_use);
    const other = rules.data.filter((r) => !r.in_use);
    body = (
      <>
        {used.length > 0 ? list(used) : <p className="text-sm text-zinc-500 dark:text-zinc-400">{tp.approversNoneUsed}</p>}
        {other.length > 0 && (
          <details className="group">
            <summary className="cursor-pointer text-sm text-zinc-600 select-none dark:text-zinc-400">
              {tp.approversOther(other.length)}
            </summary>
            <div className="mt-3">{list(other)}</div>
          </details>
        )}
      </>
    );
  }
  return (
    <section aria-labelledby="ps-approvers" className="space-y-3 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <h2 id="ps-approvers" className="text-sm font-semibold">{tp.approversTitle}</h2>
      <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.approversIntro}</p>
      {body}
    </section>
  );
}

function describe(set: ApproverSet, names: Map<string, string>): string {
  const parts = [
    ...set.approver_user_ids.map((id) => names.get(id) ?? "?"),
    ...set.approver_roles.map((r) => ta.roles[r]),
  ];
  return parts.length > 0 ? parts.join(", ") : tp.approversNobody;
}

function RuleEditor({ ws, project, rule, people, names, canEdit }: {
  ws: string; project: string; rule: ProjectApproverRule; people: Member[]; names: Map<string, string>; canEdit: boolean;
}) {
  const qc = useQueryClient();
  const toast = useToast();
  const current = rule.project ?? rule.workflow;
  const [users, setUsers] = useState<string[]>(rule.project?.approver_user_ids ?? []);
  const [roles, setRoles] = useState<ApproverRole[]>(rule.project?.approver_roles ?? []);
  const url = path`/workspaces/${ws}/projects/${project}/approvers/${rule.status_id}`;
  const refresh = () => qc.invalidateQueries({ queryKey: queryKey(ws, project) });
  const save = useMutation({
    mutationFn: (body: ApproverSet) => api<ProjectApproverRule>("PUT", url, body),
    onSuccess: () => { toast("success", tp.approversSaved); void refresh(); },
  });
  const clear = useMutation({
    mutationFn: () => api<undefined>("DELETE", url),
    onSuccess: () => { toast("success", tp.approversCleared); void refresh(); },
  });
  const dirty = JSON.stringify([...users].sort()) !== JSON.stringify([...(rule.project?.approver_user_ids ?? [])].sort()) ||
    JSON.stringify([...roles].sort()) !== JSON.stringify([...(rule.project?.approver_roles ?? [])].sort());
  const toggle = <T,>(list: T[], v: T) => (list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
  const idBase = `appr-${rule.status_id}`;

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <p className="text-sm font-medium">{rule.workflow_name} → {rule.status_name}</p>
        <span className="text-xs text-zinc-500 dark:text-zinc-400">{tp.approversMin(rule.min_approvals)}</span>
      </div>
      <p className="text-xs">
        <span className="text-zinc-500 dark:text-zinc-400">{rule.project ? tp.approversThisProject : tp.approversFromWorkflow}: </span>
        <span data-testid="approvers-current">{describe(current, names)}</span>
      </p>
      {canEdit && (
        <form
          className="space-y-2"
          onSubmit={(e) => { e.preventDefault(); save.mutate({ approver_user_ids: users, approver_roles: roles }); }}
        >
          <fieldset>
            <legend className="text-xs font-medium text-zinc-500 dark:text-zinc-400">{tp.approversPeople}</legend>
            <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
              {people.map((m) => (
                <label key={m.user_id} htmlFor={`${idBase}-u-${m.user_id}`} className="flex items-center gap-2 text-sm">
                  <input id={`${idBase}-u-${m.user_id}`} type="checkbox" className="size-4 accent-brand-600"
                    checked={users.includes(m.user_id)} onChange={() => { setUsers(toggle(users, m.user_id)); }} />
                  {m.display_name}
                </label>
              ))}
            </div>
          </fieldset>
          <fieldset>
            <legend className="text-xs font-medium text-zinc-500 dark:text-zinc-400">{tp.approversRoles}</legend>
            <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
              {APPROVER_ROLES.map((r) => (
                <label key={r} htmlFor={`${idBase}-r-${r}`} className="flex items-center gap-2 text-sm">
                  <input id={`${idBase}-r-${r}`} type="checkbox" className="size-4 accent-brand-600"
                    checked={roles.includes(r)} onChange={() => { setRoles(toggle(roles, r)); }} />
                  {ta.roles[r]}
                </label>
              ))}
            </div>
          </fieldset>
          <FieldError error={save.error ?? clear.error} />
          <div className="flex flex-wrap gap-2">
            <Button type="submit" variant="primary" disabled={!dirty || save.isPending || (users.length === 0 && roles.length === 0)}>
              {tp.approversSave}
            </Button>
            {rule.project && (
              <Button type="button" disabled={clear.isPending} onClick={() => { clear.mutate(); }}>{tp.approversReset}</Button>
            )}
          </div>
        </form>
      )}
    </div>
  );
}
