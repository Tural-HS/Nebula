import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { api, path } from "../../api/client";

import { useAdminApi } from "../../api/admin";
import { useProjects, useWorkspace } from "../../api/hooks";
import type { Workspace } from "../../api/types";
import { Button, Input, Select, Spinner } from "../../components/ui";
import { t } from "../../i18n";
import { ta } from "../../i18n-admin";
import { tth } from "../../i18n-theme";
import { ACCENT_SCALES, ACCENTS, DEFAULT_ACCENT, isAccent, type Accent } from "../../lib/accent";
import { cn } from "../../lib/cn";
import { WorkspaceDangerZone } from "../../components/Lifecycle";
import { Card, SettingsLayout } from "./SettingsLayout";
import { useFeedback } from "./useErrorToast";

/** IANA zones known to this browser; the server validates again. */
function timeZones(current: string): string[] {
  let zones: string[] = [];
  try {
    zones = Intl.supportedValuesOf("timeZone");
  } catch {
    // very old browser: offer the current zone and UTC only
  }
  return [...new Set(["UTC", current, ...zones])];
}

export function GeneralPage() {
  return <SettingsLayout title={ta.nav.general}>{(ws) => <General ws={ws} />}</SettingsLayout>;
}

function General({ ws }: { ws: string }) {
  const workspace = useWorkspace(ws);
  if (!workspace.data) return <Spinner />;
  return (
    <div className="space-y-4">
      <GeneralForm key={workspace.data.id} ws={ws} workspace={workspace.data} />
      {/* Hidden if the API predates accents (ADR-0035, migration 00028). */}
      {workspace.data.accent !== undefined && <AccentPicker ws={ws} accent={workspace.data.accent} />}
      {/* Hidden if the API predates home links (ADR-0053, migration 00039). */}
      {workspace.data.home_projects !== undefined && (
        <HomeLinksPicker key={workspace.data.home_projects.join()} ws={ws} saved={workspace.data.home_projects} />
      )}
      <NotifyEmailCard ws={ws} />
      {/* Hidden if the API predates archiving (ADR-0039, migration 00031). */}
      {workspace.data.archived_at !== undefined && <WorkspaceDangerZone ws={ws} workspace={workspace.data} />}
    </div>
  );
}

/** One address for all notification mail (ADR-0078); invitations excepted. */
function NotifyEmailCard({ ws }: { ws: string }) {
  const qc = useQueryClient();
  const fb = useFeedback();
  const key = ["ws", ws, "notify-email"];
  const current = useQuery({ queryKey: key, queryFn: () => api<{ notify_email: string | null }>("GET", path`/workspaces/${ws}/notify-email`) });
  const save = useMutation({
    mutationFn: (v: string | null) => api<{ notify_email: string | null }>("PUT", path`/workspaces/${ws}/notify-email`, { notify_email: v }),
    onSuccess: (d) => { qc.setQueryData(key, d); },
  });
  if (!current.data) return null; // older API or not an admin
  return <NotifyEmailForm key={current.data.notify_email ?? ""} saved={current.data.notify_email} pending={save.isPending}
    onSave={(v) => { save.mutate(v, { onSuccess: fb.ok(), onError: fb.fail }); }} />;
}

function NotifyEmailForm({ saved, pending, onSave }: { saved: string | null; pending: boolean; onSave: (v: string | null) => void }) {
  const [value, setValue] = useState(saved ?? "");
  return (
    <Card>
      <form className="space-y-2" onSubmit={(e) => { e.preventDefault(); onSave(value.trim() || null); }}>
        <label className="block text-sm">
          <span className="mb-1 block font-medium">{ta.general.notifyEmail}</span>
          <Input type="email" value={value} maxLength={254} className="w-72" placeholder="team@example.com" onChange={(e) => { setValue(e.target.value); }} />
          <span className="mt-1 block text-xs text-zinc-500 dark:text-zinc-400">{ta.general.notifyEmailHint}</span>
        </label>
        <Button type="submit" variant="primary" disabled={pending || value.trim() === (saved ?? "")}>{t.save}</Button>
      </form>
    </Card>
  );
}

/** Curated, contrast-checked accents (lib/accent.ts); saved on pick. */
function AccentPicker({ ws, accent }: { ws: string; accent: string | null }) {
  const adm = useAdminApi(ws);
  const fb = useFeedback();
  const current: Accent = isAccent(accent) ? accent : DEFAULT_ACCENT;
  return (
    <Card>
      <fieldset disabled={adm.updateWorkspace.isPending}>
        <legend className="text-sm font-medium">{tth.accent}</legend>
        <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{tth.accentHint}</p>
        <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-4">
          {ACCENTS.map((a) => (
            <label
              key={a}
              className={cn(
                "flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-sm ring-1 ring-zinc-200 has-[:checked]:ring-2 has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-brand-500 pointer-coarse:min-h-11 dark:ring-zinc-700",
                a === current && "ring-zinc-900 dark:ring-zinc-100",
              )}
            >
              <input
                type="radio"
                name="accent"
                value={a}
                checked={a === current}
                className="sr-only"
                onChange={() => {
                  adm.updateWorkspace.mutate({ accent: a === DEFAULT_ACCENT ? null : a }, { onSuccess: fb.ok(tth.accentSaved), onError: fb.fail });
                }}
              />
              <span aria-hidden className="flex shrink-0 overflow-hidden rounded-full ring-1 ring-black/10">
                <span className="size-4" style={{ background: ACCENT_SCALES[a][600] }} />
                <span className="size-4" style={{ background: ACCENT_SCALES[a][300] }} />
              </span>
              <span className="min-w-0 truncate">{tth.accents[a]}</span>
            </label>
          ))}
        </div>
      </fieldset>
    </Card>
  );
}

const MAX_HOME_LINKS = 8;

/** Projects shown as links on every member's home page, in order (ADR-0053). */
function HomeLinksPicker({ ws, saved }: { ws: string; saved: string[] }) {
  const adm = useAdminApi(ws);
  const fb = useFeedback();
  const projects = useProjects(ws);
  const [picked, setPicked] = useState(saved);
  const active = (projects.data ?? []).filter((p) => !p.archived_at);
  const byId = new Map(active.map((p) => [p.id, p]));
  // A link to a project archived or deleted since is dropped on the next save.
  const order = picked.filter((id) => byId.has(id));
  const rest = active.filter((p) => !order.includes(p.id));
  const move = (i: number, d: -1 | 1) => {
    const next = [...order];
    const [x] = next.splice(i, 1);
    if (x !== undefined) next.splice(i + d, 0, x);
    setPicked(next);
  };
  const changed = order.join() !== saved.join();
  const full = order.length >= MAX_HOME_LINKS;
  return (
    <Card>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          adm.updateWorkspace.mutate({ home_projects: order }, { onSuccess: fb.ok(ta.general.homeLinksSaved), onError: fb.fail });
        }}
      >
        <fieldset disabled={adm.updateWorkspace.isPending} className="max-w-lg">
          <legend className="text-sm font-medium">{ta.general.homeLinks}</legend>
          <p className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">{ta.general.homeLinksHint}</p>
          {projects.isPending ? <Spinner /> : (
            <ul className="mt-3 space-y-1">
              {order.map((id, i) => {
                const p = byId.get(id);
                if (!p) return null;
                return (
                  <li key={id} className="flex items-center gap-2 rounded-md bg-brand-50 px-2 py-1 dark:bg-zinc-800">
                    <label className="flex min-w-0 flex-1 items-center gap-2 text-sm pointer-coarse:min-h-11">
                      <input type="checkbox" className="size-4 accent-brand-600" checked onChange={() => { setPicked(order.filter((x) => x !== id)); }} />
                      <span className="min-w-0 truncate">{p.name}</span>
                      <span className="text-xs text-zinc-500 dark:text-zinc-400">{p.key}</span>
                    </label>
                    <Button variant="ghost" aria-label={`${p.name}: ${ta.general.moveUp}`} disabled={i === 0} onClick={() => { move(i, -1); }}>↑</Button>
                    <Button variant="ghost" aria-label={`${p.name}: ${ta.general.moveDown}`} disabled={i === order.length - 1} onClick={() => { move(i, 1); }}>↓</Button>
                  </li>
                );
              })}
              {rest.map((p) => (
                <li key={p.id} className="px-2 py-1">
                  <label className="flex items-center gap-2 text-sm pointer-coarse:min-h-11">
                    <input type="checkbox" className="size-4 accent-brand-600" checked={false} disabled={full} onChange={() => { setPicked([...order, p.id]); }} />
                    <span className="min-w-0 truncate">{p.name}</span>
                    <span className="text-xs text-zinc-500 dark:text-zinc-400">{p.key}</span>
                  </label>
                </li>
              ))}
            </ul>
          )}
          {full && <p className="mt-2 text-xs text-zinc-500 dark:text-zinc-400" role="status">{ta.general.homeLinksMax}</p>}
          <Button type="submit" variant="primary" className="mt-3" disabled={!changed}>{t.save}</Button>
        </fieldset>
      </form>
    </Card>
  );
}

function GeneralForm({ ws, workspace }: { ws: string; workspace: Workspace }) {
  const adm = useAdminApi(ws);
  const fb = useFeedback();
  const [name, setName] = useState(workspace.name);
  const [timezone, setTimezone] = useState(workspace.timezone);
  // "H:M" or "" (off); half-hour steps, plus a stored minute that is not one (ADR-0059).
  const stored = workspace.overdue_digest_hour === null ? "" : `${String(workspace.overdue_digest_hour)}:${String(workspace.overdue_digest_minute ?? 0)}`;
  const [time, setTime] = useState(stored);
  const [daysOff, setDaysOff] = useState(workspace.overdue_digest_days_off ?? false);
  const [nightHold, setNightHold] = useState(workspace.night_chat_hold ?? false);
  const times = digestTimes(stored);

  return (
    <Card>
      <form
        className="max-w-lg space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          adm.updateWorkspace.mutate(
            time === ""
              ? { name, timezone, overdue_digest_hour: null }
              : { name, timezone, overdue_digest_hour: Number(time.split(":")[0]), overdue_digest_minute: Number(time.split(":")[1]), overdue_digest_days_off: daysOff, night_chat_hold: nightHold },
            { onSuccess: fb.ok(), onError: fb.fail },
          );
        }}
      >
        <label className="block text-sm">
          <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{ta.general.name}</span>
          <Input required maxLength={200} value={name} onChange={(e) => { setName(e.target.value); }} />
        </label>
        <label className="block text-sm">
          <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{ta.general.timezone}</span>
          <Select value={timezone} onChange={(e) => { setTimezone(e.target.value); }}>
            {timeZones(workspace.timezone).map((z) => <option key={z} value={z}>{z}</option>)}
          </Select>
          <span className="mt-1 block text-xs text-zinc-500 dark:text-zinc-400">{ta.general.timezoneHint}</span>
        </label>
        <label className="block text-sm">
          <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{ta.general.digestHour}</span>
          <Select value={time} onChange={(e) => { setTime(e.target.value); }} className="w-40">
            <option value="">{ta.general.digestOff}</option>
            {times.map((v) => <option key={v} value={v}>{clock(v)}</option>)}
          </Select>
          <span className="mt-1 block text-xs text-zinc-500 dark:text-zinc-400">{ta.general.digestHint}</span>
        </label>
        {time !== "" && workspace.overdue_digest_days_off !== undefined && (
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 accent-brand-600" checked={daysOff} onChange={(e) => { setDaysOff(e.target.checked); }} />
            <span>
              {ta.general.digestDaysOff}
              <span className="mt-0.5 block text-xs text-zinc-500 dark:text-zinc-400">{ta.general.digestDaysOffHint}</span>
            </span>
          </label>
        )}
        {time !== "" && workspace.night_chat_hold !== undefined && (
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 accent-brand-600" checked={nightHold} onChange={(e) => { setNightHold(e.target.checked); }} />
            <span>
              {ta.general.nightHold(clock(time))}
              <span className="mt-0.5 block text-xs text-zinc-500 dark:text-zinc-400">{ta.general.nightHoldHint}</span>
            </span>
          </label>
        )}
        <Button type="submit" variant="primary" disabled={adm.updateWorkspace.isPending}>{t.save}</Button>
      </form>
    </Card>
  );
}

/** "9:30" -> "09:30". */
function clock(v: string): string {
  const [h = "0", m = "0"] = v.split(":");
  return `${h.padStart(2, "0")}:${m.padStart(2, "0")}`;
}

/** Every half hour of the day as "H:M", plus the stored value when it is off the grid. */
function digestTimes(stored: string): string[] {
  const out = Array.from({ length: 48 }, (_, i) => `${String(Math.floor(i / 2))}:${i % 2 ? "30" : "0"}`);
  if (stored && !out.includes(stored)) out.push(stored);
  return out.sort((a, b) => clock(a).localeCompare(clock(b)));
}
