import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import { useTransitions } from "../api/hooks";
import type { FieldDefinition, Item, Status, StatusCategory } from "../api/types";
import { useToast } from "../components/toast-context";
import { usePaymentUndo } from "../components/usePaymentUndo";
import { AddChoice } from "../components/FieldEditor";
import { MoneyEditor } from "../components/MoneyEditor";
import { Button, Dialog, Input, Select, Textarea } from "../components/ui";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tickedTitle } from "../lib/cardChips";
import { overdueOn } from "../lib/calendar";
import { errorText } from "../lib/errors";
import { canAddChoice, draftOf, parseDraft, type InlineEdit, type InlineKind } from "../lib/inline";
import { fieldKey, isFieldColumn } from "../lib/views";

// ---------------------------------------------------------------------------
// Inline cell editing (ADR-0023): click (or Enter on) a cell to edit it in
// place. Enter or leaving the cell saves, Escape cancels. The list shows the
// new value at once and goes back if the server refuses it; the edit carries
// the item's version, so a concurrent change is a 409 as in the item panel.
// ---------------------------------------------------------------------------

export function InlineCell({ item, col, kind, label, edit, fields, href, children }: {
  item: Item;
  col: string;
  kind: InlineKind;
  label: string;
  edit: InlineEdit;
  fields: ReadonlyMap<string, FieldDefinition>;
  /** A link cell (URL, e-mail): the value opens the link, a pencil edits it. */
  href?: string | null | undefined;
  children: ReactNode;
}) {
  const [editing, setEditing] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const toast = useToast();
  const wasEditing = useRef(false);
  const [adding, setAdding] = useState(false); // the single-choice cell's "+ new choice" input
  const pickedNew = useRef(false); // set while the <select> closes on "+ new choice"
  useEffect(() => {
    // Back to the cell after saving or cancelling, so the keyboard stays put.
    if (wasEditing.current && !editing) button.current?.focus();
    wasEditing.current = editing;
  }, [editing]);

  if (kind === "boolean") return <BooleanToggle item={item} col={col} label={label} edit={edit} />;

  if (!editing && href) {
    const web = href.startsWith("http");
    return (
      <span className="group/cell -mx-1 flex h-7 w-[calc(100%+0.5rem)] min-w-0 items-center gap-1 px-1">
        <a
          href={href}
          target={web ? "_blank" : undefined}
          rel={web ? "noopener noreferrer" : undefined}
          title={href}
          className="min-w-0 truncate text-brand-700 underline-offset-2 hover:underline focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:text-brand-300"
        >
          {children}
        </a>
        <button
          ref={button}
          type="button"
          aria-label={tc.edit(label, item.key)}
          title={tc.edit(label, item.key)}
          onClick={() => { setEditing(true); }}
          className="ml-auto shrink-0 rounded px-1 text-zinc-400 opacity-0 group-hover/cell:opacity-100 hover:text-zinc-700 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none pointer-coarse:opacity-100 dark:hover:text-zinc-200"
        >
          <span aria-hidden>✎</span>
        </button>
      </span>
    );
  }

  if (!editing) {
    return (
      <button
        ref={button}
        type="button"
        onClick={() => { setEditing(true); }}
        className="-mx-1 flex h-7 w-[calc(100%+0.5rem)] min-w-0 items-center rounded px-1 text-left hover:ring-1 hover:ring-zinc-300 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:hover:ring-zinc-700"
      >
        {children ?? <span aria-hidden className="text-zinc-300 dark:text-zinc-600">—</span>}
        {/* The visible value stays the start of the name (WCAG 2.5.3), the
            action follows: "In Progress, QA-1: Status dəyiş". */}
        <span className="sr-only">{children ? ", " : ""}{tc.edit(label, item.key)}</span>
      </button>
    );
  }

  const done = () => { setEditing(false); setAdding(false); pickedNew.current = false; };
  const key = isFieldColumn(col) ? fieldKey(col) : "";
  const def = key ? fields.get(key) : undefined;
  const aria = tc.edit(label, item.key);

  switch (kind) {
    case "status": {
      const setStatus = (st: Status) => {
        edit.commit(item, { status_id: st.id }, { ...item, status: st, overdue: overdueOn({ status: st }, item.due_date, edit.today) });
      };
      const addStatus = edit.isAdmin ? edit.addStatus : undefined;
      if (adding && addStatus) {
        return (
          <AddStatusDialog
            onAdd={(name, category) => addStatus(item.type.key, name, category)}
            onAdded={(st) => { setStatus(st); done(); }}
            onCancel={done}
          />
        );
      }
      return (
        <StatusEditor
          item={item}
          ws={edit.ws}
          project={edit.project}
          aria={aria}
          canAdd={Boolean(addStatus)}
          onDone={() => { if (!pickedNew.current) done(); }}
          onAdd={() => { pickedNew.current = true; setAdding(true); }}
          onCommit={setStatus}
        />
      );
    }
    case "assignee":
    case "user": {
      const current = kind === "assignee" ? (item.assignee_id ?? "") : draftOf(item.fields[key]);
      return (
        <ChoiceEditor
          aria={aria}
          value={current}
          options={[{ value: "", label: kind === "assignee" ? t.unassigned : "—" }, ...edit.assignable.map((m) => ({ value: m.user_id, label: m.display_name }))]}
          onDone={done}
          onCommit={(v) => {
            if (kind === "assignee") edit.commit(item, { assignee_id: v || null }, { ...item, assignee_id: v || null });
            else edit.commit(item, { fields: { [key]: v || null } }, { ...item, fields: { ...item.fields, [key]: v || null } });
          }}
        />
      );
    }
    case "select": {
      const value = draftOf(item.fields[key]);
      const choices = (def?.options.choices ?? []).filter((c) => !c.archived || c.id === value);
      const set = (v: string) => { edit.commit(item, { fields: { [key]: v || null } }, { ...item, fields: { ...item.fields, [key]: v || null } }); };
      const add = canAddChoice(edit, def) ? edit.addChoice : undefined;
      if (adding && add) {
        return (
          <span onClick={(e) => { e.stopPropagation(); }}>
            <AddChoice startOpen label={label} onAdd={(l) => add(key, l)} onAdded={(id) => { set(id); done(); }} onCancel={done} />
          </span>
        );
      }
      return (
        <ChoiceEditor
          aria={aria}
          value={value}
          options={[
            { value: "", label: "—" },
            ...choices.map((c) => ({ value: c.id, label: c.label })),
            ...(add ? [{ value: NEW_CHOICE, label: t.newChoice }] : []),
          ]}
          onDone={() => { if (!pickedNew.current) done(); }}
          onCommit={(v) => {
            if (v === NEW_CHOICE) {
              pickedNew.current = true;
              setAdding(true);
            } else set(v);
          }}
        />
      );
    }
    case "multi_select": {
      const raw = item.fields[key];
      const value = Array.isArray(raw) ? raw.filter((x): x is string => typeof x === "string") : [];
      const choices = (def?.options.choices ?? []).filter((c) => !c.archived || value.includes(c.id));
      const add = canAddChoice(edit, def) ? edit.addChoice : undefined;
      return (
        <MultiEditor
          title={aria}
          value={value}
          choices={choices}
          onAdd={add ? (l) => add(key, l) : undefined}
          onDone={done}
          onCommit={(v) => {
            const next = v.length > 0 ? v : null;
            edit.commit(item, { fields: { [key]: next } }, { ...item, fields: { ...item.fields, [key]: next } });
          }}
        />
      );
    }
    case "long_text": {
      const value = draftOf(item.fields[key]);
      return (
        <LongTextEditor
          title={aria}
          value={value}
          onDone={done}
          onCommit={(s) => {
            const next = s.trim() || null;
            edit.commit(item, { fields: { [key]: next } }, { ...item, fields: { ...item.fields, [key]: next } });
          }}
        />
      );
    }
    case "due_date":
      return (
        <TextEditor
          aria={aria}
          type="date"
          initial={item.due_date ?? ""}
          onDone={done}
          onCommit={(s) => {
            const due = s.trim() || null;
            edit.commit(item, { due_date: due }, { ...item, due_date: due, overdue: overdueOn(item, due, edit.today) });
          }}
        />
      );
    case "money":
      if (!def) return null;
      return (
        <MoneyEditor
          def={def}
          value={item.fields[key]}
          label={label}
          compact
          autoFocus
          onCancel={done}
          onInvalid={(msg) => { toast("error", msg); }}
          onCommit={(v) => { edit.commit(item, { fields: { [key]: v } }, { ...item, fields: { ...item.fields, [key]: v } }); }}
        />
      );
    default: {
      const type = kind === "number" ? "text" : kind; // text input for numbers: "1,5" is accepted
      return (
        <TextEditor
          aria={aria}
          type={type}
          inputMode={kind === "number" ? "decimal" : undefined}
          initial={draftOf(item.fields[key])}
          onDone={done}
          onCommit={(s) => {
            const v = parseDraft(kind, s);
            if (v === undefined) {
              // Not a number: the old value stays, and the reader is told why.
              toast("error", tc.invalidNumber(label));
              return;
            }
            edit.commit(item, { fields: { [key]: v } }, { ...item, fields: { ...item.fields, [key]: v } });
          }}
        />
      );
    }
  }
}

/** Escape cancels without closing anything around the table. */
function onEscape(e: KeyboardEvent, cancel: () => void) {
  if (e.key === "Escape") {
    e.preventDefault();
    e.stopPropagation();
    cancel();
    return true;
  }
  return false;
}

function TextEditor({ aria, type, inputMode, initial, onCommit, onDone }: {
  aria: string; type: string; inputMode?: "decimal" | undefined; initial: string; onCommit: (s: string) => void; onDone: () => void;
}) {
  const [draft, setDraft] = useState(initial);
  const settled = useRef(false);
  const finish = (save: boolean) => {
    if (settled.current) return;
    settled.current = true;
    if (save && draft.trim() !== initial.trim()) onCommit(draft);
    onDone();
  };
  return (
    <Input
      autoFocus
      aria-label={aria}
      type={type}
      inputMode={inputMode}
      value={draft}
      className="h-7 py-0"
      onChange={(e) => { setDraft(e.target.value); }}
      onBlur={() => { finish(true); }}
      onKeyDown={(e) => {
        if (onEscape(e, () => { finish(false); })) return;
        if (e.key === "Enter") {
          e.preventDefault();
          finish(true);
        }
      }}
    />
  );
}

/** The option value that turns a single-choice cell into the "new choice" input. */
const NEW_CHOICE = "\u0000new";

function ChoiceEditor({ aria, value, options, onCommit, onDone }: {
  aria: string; value: string; options: { value: string; label: string }[]; onCommit: (v: string) => void; onDone: () => void;
}) {
  const [draft, setDraft] = useState(value);
  const settled = useRef(false);
  // Arrow keys change a closed <select> in some browsers: a keyboard
  // change waits for Enter or leaving the cell; a pick with the mouse saves.
  const byKeyboard = useRef(false);
  const finish = (save: boolean, v = draft) => {
    if (settled.current) return;
    settled.current = true;
    if (save && v !== value) onCommit(v);
    onDone();
  };
  return (
    <Select
      autoFocus
      aria-label={aria}
      value={draft}
      className="h-7 py-0"
      onKeyDown={(e) => {
        if (onEscape(e, () => { finish(false); })) return;
        if (e.key === "Enter") {
          e.preventDefault();
          finish(true);
          return;
        }
        byKeyboard.current = true;
      }}
      onPointerDown={() => { byKeyboard.current = false; }}
      onChange={(e) => {
        setDraft(e.target.value);
        if (!byKeyboard.current) finish(true, e.target.value);
      }}
      onBlur={() => { finish(true); }}
    >
      {options.map((o) => (
        <option key={o.value} value={o.value}>{o.label}</option>
      ))}
    </Select>
  );
}

/**
 * A dialog for the cells that do not fit an input (ADR-0084): it opens over
 * the table (the native top layer, so the row never clips it), Escape or
 * "Ləğv et" closes it unchanged and "Yadda saxla" saves. Clicks and keys
 * inside it stay out of the row, whose click opens the item.
 */
function CellDialog({ title, onSave, onDone, children }: { title: string; onSave: () => void; onDone: () => void; children: ReactNode }) {
  return (
    <span
      onClick={(e) => { e.stopPropagation(); }}
      onKeyDown={(e) => { if (e.key === "Escape") e.stopPropagation(); }}
    >
      <Dialog open onClose={onDone} title={title}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            onSave();
            onDone();
          }}
        >
          {children}
          <div className="mt-4 flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={onDone}>{t.cancel}</Button>
            <Button type="submit" variant="primary">{t.save}</Button>
          </div>
        </form>
      </Dialog>
    </span>
  );
}

function MultiEditor({ title, value, choices, onAdd, onCommit, onDone }: {
  title: string; value: string[]; choices: { id: string; label: string }[];
  onAdd?: ((label: string) => Promise<string>) | undefined; onCommit: (v: string[]) => void; onDone: () => void;
}) {
  const [draft, setDraft] = useState(value);
  const same = draft.length === value.length && draft.every((x) => value.includes(x));
  return (
    <CellDialog title={title} onDone={onDone} onSave={() => { if (!same) onCommit(choices.map((c) => c.id).filter((id) => draft.includes(id))); }}>
      <fieldset className="flex flex-col gap-1">
        <legend className="sr-only">{title}</legend>
        {choices.map((c, i) => (
          <label key={c.id} className="flex min-h-9 cursor-pointer items-center gap-3 rounded-md px-2 hover:bg-zinc-100 pointer-coarse:min-h-11 dark:hover:bg-zinc-800">
            <input
              type="checkbox"
              autoFocus={i === 0}
              className="size-4 shrink-0 accent-brand-600"
              checked={draft.includes(c.id)}
              onChange={(e) => { setDraft(e.target.checked ? [...draft, c.id] : draft.filter((x) => x !== c.id)); }}
            />
            <span className="text-sm">{c.label}</span>
          </label>
        ))}
      </fieldset>
      {onAdd && (
        <div className="mt-2 px-2">
          <AddChoice label={title} onAdd={onAdd} onAdded={(id) => { setDraft((d) => (d.includes(id) ? d : [...d, id])); }} />
        </div>
      )}
    </CellDialog>
  );
}

function LongTextEditor({ title, value, onCommit, onDone }: { title: string; value: string; onCommit: (s: string) => void; onDone: () => void }) {
  const [draft, setDraft] = useState(value);
  return (
    <CellDialog title={title} onDone={onDone} onSave={() => { if (draft.trim() !== value.trim()) onCommit(draft); }}>
      <Textarea autoFocus aria-label={title} rows={6} value={draft} onChange={(e) => { setDraft(e.target.value); }} />
    </CellDialog>
  );
}

/** Offers the item's current status and the ones the workflow allows next. */
function StatusEditor({ item, ws, project, aria, canAdd, onCommit, onAdd, onDone }: {
  item: Item; ws: string; project: string; aria: string; canAdd: boolean;
  onCommit: (s: Status) => void; onAdd: () => void; onDone: () => void;
}) {
  const allowed = useTransitions(ws, project, item.number);
  const list = [item.status, ...(allowed.data ?? []).filter((s) => s.id !== item.status.id)];
  return (
    <ChoiceEditor
      aria={aria}
      value={item.status.id}
      options={[
        ...list.map((s) => ({ value: s.id, label: s.name })),
        ...(canAdd ? [{ value: NEW_CHOICE, label: t.newStatus }] : []),
      ]}
      onDone={onDone}
      onCommit={(id) => {
        if (id === NEW_CHOICE) {
          onAdd();
          return;
        }
        const st = list.find((s) => s.id === id);
        if (st) onCommit(st);
      }}
    />
  );
}

const STATUS_GROUPS: readonly StatusCategory[] = ["todo", "in_progress", "done", "canceled"];

/** A new status from the table (ADR-0138): its name and group, then it is selected. */
export function AddStatusDialog({ onAdd, onAdded, onCancel }: {
  onAdd: (name: string, category: StatusCategory) => Promise<Status>;
  onAdded: (s: Status) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState("");
  const [category, setCategory] = useState<StatusCategory>("in_progress");
  const [busy, setBusy] = useState(false);
  const toast = useToast();
  const submit = async () => {
    const v = name.trim();
    if (!v || busy) return;
    setBusy(true);
    try {
      onAdded(await onAdd(v, category));
    } catch (e) {
      toast("error", errorText(e));
      setBusy(false);
    }
  };
  return (
    <Dialog open title={t.newStatusTitle} onClose={onCancel}>
      <form
        className="space-y-3"
        onSubmit={(e) => { e.preventDefault(); void submit(); }}
      >
        <label className="flex flex-col gap-1 text-sm">
          {t.newStatusName}
          <Input autoFocus maxLength={100} value={name} disabled={busy} onChange={(e) => { setName(e.target.value); }} />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          {t.newStatusGroup}
          <Select value={category} disabled={busy} onChange={(e) => { setCategory(e.target.value as StatusCategory); }}>
            {STATUS_GROUPS.map((c) => <option key={c} value={c}>{t.category[c]}</option>)}
          </Select>
        </label>
        <p className="text-xs text-zinc-500 dark:text-zinc-400">{t.newStatusHint}</p>
        <div className="flex justify-end gap-2">
          <Button type="button" disabled={busy} onClick={onCancel}>{t.cancel}</Button>
          <Button type="submit" variant="primary" disabled={busy || !name.trim()}>{t.newStatusAdd}</Button>
        </div>
      </form>
    </Dialog>
  );
}

/**
 * A yes/no cell toggles on one click (ADR-0050): a native checkbox role, the
 * value as a green check (yes), an empty ring (no) or a dash (not set), and
 * a toast with "Geri qaytar". Undo writes the previous value back with the
 * next version (the toggle itself is one change).
 */
function BooleanToggle({ item, col, label, edit }: { item: Item; col: string; label: string; edit: InlineEdit }) {
  const toast = useToast();
  const key = fieldKey(col);
  const raw = item.fields[key];
  const on = raw === true;
  // When it was ticked, from the audit log (ADR-0105).
  const ticked = on ? tickedTitle(item, key, label) : undefined;
  const paymentUndo = usePaymentUndo(edit.ws, edit.project);
  const set = (base: Item, value: boolean | null): Promise<Item | undefined> | undefined => {
    const patch = { fields: { [key]: value } };
    const next = { ...base, fields: { ...base.fields, [key]: value } };
    if (edit.commitSaved) return edit.commitSaved(base, patch, next);
    edit.commit(base, patch, next);
    return undefined;
  };
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={on}
      aria-label={`${label}, ${item.key}`}
      title={ticked ? `${ticked}\n${tc.edit(label, item.key)}` : tc.edit(label, item.key)}
      onClick={() => {
        const prev = typeof raw === "boolean" ? raw : null;
        const saving = set(item, !on);
        const toggled = () => {
          toast("success", tc.toggled(label, !on ? t.yes : t.no, item.key), {
            label: tc.undo,
            run: () => { void set({ ...item, version: item.version + 1, fields: { ...item.fields, [key]: !on } }, prev); },
          });
        };
        // A tick of the project's "paid" field is a payment (ADR-0135): its
        // undo is the server's, which also takes back what the payment did.
        if (!on && saving) void saving.then((saved) => { if (saved && !paymentUndo(saved)) toggled(); });
        else toggled();
      }}
      className="mx-auto flex size-6 items-center justify-center rounded-full hover:ring-1 hover:ring-zinc-400 focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none"
    >
      {on ? (
        <span aria-hidden className="inline-flex size-4 items-center justify-center rounded-full bg-emerald-600 text-2xs leading-none font-bold text-white dark:bg-emerald-500 dark:text-emerald-950">✓</span>
      ) : raw === false ? (
        <span aria-hidden className="size-4 rounded-full ring-1 ring-zinc-400 ring-inset dark:ring-zinc-500" />
      ) : (
        <span aria-hidden className="text-zinc-400 dark:text-zinc-500">–</span>
      )}
    </button>
  );
}
