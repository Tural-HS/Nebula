import { useState } from "react";
import { Link, useSearchParams } from "react-router";

import { useItemChanges, type ChangeEntry, type ChangesFilter } from "../../api/admin";
import { itemKeyHref } from "../../api/documents";
import { useFields, useMembers, useProjects } from "../../api/hooks";
import type { FieldDefinition } from "../../api/types";
import { Button, EmptyState, ErrorState, Input, Label, Select, Spinner } from "../../components/ui";
import { ta } from "../../i18n-admin";
import { show } from "../../lib/changes";
import { formatDateTime } from "../../lib/format";
import { Card, SettingsLayout } from "./SettingsLayout";

/**
 * /w/:ws/settings/changes — who changed what, when, in every project
 * (ADR-0147), admins only. The filters live in the address, so a filtered
 * view can be bookmarked or sent.
 */
export function ChangesPage() {
  return <SettingsLayout title={ta.changes.title}>{(ws) => <Changes ws={ws} />}</SettingsLayout>;
}

const filterKeys = ["project", "actor", "from", "to", "item", "field"] as const;
const baseKeys = ["status_id", "due_date", "assignee_id", "title", "description", "passive"] as const;

function Changes({ ws }: { ws: string }) {
  const [params, setParams] = useSearchParams();
  const filter = Object.fromEntries(filterKeys.map((k) => [k, params.get(k) ?? ""])) as unknown as ChangesFilter;
  const [item, setItem] = useState(filter.item);
  const [cursors, setCursors] = useState<number[]>([0]);
  const before = cursors.at(-1) ?? 0;
  const q = useItemChanges(ws, filter, before);
  const projects = useProjects(ws).data ?? [];
  const members = useMembers(ws).data ?? [];
  const fields = useFields(ws).data ?? [];
  const byKey = new Map(fields.map((f) => [f.key, f]));

  const set = (k: keyof ChangesFilter, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    setParams(next, { replace: true });
    setCursors([0]);
  };
  const clear = () => {
    setParams(new URLSearchParams(), { replace: true });
    setItem("");
    setCursors([0]);
  };
  const filtered = filterKeys.some((k) => filter[k]);

  return (
    <div className="space-y-3">
      <p className="text-sm text-zinc-500 dark:text-zinc-400">{ta.changes.hint}</p>
      <Card className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <div>
          <Label htmlFor="ch-project">{ta.changes.project}</Label>
          <Select id="ch-project" value={filter.project} onChange={(e) => { set("project", e.target.value); }}>
            <option value="">{ta.changes.all}</option>
            {projects.map((p) => <option key={p.key} value={p.key}>{p.key} · {p.name}</option>)}
          </Select>
        </div>
        <div>
          <Label htmlFor="ch-actor">{ta.changes.who}</Label>
          <Select id="ch-actor" value={filter.actor} onChange={(e) => { set("actor", e.target.value); }}>
            <option value="">{ta.changes.everyone}</option>
            <option value="system">{ta.changes.system}</option>
            {members.map((m) => <option key={m.user_id} value={m.user_id}>{m.display_name}</option>)}
          </Select>
        </div>
        <div>
          <Label htmlFor="ch-field">{ta.changes.field}</Label>
          <Select id="ch-field" value={filter.field} onChange={(e) => { set("field", e.target.value); }}>
            <option value="">{ta.changes.anyField}</option>
            {baseKeys.map((k) => <option key={k} value={k}>{ta.changes.base[k]}</option>)}
            {fields.filter((f) => !f.archived).map((f) => <option key={f.key} value={"fields." + f.key}>{f.name}</option>)}
          </Select>
        </div>
        <div>
          <Label htmlFor="ch-from">{ta.changes.from}</Label>
          <Input id="ch-from" type="date" value={filter.from} max={filter.to || undefined} onChange={(e) => { set("from", e.target.value); }} />
        </div>
        <div>
          <Label htmlFor="ch-to">{ta.changes.to}</Label>
          <Input id="ch-to" type="date" value={filter.to} min={filter.from || undefined} onChange={(e) => { set("to", e.target.value); }} />
        </div>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            set("item", item.trim());
          }}
        >
          <Label htmlFor="ch-item">{ta.changes.item}</Label>
          <div className="flex gap-2">
            <Input id="ch-item" value={item} maxLength={100} placeholder={ta.changes.itemPlaceholder} onChange={(e) => { setItem(e.target.value); }} />
            <Button type="submit">{ta.auditApply}</Button>
          </div>
        </form>
        {filtered && (
          <div className="sm:col-span-2 lg:col-span-3">
            <Button onClick={clear}>{ta.changes.clear}</Button>
          </div>
        )}
      </Card>

      {q.isPending ? (
        <Spinner />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : q.data.changes.length === 0 ? (
        <EmptyState>{ta.changes.none}</EmptyState>
      ) : (
        <Card className="overflow-x-auto p-0">
          <table className="w-full min-w-[48rem] text-left text-sm" data-testid="changes-table">
            <thead className="text-xs text-zinc-500 dark:text-zinc-400">
              <tr className="border-b border-zinc-200 dark:border-zinc-800">
                <th className="px-4 py-2">{ta.changes.cols.time}</th>
                <th className="py-2">{ta.changes.cols.who}</th>
                <th className="py-2">{ta.changes.cols.item}</th>
                <th className="py-2 pr-4">{ta.changes.cols.what}</th>
              </tr>
            </thead>
            <tbody>
              {q.data.changes.map((c) => <Row key={c.id} ws={ws} c={c} byKey={byKey} />)}
            </tbody>
          </table>
        </Card>
      )}
      <div className="flex gap-2">
        <Button disabled={cursors.length <= 1} onClick={() => { setCursors([0]); }}>{ta.newer}</Button>
        <Button
          disabled={!q.data?.next_before}
          onClick={() => {
            const next = q.data?.next_before;
            if (next) setCursors((c) => [...c, next]);
          }}
        >
          {ta.older}
        </Button>
      </div>
    </div>
  );
}

function Row({ ws, c, byKey }: { ws: string; c: ChangeEntry; byKey: Map<string, FieldDefinition> }) {
  const href = itemKeyHref(ws, c.item_key);
  return (
    <tr className="border-b border-zinc-100 align-top dark:border-zinc-800/60">
      <td className="px-4 py-2 text-xs whitespace-nowrap tabular-nums">{formatDateTime(c.occurred_at)}</td>
      <td className="py-2 pr-3 text-xs">
        {c.actor ?? ta.changes.system}
        {c.rule && <div className="text-zinc-500 dark:text-zinc-400">{ta.changes.byRule(c.rule)}</div>}
      </td>
      <td className="py-2 pr-3 text-xs">
        {href ? <Link to={href} className="font-mono text-brand-700 hover:underline dark:text-brand-300">{c.item_key}</Link> : <span className="font-mono">{c.item_key}</span>}
        <div className="max-w-56 truncate text-zinc-500 dark:text-zinc-400" title={c.item_title}>{c.item_title}</div>
      </td>
      <td className="py-2 pr-4 text-xs">
        {c.changes.length === 0 ? (
          <span className="font-medium">{ta.changes.actions[c.action] ?? c.action}</span>
        ) : (
          <ul className="space-y-0.5">
            {c.changes.map((ch) => (
              <li key={ch.key}>
                <span className="font-medium">{fieldName(ch.key, byKey)}:</span>{" "}
                <span className="text-zinc-500 line-through decoration-zinc-400 dark:text-zinc-400">{show(ch, "from", byKey)}</span>
                {" → "}
                <span>{show(ch, "to", byKey)}</span>
              </li>
            ))}
          </ul>
        )}
      </td>
    </tr>
  );
}

function fieldName(key: string, byKey: Map<string, FieldDefinition>): string {
  if (key.startsWith("fields.")) return byKey.get(key.slice(7))?.name ?? key.slice(7);
  return (ta.changes.base as Record<string, string>)[key] ?? key;
}
