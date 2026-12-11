import { useState, type SyntheticEvent } from "react";

import { ApiError } from "../api/client";
import { useDocumentHolders } from "../api/documents";
import { useAssignable, useCreateItem, useFields, useItemTypes, useMembers } from "../api/hooks";
import type { FieldValue, Item } from "../api/types";
import { FieldEditor } from "../components/FieldEditor";
import { useToast } from "../components/toast-context";
import { Button, Dialog, FieldError, Input, Label, Select } from "../components/ui";
import { t } from "../i18n";
import { tdoc } from "../i18n-documents";

interface HolderDraft { id: number; title: string; values: Record<string, FieldValue> }

export function CreateItemDialog({ ws, project, open, onClose, onCreated, defaultType, withDue = true, parent, heading, titleLabel, fieldKeys }: {
  ws: string; project: string; open: boolean; onClose: () => void; onCreated: (item: Item) => void;
  /** The type a new item starts with: the project's main one (default: task). */
  defaultType?: string | undefined;
  /** Offer a due date (default). A register whose items have none hides it. */
  withDue?: boolean;
  /** A subtask of this item: its type is fixed and every field of the type is
   * asked at once (a driver's details, so its document has them). */
  parent?: number | undefined;
  heading?: string | undefined;
  /** The title field's label (a driver's full name). */
  titleLabel?: string | undefined;
  /** A subtask asks only these fields (and the type's required ones): what
   * its document prints, not a driver's phone (ADR-0101). */
  fieldKeys?: string[] | undefined;
}) {
  return (
    <Dialog open={open} onClose={onClose} title={heading ?? t.newItem}>
      <CreateItemForm ws={ws} project={project} onClose={onClose} onCreated={onCreated} defaultType={defaultType ?? "task"} withDue={withDue && parent === undefined} parent={parent} titleLabel={titleLabel} active={open} fieldKeys={fieldKeys} />
    </Dialog>
  );
}

function CreateItemForm({ ws, project, onClose, onCreated, defaultType, withDue, parent, titleLabel, active, fieldKeys }: {
  ws: string; project: string; onClose: () => void; onCreated: (item: Item) => void; defaultType: string; withDue: boolean;
  parent: number | undefined; titleLabel: string | undefined; fieldKeys: string[] | undefined;
  /** The dialog is open: only then are the project's holder types fetched. */
  active: boolean;
}) {
  const types = useItemTypes(ws);
  const members = useMembers(ws);
  const assignable = useAssignable(ws, project);
  const fields = useFields(ws);
  const create = useCreateItem(ws, project);
  const toast = useToast();
  const [title, setTitle] = useState("");
  const [typeKey, setTypeKey] = useState(defaultType);
  const [assignee, setAssignee] = useState("");
  const [due, setDue] = useState("");
  const [values, setValues] = useState<Record<string, FieldValue>>({});
  // A new lease is asked whether it has additional drivers (ADR-0099): the
  // project's documents have holders. They are created as its sub-items.
  const holderTypes = useDocumentHolders(ws, project, active && parent === undefined);
  const holderTypeKey = holderTypes.data?.[0]?.key;
  const holderType = types.data?.find((x) => x.key === holderTypeKey);
  // Each driver is asked what its documents print and the type's required
  // fields: not a phone no template uses (ADR-0101).
  const holderPrinted = holderTypes.data?.[0]?.form_fields;
  const holderFields = (holderType?.fields ?? []).filter((f) => f.required || holderPrinted === undefined || holderPrinted.includes(f.key));
  const [withHolders, setWithHolders] = useState<boolean | null>(null);
  const [holders, setHolders] = useState<HolderDraft[]>([{ id: 1, title: "", values: {} }]);
  const [answerMissing, setAnswerMissing] = useState(false);
  const createHolder = useCreateItem(ws, project);

  const type = types.data?.find((x) => x.key === typeKey) ?? types.data?.[0];
  const sub = parent !== undefined;
  const defs = new Map((fields.data ?? []).map((f) => [f.key, f]));
  // Auto-numbered fields (ADR-0107) get their value from the server.
  const required = (type?.fields ?? []).filter((f) => defs.get(f.key)?.next_number == null && (f.required || (sub && (fieldKeys === undefined || fieldKeys.includes(f.key)))));

  const asking = !sub && holderType !== undefined;
  const submit = (e: SyntheticEvent) => {
    e.preventDefault();
    if (asking && withHolders === null) {
      setAnswerMissing(true);
      return;
    }
    const fieldValues = Object.fromEntries(Object.entries(values).filter(([k, v]) => v !== null && required.some((r) => r.key === k)));
    create.mutate(
      { title, type: type?.key, assignee_id: assignee || null, due_date: due || null, fields: fieldValues, ...(sub ? { parent } : {}) },
      {
        onSuccess: (item) => {
          toast("success", t.created(item.key));
          const drafts = asking && withHolders ? holders.filter((h) => h.title.trim() !== "") : [];
          void (async () => {
            for (const h of drafts) {
              const hv = Object.fromEntries(Object.entries(h.values).filter(([, v]) => v !== null));
              try {
                await createHolder.mutateAsync({ title: h.title.trim(), type: holderTypeKey, fields: hv, parent: item.number });
              } catch (err) {
                toast("error", tdoc.holdersFailed(err instanceof ApiError ? err.message : String(err)));
                break;
              }
            }
            onCreated(item);
            onClose();
          })();
        },
      },
    );
  };

  return (
    <form onSubmit={submit} className="space-y-4">
      <div>
        <Label htmlFor="new-title">{titleLabel ?? t.title}</Label>
        <Input id="new-title" value={title} onChange={(e) => { setTitle(e.target.value); }} required maxLength={500} autoFocus />
      </div>
      {!sub && <div className="grid grid-cols-2 gap-3">
        <div>
          <Label htmlFor="new-type">{t.type}</Label>
          <Select id="new-type" value={type?.key ?? ""} onChange={(e) => { setTypeKey(e.target.value); setValues({}); }}>
            {types.data?.map((x) => (
              <option key={x.id} value={x.key}>
                {x.name}
              </option>
            ))}
          </Select>
        </div>
        <div>
          <Label htmlFor="new-assignee">{t.assignee}</Label>
          <Select id="new-assignee" value={assignee} onChange={(e) => { setAssignee(e.target.value); }}>
            <option value="">{t.unassigned}</option>
            {assignable.map((m) => (
              <option key={m.user_id} value={m.user_id}>
                {m.display_name}
              </option>
            ))}
          </Select>
        </div>
        {withDue && (
          <div>
            <Label htmlFor="new-due">{t.dueDate}</Label>
            <Input id="new-due" type="date" min="1900-01-01" max="2200-12-31" value={due} onChange={(e) => { setDue(e.target.value); }} />
          </div>
        )}
      </div>}
      {required.map((r) => {
        const def = defs.get(r.key);
        if (!def) return null;
        const id = `new-field-${r.key}`;
        return (
          <div key={r.key}>
            <Label htmlFor={id}>{def.name}{r.required ? " *" : ""}</Label>
            <FieldEditor
              id={id}
              def={def}
              value={values[r.key]}
              members={members.data ?? []}
              onCommit={(v) => { setValues((s) => ({ ...s, [r.key]: v })); }}
            />
          </div>
        );
      })}
      {holderType && !sub && (
        <fieldset className="space-y-3 rounded-md p-3 ring-1 ring-zinc-200 dark:ring-zinc-700">
          <legend className="px-1 text-sm font-medium">{tdoc.askHolders(holderType.name.toLocaleLowerCase("az"))}</legend>
          <div className="flex gap-4" role="radiogroup" aria-invalid={answerMissing || undefined}>
            {([false, true] as const).map((yes) => (
              <label key={String(yes)} className="flex items-center gap-1.5 text-sm">
                <input
                  type="radio"
                  name="with-holders"
                  className="accent-brand-600"
                  checked={withHolders === yes}
                  onChange={() => { setWithHolders(yes); setAnswerMissing(false); }}
                />
                {yes ? tdoc.answerYes : tdoc.answerNo}
              </label>
            ))}
          </div>
          {answerMissing && <p role="alert" className="text-sm text-red-700 dark:text-red-300">{tdoc.answerRequired}</p>}
          {withHolders && holders.map((h, i) => (
            <div key={h.id} className="space-y-2 border-t border-zinc-100 pt-3 dark:border-zinc-800" data-testid="holder-draft">
              <div className="flex items-center gap-2">
                <span className="text-xs font-semibold text-zinc-500 dark:text-zinc-400">{tdoc.holderN(i + 1)}</span>
                {holders.length > 1 && (
                  <Button variant="ghost" className="ml-auto text-red-600" onClick={() => { setHolders((s) => s.filter((x) => x.id !== h.id)); }}>
                    {tdoc.removeHolderForm}
                  </Button>
                )}
              </div>
              <div>
                <Label htmlFor={`holder-${String(h.id)}-title`}>{tdoc.driverName}</Label>
                <Input
                  id={`holder-${String(h.id)}-title`}
                  value={h.title}
                  required
                  maxLength={500}
                  onChange={(e) => { const v = e.target.value; setHolders((s) => s.map((x) => (x.id === h.id ? { ...x, title: v } : x))); }}
                />
              </div>
              {holderFields.map((f) => {
                const def = defs.get(f.key);
                if (!def) return null;
                const id = `holder-${String(h.id)}-${f.key}`;
                return (
                  <div key={f.key}>
                    <Label htmlFor={id}>{def.name}{f.required ? " *" : ""}</Label>
                    <FieldEditor
                      id={id}
                      def={def}
                      value={h.values[f.key]}
                      members={members.data ?? []}
                      onCommit={(v) => { setHolders((s) => s.map((x) => (x.id === h.id ? { ...x, values: { ...x.values, [f.key]: v } } : x))); }}
                    />
                  </div>
                );
              })}
            </div>
          ))}
          {withHolders && (
            <Button onClick={() => { setHolders((s) => [...s, { id: Math.max(...s.map((x) => x.id)) + 1, title: "", values: {} }]); }}>
              {tdoc.addAnother}
            </Button>
          )}
        </fieldset>
      )}
      <FieldError error={create.error} />
      <div className="flex justify-end gap-2">
        <Button onClick={onClose}>{t.cancel}</Button>
        <Button type="submit" variant="primary" disabled={create.isPending || createHolder.isPending}>
          {t.create}
        </Button>
      </div>
    </form>
  );
}
