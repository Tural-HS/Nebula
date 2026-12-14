import { useState } from "react";

import { useProjects } from "../api/hooks";
import { useRelationSettings, useSaveRelationSettings, type RelationSettings } from "../api/related";
import { tp } from "../i18n-project";
import { t } from "../i18n";
import { Button, ErrorState, FieldError, Select, Spinner } from "./ui";
import { useToast } from "./toast-context";

/**
 * Project settings: which projects the "Related projects" strip links
 * (ADR-0122). The setup links some by itself (shown, read-only); the admin
 * adds others and hides any from this project's strip.
 */
export function RelatedProjectsSettings({ ws, project }: { ws: string; project: string }) {
  const settings = useRelationSettings(ws, project);
  return (
    <section aria-labelledby="ps-related" className="space-y-3 rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800">
      <h2 id="ps-related" className="text-sm font-semibold">{tp.related.label}</h2>
      <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.related.hint}</p>
      {settings.isPending ? <Spinner /> : settings.isError ? <ErrorState error={settings.error} /> : (
        <Editor key={settings.dataUpdatedAt} ws={ws} project={project} initial={settings.data} />
      )}
    </section>
  );
}

function Editor({ ws, project, initial }: { ws: string; project: string; initial: RelationSettings }) {
  const toast = useToast();
  const projects = useProjects(ws);
  const save = useSaveRelationSettings(ws, project);
  const [added, setAdded] = useState(initial.added);
  const [hidden, setHidden] = useState(initial.hidden);
  const names = new Map((projects.data ?? []).map((p) => [p.key, p.name]));
  const label = (k: string) => (names.has(k) ? `${k} — ${names.get(k) ?? ""}` : k);
  const others = (projects.data ?? []).filter((p) => !p.archived_at && p.key !== project).map((p) => p.key).sort();
  const addable = others.filter((k) => !added.includes(k) && !hidden.includes(k) && !initial.auto.includes(k));
  const hideable = others.filter((k) => !added.includes(k) && !hidden.includes(k));
  const dirty = added.join() !== initial.added.join() || hidden.join() !== initial.hidden.join();

  const list = (keys: string[], onRemove: (k: string) => void) => (
    <ul className="flex flex-wrap gap-1.5">
      {keys.map((k) => (
        <li key={k} className="inline-flex items-center gap-1 rounded-full bg-zinc-100 py-0.5 pr-1 pl-2 text-xs dark:bg-zinc-800">
          {label(k)}
          <button type="button" aria-label={`${tp.remove}: ${k}`} onClick={() => { onRemove(k); }}
            className="rounded-full px-1 text-zinc-500 hover:bg-zinc-200 hover:text-zinc-900 pointer-coarse:min-h-8 pointer-coarse:min-w-8 dark:hover:bg-zinc-700 dark:hover:text-zinc-100">
            ×
          </button>
        </li>
      ))}
    </ul>
  );
  const picker = (id: string, text: string, options: string[], onPick: (k: string) => void) => (
    <div className="space-y-1.5">
      <label htmlFor={id} className="text-xs font-medium">{text}</label>
      <Select id={id} value="" className="w-64 max-w-full" onChange={(e) => { if (e.target.value) onPick(e.target.value); }} disabled={options.length === 0}>
        <option value="">—</option>
        {options.map((k) => <option key={k} value={k}>{label(k)}</option>)}
      </Select>
    </div>
  );
  const sorted = (keys: string[]) => [...keys].sort();

  return (
    <form
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ added, hidden }, { onSuccess: () => { toast("success", tp.related.saved); } });
      }}
    >
      <div className="space-y-1.5">
        <p className="text-xs font-medium">{tp.related.auto}</p>
        {initial.auto.length === 0 ? (
          <p className="text-xs text-zinc-500 dark:text-zinc-400">{tp.related.autoNone}</p>
        ) : (
          <ul className="flex flex-wrap gap-1.5">
            {initial.auto.map((k) => <li key={k} className="rounded-full px-2 py-0.5 text-xs ring-1 ring-zinc-200 dark:ring-zinc-700">{label(k)}</li>)}
          </ul>
        )}
      </div>
      {added.length > 0 && list(added, (k) => { setAdded(added.filter((x) => x !== k)); })}
      {picker("ps-related-add", tp.related.add, addable, (k) => { setAdded(sorted([...added, k])); })}
      {hidden.length > 0 && (
        <div className="space-y-1.5">
          <p className="text-xs font-medium">{tp.related.hidden}</p>
          {list(hidden, (k) => { setHidden(hidden.filter((x) => x !== k)); })}
        </div>
      )}
      {picker("ps-related-hide", tp.related.hide, hideable, (k) => { setHidden(sorted([...hidden, k])); })}
      <FieldError error={save.error} />
      <Button type="submit" variant="primary" disabled={!dirty || save.isPending}>{t.save}</Button>
    </form>
  );
}
