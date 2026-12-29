import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { api, path } from "../api/client";
import { useFields, useProjectRules, useProjects, type FlagReminder, type ProjectRules, type ReminderRule, type SummaryItem } from "../api/hooks";
import type { FieldDefinition } from "../api/types";
import { tp } from "../i18n-project";
import { tlg } from "../i18n-ledger";
import { DEFAULT_GRACE_DAYS, MAX_GRACE_DAYS, graceOut } from "../lib/grace";
import { DEFAULT_QUEUES, QUEUES } from "../lib/queues";
import { MAX_CARD_FIELDS } from "../lib/phoneCards";
import { DUE_DATE, reminderOut } from "../lib/reminders";
import { useToast } from "./toast-context";
import { Button, ErrorState, FieldError, Input, Select, Spinner } from "./ui";

const MAX_COMPLETE = 5;
const MAX_LATE = 10;
const MAX_SUMMARY = 6;
const MAX_REMINDERS = 5;
const MAX_FLAG_FIELDS = 5; // store.maxFlagFields (ADR-0133)

// Fields a summary entry can total: numbers, money and number formulas.
const summable = (f: FieldDefinition) => f.type === "number" || f.type === "money" || (f.type === "formula" && f.options.formula?.result_type === "number");

/** Project settings: completion fields and overdue-coloured fields (ADR-0061). Admins only. */
export function ProjectRulesSettings({ ws, project }: { ws: string; project: string }) {
  const rules = useProjectRules(ws, project);
  const fields = useFields(ws);
  let body;
  if (rules.isPending || fields.isPending) body = <Spinner />;
  else if (rules.isError) body = <ErrorState error={rules.error} onRetry={() => void rules.refetch()} />;
  else if (fields.isError) body = <ErrorState error={fields.error} onRetry={() => void fields.refetch()} />;
  else {
    const live = fields.data.filter((f) => !f.archived);
    body = <RulesForm key={JSON.stringify(rules.data)} ws={ws} project={project} current={rules.data} fields={live} />;
  }
  return (
    <section aria-labelledby="ps-rules" className="space-y-3 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <h2 id="ps-rules" className="text-sm font-semibold">🔒 {tp.rules.title}</h2>
      {body}
    </section>
  );
}

function Picker({ legend, hint, options, picked, max, onChange }: {
  legend: string; hint: string; options: FieldDefinition[]; picked: string[]; max: number; onChange: (next: string[]) => void;
}) {
  return (
    <fieldset>
      <legend className="text-sm font-medium">{legend} ({picked.length}/{max})</legend>
      <p className="mb-1 text-xs text-zinc-500 dark:text-zinc-400">{hint}</p>
      {options.length === 0 ? (
        <p className="text-sm text-zinc-600 dark:text-zinc-300">{tp.rules.noFields}</p>
      ) : (
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          {options.map((f) => {
            const checked = picked.includes(f.key);
            return (
              <label key={f.key} className="flex items-center gap-1.5 text-sm">
                <input
                  type="checkbox"
                  className="accent-brand-600"
                  checked={checked}
                  disabled={!checked && picked.length >= max}
                  onChange={() => { onChange(checked ? picked.filter((k) => k !== f.key) : [...picked, f.key]); }}
                />
                {f.name}
              </label>
            );
          })}
        </div>
      )}
    </fieldset>
  );
}

function RulesForm({ ws, project, current, fields }: { ws: string; project: string; current: ProjectRules; fields: FieldDefinition[] }) {
  const qc = useQueryClient();
  const toast = useToast();
  const [complete, setComplete] = useState<string[]>(current.complete_fields);
  const [late, setLate] = useState<string[]>(current.late_fields);
  const [card, setCard] = useState<string[]>(current.card_fields ?? []);
  const [summary, setSummary] = useState<SummaryItem[]>(current.summary ?? []);
  // Empty = the default set; shown ticked so the choice starts from what the list shows.
  const [queues, setQueues] = useState<string[]>(current.queues?.length ? current.queues : [...DEFAULT_QUEUES]);
  const queuesChanged = JSON.stringify(queues) !== JSON.stringify(current.queues?.length ? current.queues : [...DEFAULT_QUEUES]);
  const [monthScope, setMonthScope] = useState(current.queue_scope === "month");
  const [reminders, setReminders] = useState<ReminderRule[]>(current.reminders ?? []);
  const [remindProject, setRemindProject] = useState(current.remind_project ?? "");
  const [remindEmail, setRemindEmail] = useState(current.remind_email ?? "");
  const [mailOnly, setMailOnly] = useState(current.mail_only ?? false);
  const [grace, setGrace] = useState(current.grace_days == null ? "" : String(current.grace_days));
  const [flagFields, setFlagFields] = useState<string[]>(current.flag_reminder?.fields ?? []);
  const [flagNotify, setFlagNotify] = useState<FlagReminder["notify"]>(current.flag_reminder?.notify ?? "assignee");
  const flagOut: FlagReminder | null = flagFields.length > 0 ? { fields: flagFields, notify: flagNotify } : null;
  const remindsAnything = reminders.length > 0 || flagOut !== null;
  const graceValue = graceOut(grace);
  const projects = useProjects(ws);
  const dates = fields.filter((f) => f.type === "date");
  const selects = fields.filter((f) => f.type === "select");
  const choicesOf = (key: string | undefined) => (selects.find((f) => f.key === key)?.options.choices ?? []).filter((c) => !c.archived);
  const setReminder = (i: number, patch: Partial<ReminderRule>) => { setReminders(reminders.map((r, j) => (j === i ? { ...r, ...patch } : r))); };
  const remindersOut = reminders.map(reminderOut).filter((r) => r !== null);
  const extraChanged = JSON.stringify(card) !== JSON.stringify(current.card_fields ?? [])
    || monthScope !== (current.queue_scope === "month")
    || JSON.stringify(remindersOut) !== JSON.stringify(current.reminders ?? [])
    || remindProject !== (current.remind_project ?? "")
    || remindEmail.trim() !== (current.remind_email ?? "")
    || mailOnly !== (current.mail_only ?? false)
    || graceValue !== (current.grace_days ?? null)
    || JSON.stringify(flagOut) !== JSON.stringify(current.flag_reminder ?? null);
  const numbers = fields.filter(summable);
  const setRow = (i: number, patch: Partial<SummaryItem>) => { setSummary(summary.map((r, j) => (j === i ? { ...r, ...patch } : r))); };
  const save = useMutation({
    mutationFn: (r: ProjectRules) => api<ProjectRules>("PUT", path`/workspaces/${ws}/projects/${project}/rules`, r),
    onSuccess: (r) => {
      toast("success", tp.rules.saved);
      qc.setQueryData(["ws", ws, "p", project, "rules"], r);
    },
  });
  const same = (a: string[], b: string[]) => a.length === b.length && a.every((k) => b.includes(k));
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({
          // Keep what this form does not edit (the report panel).
          ...current,
          complete_fields: complete, late_fields: late, card_fields: card,
          queue_scope: monthScope ? "month" : "",
          reminders: remindersOut,
          remind_project: remindProject || null,
          remind_email: remindEmail.trim() || null,
          mail_only: mailOnly,
          grace_days: graceValue ?? null,
          flag_reminder: flagOut,
          queues: JSON.stringify(queues) === JSON.stringify([...DEFAULT_QUEUES]) ? [] : queues,
          summary: summary.filter((r) => r.label.trim() && r.field).map((r) => ({ label: r.label.trim(), field: r.field, ...(r.minus ? { minus: r.minus } : {}), ...(r.unit ? { unit: r.unit } : {}) })),
        });
      }}
    >
      <Picker legend={tp.rules.complete} hint={tp.rules.completeHint} options={fields.filter((f) => f.type === "boolean")}
        picked={complete} max={MAX_COMPLETE} onChange={setComplete} />
      <Picker legend={tp.rules.late} hint={tp.rules.lateHint} options={fields} picked={late} max={MAX_LATE} onChange={setLate} />
      <Picker legend={tp.rules.card} hint={tp.rules.cardHint} options={fields} picked={card} max={MAX_CARD_FIELDS} onChange={setCard} />
      <fieldset>
        <legend className="text-sm font-medium">{tp.rules.queues}</legend>
        <p className="mb-1 text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.queuesHint}</p>
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          {QUEUES.map((q) => (
            <label key={q} className="flex items-center gap-1.5 text-sm">
              <input
                type="checkbox"
                className="accent-brand-600"
                checked={queues.includes(q)}
                onChange={(e) => { setQueues(QUEUES.filter((x) => (x === q ? e.target.checked : queues.includes(x)))); }}
              />
              {tlg.queue[q]}
            </label>
          ))}
        </div>
      </fieldset>
      <label className="flex items-start gap-2 text-sm">
        <input type="checkbox" className="mt-0.5 accent-brand-600" checked={monthScope} onChange={(e) => { setMonthScope(e.target.checked); }} />
        <span>
          {tp.rules.monthScope}
          <span className="block text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.monthScopeHint}</span>
        </span>
      </label>
      <label className="block text-sm">
        <span className="font-medium">{tp.rules.grace}</span>
        <span className="block text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.graceHint(DEFAULT_GRACE_DAYS)}</span>
        <Input type="number" inputMode="numeric" min={0} max={MAX_GRACE_DAYS} step={1} className="mt-1 w-24"
          placeholder={String(DEFAULT_GRACE_DAYS)} value={grace} aria-invalid={graceValue === undefined || undefined}
          onChange={(e) => { setGrace(e.target.value); }} />
      </label>
      <Picker legend={tp.rules.flagReminder} hint={tp.rules.flagReminderHint} options={fields.filter((f) => f.type === "boolean")}
        picked={flagFields} max={MAX_FLAG_FIELDS} onChange={setFlagFields} />
      {flagFields.length > 0 && (
        <label className="block text-sm">
          <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{tp.rules.flagNotify}</span>
          <Select value={flagNotify} className="w-64" onChange={(e) => { setFlagNotify(e.target.value === "viewers" ? "viewers" : "assignee"); }}>
            <option value="assignee">{tp.rules.flagNotifyAssignee}</option>
            <option value="viewers">{tp.rules.flagNotifyViewers}</option>
          </Select>
        </label>
      )}
      <fieldset className="space-y-2">
        <legend className="text-sm font-medium">{tp.rules.reminders} ({reminders.length}/{MAX_REMINDERS})</legend>
        <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.remindersHint}</p>
        <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.reminderWorkdaysHint}</p>
        {reminders.map((r, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <Select aria-label={tp.rules.reminderField} value={r.field} className="w-52"
              onChange={(e) => { setReminder(i, e.target.value === DUE_DATE ? { field: DUE_DATE, status_field: undefined, pending: undefined, done: undefined, renew_from: undefined, renew_clear: undefined } : { field: e.target.value }); }}>
              <option value="">—</option>
              {(r.field === DUE_DATE || !reminders.some((x) => x.field === DUE_DATE)) && <option value={DUE_DATE}>{tp.rules.reminderDueDate}</option>}
              {dates.filter((f) => f.key !== DUE_DATE).filter((f) => f.key === r.field || !reminders.some((x) => x.field === f.key)).map((f) => <option key={f.key} value={f.key}>{f.name}</option>)}
            </Select>
            <Input type="number" aria-label={tp.rules.reminderDays} min={1} max={60} value={r.days} className="w-20"
              onChange={(e) => { setReminder(i, { days: Number(e.target.value) }); }} />
            <Select aria-label={tp.rules.reminderUnit} value={r.workdays ? "workdays" : "days"} className="w-40"
              onChange={(e) => { setReminder(i, { workdays: e.target.value === "workdays" || undefined }); }}>
              <option value="days">{tp.rules.reminderDaysBefore}</option>
              <option value="workdays">{tp.rules.reminderWorkdaysBefore}</option>
            </Select>
            {selects.length > 0 && r.field !== DUE_DATE && (
              <Select aria-label={tp.rules.reminderStatus} value={r.status_field ?? ""} className="w-52"
                onChange={(e) => { setReminder(i, { status_field: e.target.value || undefined, pending: undefined, done: undefined }); }}>
                <option value="">{tp.rules.reminderNoStatus}</option>
                {selects.filter((f) => f.key === r.status_field || !reminders.some((x) => x.status_field === f.key)).map((f) => <option key={f.key} value={f.key}>{f.name}</option>)}
              </Select>
            )}
            {r.status_field && (
              <>
                <Select aria-label={tp.rules.reminderPending} value={r.pending ?? ""} className="w-40" onChange={(e) => { setReminder(i, { pending: e.target.value || undefined }); }}>
                  <option value="">{tp.rules.reminderPending}</option>
                  {choicesOf(r.status_field).map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
                </Select>
                <Select aria-label={tp.rules.reminderDone} value={r.done ?? ""} className="w-40" onChange={(e) => { setReminder(i, { done: e.target.value || undefined }); }}>
                  <option value="">{tp.rules.reminderDone}</option>
                  {choicesOf(r.status_field).map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
                </Select>
              </>
            )}
            {r.status_field && (
              <Select aria-label={tp.rules.renewFrom} value={r.renew_from ?? ""} className="w-52"
                onChange={(e) => { setReminder(i, { renew_from: e.target.value || undefined, renew_clear: e.target.value ? r.renew_clear : undefined }); }}>
                <option value="">{tp.rules.renewOff}</option>
                {dates.filter((f) => f.key !== r.field).map((f) => <option key={f.key} value={f.key}>{tp.rules.renewFromOption(f.name)}</option>)}
              </Select>
            )}
            {r.status_field && r.renew_from && (
              <details className="text-sm">
                <summary className="cursor-pointer text-zinc-600 dark:text-zinc-300">{tp.rules.renewClear} ({(r.renew_clear ?? []).length})</summary>
                <div className="mt-1 grid max-h-48 gap-1 overflow-y-auto">
                  {fields.filter((f) => !f.archived && f.key !== r.field && f.key !== r.renew_from && f.key !== r.status_field && f.type !== "formula" && f.next_number == null).map((f) => {
                    const on = (r.renew_clear ?? []).includes(f.key);
                    return (
                      <label key={f.key} className="flex items-center gap-2">
                        <input type="checkbox" checked={on}
                          onChange={() => { setReminder(i, { renew_clear: on ? (r.renew_clear ?? []).filter((k) => k !== f.key) : [...(r.renew_clear ?? []), f.key] }); }} />
                        {f.name}
                      </label>
                    );
                  })}
                </div>
              </details>
            )}
            <Button type="button" aria-label={tp.rules.reminderRemove} onClick={() => { setReminders(reminders.filter((_, j) => j !== i)); }}>✕</Button>
          </div>
        ))}
        {reminders.length < MAX_REMINDERS && (
          <Button type="button" onClick={() => { setReminders([...reminders, { field: "", days: 7 }]); }}>+ {tp.rules.reminderAdd}</Button>
        )}
        {(reminders.length > 0 || flagOut?.notify === "viewers") && (
          <label className="block text-sm">
            <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{tp.rules.remindProject}</span>
            <Select value={remindProject} className="w-64" onChange={(e) => { setRemindProject(e.target.value); }}>
              <option value="">{tp.rules.remindThisProject}</option>
              {(projects.data ?? []).filter((p) => p.key !== project).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </Select>
          </label>
        )}
        {(remindsAnything || mailOnly) && (
          <label className="block text-sm">
            <span className="mb-1 block text-zinc-600 dark:text-zinc-400">{tp.rules.remindEmail}</span>
            <Input type="email" value={remindEmail} maxLength={254} className="w-64" placeholder="team@example.com"
              onChange={(e) => { setRemindEmail(e.target.value); }} />
            <span className="mt-1 block text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.remindEmailHint}</span>
          </label>
        )}
        {(remindsAnything || mailOnly) && (
          <label className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-0.5 accent-brand-600" checked={mailOnly} onChange={(e) => { setMailOnly(e.target.checked); }} />
            <span>
              {tp.rules.mailOnly}
              <span className="block text-xs text-zinc-500 dark:text-zinc-400">
                {mailOnly && !remindEmail.trim() ? tp.rules.mailOnlyNoAddress : tp.rules.mailOnlyHint}
              </span>
            </span>
          </label>
        )}
      </fieldset>
      <fieldset className="space-y-2">
        <legend className="text-sm font-medium">{tp.rules.summary} ({summary.length}/{MAX_SUMMARY})</legend>
        <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.rules.summaryHint}</p>
        {summary.map((r, i) => (
          <div key={i} className="flex flex-wrap items-center gap-2">
            <Input aria-label={tp.rules.summaryLabel} placeholder={tp.rules.summaryLabel} maxLength={60} value={r.label} className="w-56" onChange={(e) => { setRow(i, { label: e.target.value }); }} />
            <Select aria-label={tp.rules.summaryField} value={r.field} className="w-44" onChange={(e) => { setRow(i, { field: e.target.value }); }}>
              <option value="">—</option>
              {numbers.map((f) => <option key={f.key} value={f.key}>{f.name}</option>)}
            </Select>
            <Select aria-label={tp.rules.summaryMinus} value={r.minus ?? ""} className="w-44" onChange={(e) => { setRow(i, { minus: e.target.value }); }}>
              <option value="">{tp.rules.summaryNoMinus}</option>
              {numbers.filter((f) => f.key !== r.field).map((f) => <option key={f.key} value={f.key}>{tp.rules.summaryMinusField(f.name)}</option>)}
            </Select>
            <Input aria-label={tp.rules.summaryUnit} placeholder="₼" maxLength={8} value={r.unit ?? ""} className="w-16" onChange={(e) => { setRow(i, { unit: e.target.value }); }} />
            <Button type="button" aria-label={tp.rules.summaryRemove} onClick={() => { setSummary(summary.filter((_, j) => j !== i)); }}>✕</Button>
          </div>
        ))}
        {summary.length < MAX_SUMMARY && (
          <Button type="button" onClick={() => { setSummary([...summary, { label: "", field: "", unit: "" }]); }}>+ {tp.rules.summaryAdd}</Button>
        )}
      </fieldset>
      <FieldError error={save.error} />
      <Button type="submit" variant="primary" disabled={save.isPending || graceValue === undefined || (same(complete, current.complete_fields) && same(late, current.late_fields) && JSON.stringify(summary) === JSON.stringify(current.summary ?? []) && !queuesChanged && !extraChanged)}>
        {tp.rules.saveLabel}
      </Button>
    </form>
  );
}
