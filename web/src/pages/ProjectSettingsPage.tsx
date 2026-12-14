import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useParams } from "react-router";

import { api, path } from "../api/client";
import { keys, useItemTypes, useMembers, useProjectMembers, useProjects, useWorkspace } from "../api/hooks";
import { roleAtLeast, type Project, type Workspace } from "../api/types";
import { Layout } from "../components/Layout";
import { ProjectDangerZone } from "../components/Lifecycle";
import { ProjectRulesSettings } from "../components/ProjectRulesSettings";
import { DateReminderSettings } from "../components/DateReminderSettings";
import { SlaSettings } from "../components/SlaSettings";
import { ProjectApprovers } from "../components/ProjectApprovers";
import { RelatedProjectsSettings } from "../components/RelatedProjectsSettings";
import { useToast } from "../components/toast-context";
import { Avatar, Button, EmptyState, ErrorState, FieldError, Input, Label, Select, Spinner } from "../components/ui";
import { t } from "../i18n";
import { ta } from "../i18n-admin";
import { tf } from "../i18n-forms";
import { tp } from "../i18n-project";
import { useConfirm } from "../components/confirm-context";
import { errorText } from "../lib/errors";

export function ProjectSettingsPage() {
  const { ws = "", project = "" } = useParams();
  const workspace = useWorkspace(ws);
  const projects = useProjects(ws);
  const p = projects.data?.find((x) => x.key === project);
  const projectUrl = `/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(project)}`;

  let body;
  if (workspace.isPending || projects.isPending) body = <Spinner />;
  else if (workspace.isError) body = <ErrorState error={workspace.error} />;
  else if (!p) body = <EmptyState>{t.notFound}</EmptyState>;
  else if (!roleAtLeast(workspace.data.role, "admin")) body = <EmptyState>{tp.adminOnly}</EmptyState>;
  else body = <Settings key={p.id} ws={ws} project={p} role={workspace.data.role} />;

  return (
    <Layout
      crumbs={[
        { label: t.workspaces, to: "/" },
        { label: workspace.data?.name ?? ws, to: `/w/${encodeURIComponent(ws)}` },
        { label: p?.name ?? project, to: projectUrl, switcher: { ws, project, suffix: "/settings" } },
        { label: tp.settings },
      ]}
    >
      <div className="h-full overflow-y-auto">
        <div className="mx-auto max-w-3xl space-y-6 p-4 md:p-6">
          <h1 className="text-lg font-semibold">{tp.settings}</h1>
          {body}
        </div>
      </div>
    </Layout>
  );
}

function Settings({ ws, project, role }: { ws: string; project: Project; role: Workspace["role"] }) {
  const confirm = useConfirm();
  const qc = useQueryClient();
  const toast = useToast();
  const [name, setName] = useState(project.name);
  const [visibility, setVisibility] = useState(project.visibility);
  // The type new items get (ADR-0087): "" is automatic (the most common one).
  const types = useItemTypes(ws);
  const [defaultType, setDefaultType] = useState(project.default_type_id ?? "");
  const [strict, setStrict] = useState(project.strict_cancel ?? false);
  const update = useMutation({
    mutationFn: (body: { name: string; visibility: Project["visibility"]; default_type_id?: string | null; strict_cancel?: boolean }) =>
      api<Project>("PATCH", path`/workspaces/${ws}/projects/${project.key}`, body),
    onSuccess: () => {
      toast("success", ta.saved);
      void qc.invalidateQueries({ queryKey: keys.projects(ws) });
    },
  });

  // Sent only when changed, so an archived default never blocks a rename.
  const body = () => ({
    name, visibility,
    ...(defaultType === (project.default_type_id ?? "") ? {} : { default_type_id: defaultType || null }),
    ...(strict === (project.strict_cancel ?? false) ? {} : { strict_cancel: strict }),
  });

  return (
    <>
      <form
        className="space-y-4 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800"
        onSubmit={(e) => {
          e.preventDefault();
          if (visibility === "private" && project.visibility !== "private") {
            void confirm({ title: t.areYouSure, body: tp.makePrivateConfirm, action: t.proceed }).then((ok) => { if (ok) update.mutate(body()); });
            return;
          }
          update.mutate(body());
        }}
      >
        <div>
          <Label htmlFor="ps-name">{t.name}</Label>
          <Input id="ps-name" required maxLength={200} value={name} onChange={(e) => { setName(e.target.value); }} />
        </div>
        <div>
          <Label htmlFor="ps-visibility">{tp.visibility}</Label>
          <Select id="ps-visibility" value={visibility} onChange={(e) => { setVisibility(e.target.value === "private" ? "private" : "workspace"); }}>
            <option value="workspace">{tp.visibilityOptions.workspace}</option>
            <option value="private">🔒 {tp.visibilityOptions.private}</option>
          </Select>
        </div>
        <div>
          <Label htmlFor="ps-default-type">{tp.defaultType}</Label>
          <Select id="ps-default-type" value={defaultType} onChange={(e) => { setDefaultType(e.target.value); }}>
            <option value="">{tp.defaultTypeAuto}</option>
            {(types.data ?? []).map((ty) => <option key={ty.id} value={ty.id}>{ty.name}</option>)}
          </Select>
        </div>
        <div className="flex items-start gap-2">
          <input id="ps-strict" type="checkbox" className="mt-1" checked={strict} onChange={(e) => { setStrict(e.target.checked); }}
            aria-describedby="ps-strict-help" />
          <div>
            <Label htmlFor="ps-strict">{tp.strictCancel}</Label>
            <p id="ps-strict-help" className="text-xs text-zinc-500 dark:text-zinc-400">{tp.strictCancelHelp}</p>
          </div>
        </div>
        {visibility === "private" && (
          <p role="note" className="rounded-md bg-amber-50 p-3 text-xs text-amber-900 ring-1 ring-amber-200 dark:bg-amber-950 dark:text-amber-200 dark:ring-amber-900">
            {tp.webhookWarning}
          </p>
        )}
        <FieldError error={update.error} />
        <Button type="submit" variant="primary" disabled={update.isPending}>{t.save}</Button>
      </form>
      {project.visibility === "private" && <Members ws={ws} project={project} />}
      <ProjectApprovers ws={ws} project={project.key} canEdit={roleAtLeast(role, "admin")} />
      <SlaSettings ws={ws} project={project.key} />
      <DateReminderSettings ws={ws} project={project.key} />
      <ProjectRulesSettings ws={ws} project={project.key} />
      <RelatedProjectsSettings ws={ws} project={project.key} />
      <section aria-labelledby="ps-forms" className="space-y-2 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
        <h2 id="ps-forms" className="text-sm font-semibold">{tf.section}</h2>
        <p className="text-xs text-zinc-500 dark:text-zinc-400">{tf.sectionHint}</p>
        <Link to={`/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(project.key)}/forms`} className="inline-flex rounded-md px-3 py-1.5 text-sm font-medium ring-1 ring-zinc-300 hover:bg-zinc-50 pointer-coarse:min-h-11 dark:ring-zinc-700 dark:hover:bg-zinc-800">
          {tf.manage}
        </Link>
      </section>
      {project.archived_at !== undefined && <ProjectDangerZone ws={ws} project={project} role={role} />}
    </>
  );
}

function Members({ ws, project }: { ws: string; project: Project }) {
  const qc = useQueryClient();
  const toast = useToast();
  const all = useMembers(ws);
  const members = useProjectMembers(ws, project.key);
  const [pick, setPick] = useState("");
  const refresh = () => qc.invalidateQueries({ queryKey: ["ws", ws, "p", project.key, "members"] });
  const add = useMutation({
    mutationFn: (userID: string) => api<undefined>("PUT", path`/workspaces/${ws}/projects/${project.key}/members/${userID}`),
    onSuccess: () => { setPick(""); void refresh(); },
    onError: (e) => { toast("error", errorText(e)); },
  });
  const remove = useMutation({
    mutationFn: (userID: string) => api<undefined>("DELETE", path`/workspaces/${ws}/projects/${project.key}/members/${userID}`),
    onSuccess: () => void refresh(),
    onError: (e) => { toast("error", errorText(e)); },
  });

  if (members.isPending || all.isPending) return <Spinner />;
  if (members.isError) return <ErrorState error={members.error} />;
  const inProject = new Set(members.data.map((m) => m.user_id));
  // Admins see private projects anyway; offer the others.
  const candidates = (all.data ?? []).filter((m) => !inProject.has(m.user_id) && !roleAtLeast(m.role, "admin"));

  return (
    <section aria-label={tp.members} className="space-y-3 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <h2 className="text-sm font-semibold">{tp.members}</h2>
      <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.membersHint}</p>
      {members.data.length === 0 ? (
        <p className="text-sm text-zinc-500 dark:text-zinc-400">{tp.noMembers}</p>
      ) : (
        <ul className="divide-y divide-zinc-100 dark:divide-zinc-800">
          {members.data.map((m) => (
            <li key={m.user_id} className="flex items-center gap-3 py-2 text-sm">
              <Avatar name={m.display_name} />
              <span className="min-w-0 flex-1">
                {m.display_name} <span className="text-xs text-zinc-500 dark:text-zinc-400">{m.email} · {ta.roles[m.role]}</span>
              </span>
              <Button variant="ghost" className="text-red-600" onClick={() => { remove.mutate(m.user_id); }} aria-label={`${tp.remove}: ${m.display_name}`}>
                {tp.remove}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {candidates.length > 0 && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (pick) add.mutate(pick);
          }}
        >
          <Select aria-label={tp.addMember} value={pick} onChange={(e) => { setPick(e.target.value); }} className="w-64">
            <option value="">—</option>
            {candidates.map((m) => <option key={m.user_id} value={m.user_id}>{m.display_name} ({ta.roles[m.role]})</option>)}
          </Select>
          <Button type="submit" disabled={!pick || add.isPending}>{tp.addMember}</Button>
        </form>
      )}
    </section>
  );
}
