import { useState, type ReactNode } from "react";

import { useTransitions } from "../api/hooks";
import type { FieldDefinition, FieldValue, Item, Status } from "../api/types";
import { AddChoice } from "../components/FieldEditor";
import { Button, Dialog, Input, Select, Textarea } from "../components/ui";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tm } from "../i18n-mobile";
import { tm as tmoney } from "../i18n-money";
import { overdueOn } from "../lib/calendar";
import { cn } from "../lib/cn";
import { canAddChoice, draftOf, parseDraft, type InlineEdit, type InlineKind } from "../lib/inline";
import { amountDraft, amountError, isMoneyValue, moneyOptions, parseAmount } from "../lib/money";
import { useKeyboardInset } from "../lib/responsive";
import { useBooleanSave } from "../lib/useBooleanSave";
import { fieldKey, isFieldColumn } from "../lib/views";
import { AddStatusDialog } from "./InlineCell";

// ---------------------------------------------------------------------------
// A table cell's editor on a touch screen (ADR-0154): a tapped cell opens a
// sheet from the bottom with one large control. A choice saves on its tap;
// typed values save with a button, or save and go on to the next row.
// ---------------------------------------------------------------------------

export interface CellSheetProps {
  item: Item;
  col: string;
  kind: InlineKind;
  label: string;
  edit: InlineEdit;
  fields: ReadonlyMap<string, FieldDefinition>;
  onClose: () => void;
  /** Opens the same column of the next row; absent on the last one. */
  onNext?: (() => void) | undefined;
}

export function CellSheet(props: CellSheetProps) {
  const { item, label, onClose } = props;
  const inset = useKeyboardInset();
  return (
    <Dialog variant="sheet" open onClose={onClose} title={label}>
      <p className="-mt-2 mb-4 text-sm text-zinc-600 [overflow-wrap:anywhere] dark:text-zinc-300">
        <span className="tabular-nums">{item.key}</span> · {item.title}
      </p>
      <Editor {...props} />
      {/* iOS lays the keyboard over the page: keep the buttons above it. */}
      {inset > 0 && <div aria-hidden style={{ height: inset }} />}
    </Dialog>
  );
}

function Editor(p: CellSheetProps) {
  const { item, col, kind, label, edit, fields, onClose } = p;
  const key = isFieldColumn(col) ? fieldKey(col) : "";
  const def = key ? fields.get(key) : undefined;
  const setField = (v: FieldValue) => { edit.commit(item, { fields: { [key]: v } }, { ...item, fields: { ...item.fields, [key]: v } }); };
  switch (kind) {
    case "status":
      return <StatusList {...p} />;
    case "boolean":
      return <YesNo {...p} />;
    case "assignee":
    case "user": {
      const current = kind === "assignee" ? (item.assignee_id ?? "") : draftOf(item.fields[key]);
      return (
        <Choices label={label} value={current}
          options={[{ value: "", label: kind === "assignee" ? t.unassigned : "—" }, ...edit.assignable.map((m) => ({ value: m.user_id, label: m.display_name }))]}
          onPick={(v) => {
            if (v !== current) {
              if (kind === "assignee") edit.commit(item, { assignee_id: v || null }, { ...item, assignee_id: v || null });
              else setField(v || null);
            }
            onClose();
          }} />
      );
    }
    case "select": {
      const current = draftOf(item.fields[key]);
      const pick = (v: string) => { if (v !== current) setField(v || null); onClose(); };
      const add = canAddChoice(edit, def) ? edit.addChoice : undefined;
      return (
        <>
          <Choices label={label} value={current} onPick={pick}
            options={[{ value: "", label: "—" }, ...(def?.options.choices ?? []).filter((c) => !c.archived || c.id === current).map((c) => ({ value: c.id, label: c.label }))]} />
          {add && <div className="mt-3"><AddChoice label={label} onAdd={(l) => add(key, l)} onAdded={pick} /></div>}
        </>
      );
    }
    case "multi_select":
      return <MultiForm {...p} def={def} save={setField} fieldId={key} />;
    case "money":
      return def ? <MoneyForm {...p} def={def} save={setField} fieldId={key} /> : null;
    case "due_date":
      return (
        <TextForm {...p} type="date" initial={item.due_date ?? ""} save={(s) => {
          const due = s.trim() || null;
          edit.commit(item, { due_date: due }, { ...item, due_date: due, overdue: overdueOn(item, due, edit.today) });
          return undefined;
        }} />
      );
    default:
      return (
        <TextForm {...p} type={kind === "number" ? "text" : kind} initial={draftOf(item.fields[key])} save={(s) => {
          const v = parseDraft(kind, s);
          if (v === undefined) return tc.invalidNumber(label);
          setField(v);
          return undefined;
        }} />
      );
  }
}

/** Large rows, the current one marked; a tap is the answer. */
export function Choices({ label, value, options, onPick }: {
  label: string; value?: string; options: readonly { value: string; label: ReactNode }[]; onPick: (v: string) => void;
}) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5">
      {options.map((o) => (
        <button key={o.value} type="button" aria-pressed={value === undefined ? undefined : o.value === value} onClick={() => { onPick(o.value); }}
          className={cn(
            "flex min-h-12 items-center justify-between gap-3 rounded-lg px-3 text-left text-sm ring-1 ring-inset focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none",
            value !== undefined && o.value === value ? "bg-brand-50 font-semibold ring-brand-500 dark:bg-brand-950" : "ring-zinc-200 dark:ring-zinc-700",
          )}>
          <span className="min-w-0 [overflow-wrap:anywhere]">{o.label}</span>
          {value !== undefined && o.value === value && <span aria-hidden>✓</span>}
        </button>
      ))}
    </div>
  );
}

function StatusList({ item, edit, label, onClose }: CellSheetProps) {
  const [adding, setAdding] = useState(false);
  const allowed = useTransitions(edit.ws, edit.project, item.number);
  const list = [item.status, ...(allowed.data ?? []).filter((s) => s.id !== item.status.id)];
  const set = (st: Status) => {
    if (st.id !== item.status.id) edit.commit(item, { status_id: st.id }, { ...item, status: st, overdue: overdueOn({ status: st }, item.due_date, edit.today) });
    onClose();
  };
  const add = edit.isAdmin ? edit.addStatus : undefined;
  return (
    <>
      <Choices label={label} value={item.status.id} options={list.map((s) => ({ value: s.id, label: s.name }))}
        onPick={(id) => { const st = list.find((s) => s.id === id); if (st) set(st); }} />
      {allowed.isPending && <p role="status" className="mt-2 text-sm text-zinc-600 dark:text-zinc-300">{t.loading}</p>}
      {add && <Button variant="ghost" className="mt-3" onClick={() => { setAdding(true); }}>{t.newStatus}</Button>}
      {add && adding && <AddStatusDialog onAdd={(name, category) => add(item.type.key, name, category)} onAdded={set} onCancel={() => { setAdding(false); }} />}
    </>
  );
}

function YesNo({ item, col, label, edit, onClose }: CellSheetProps) {
  const key = fieldKey(col);
  const save = useBooleanSave(item, key, label, edit);
  const raw = item.fields[key];
  return (
    <Choices label={label} value={raw === true ? "1" : raw === false ? "0" : ""} options={[{ value: "1", label: t.yes }, { value: "0", label: t.no }]}
      onPick={(v) => {
        if ((v === "1") !== raw) save(v === "1");
        onClose();
      }} />
  );
}

/** `save` returns why the value was refused, or nothing once it is on its way. */
function Form({ save, onClose, onNext, children }: {
  save: () => string | undefined; onClose: () => void; onNext?: (() => void) | undefined; children: ReactNode;
}) {
  const [error, setError] = useState("");
  const finish = (then: () => void) => {
    const why = save();
    if (why) setError(why);
    else then();
  };
  return (
    <form noValidate onSubmit={(e) => { e.preventDefault(); finish(onClose); }}>
      {children}
      {error && <p role="alert" className="mt-2 text-sm text-red-600 dark:text-red-400">{error}</p>}
      <div className={cn("mt-4 grid gap-3", onNext && "grid-cols-2")}>
        <Button type="submit" variant={onNext ? "secondary" : "primary"} className="min-h-12 justify-center">{t.save}</Button>
        {onNext && <Button type="button" variant="primary" className="min-h-12 justify-center" onClick={() => { finish(onNext); }}>{tm.cell.saveNext}</Button>}
      </div>
    </form>
  );
}

const BIG = "min-h-12 text-lg";

function TextForm({ kind, label, type, initial, save, onClose, onNext }: CellSheetProps & { type: string; initial: string; save: (s: string) => string | undefined }) {
  const [draft, setDraft] = useState(initial);
  const input = { "aria-label": label, autoFocus: true, value: draft };
  return (
    <Form onClose={onClose} onNext={onNext} save={() => (draft.trim() === initial.trim() ? undefined : save(draft))}>
      {kind === "long_text"
        ? <Textarea {...input} rows={6} onChange={(e) => { setDraft(e.target.value); }} />
        : <Input {...input} type={type} inputMode={kind === "number" ? "decimal" : undefined} className={BIG} onChange={(e) => { setDraft(e.target.value); }} />}
      {type === "date" && draft !== "" && <Button type="button" variant="ghost" className="mt-2" onClick={() => { setDraft(""); }}>{tm.cell.clear}</Button>}
    </Form>
  );
}

interface FieldFormProps extends CellSheetProps { def: FieldDefinition | undefined; fieldId: string; save: (v: FieldValue) => void }

function MoneyForm({ item, label, def, fieldId, save, onClose, onNext }: FieldFormProps) {
  const opts = moneyOptions(def);
  const raw = item.fields[fieldId];
  const current = isMoneyValue(raw) ? raw : null;
  const [amount, setAmount] = useState(() => amountDraft(current));
  const [currency, setCurrency] = useState(current?.currency ?? opts.default_currency);
  const currencies = [...new Set([currency, ...opts.currencies])];
  return (
    <Form onClose={onClose} onNext={onNext} save={() => {
      if (amount.trim() === "") {
        if (current) save(null);
        return undefined;
      }
      const r = parseAmount(amount, opts.scale);
      if (!r.ok) return amountError(r, label, opts.scale);
      if (r.amount !== current?.amount || currency !== current.currency) save({ amount: r.amount, currency });
      return undefined;
    }}>
      <div className="flex gap-2">
        <Input autoFocus aria-label={tmoney.amountOf(label)} inputMode="decimal" autoComplete="off" value={amount} className={cn(BIG, "min-w-0 flex-1 tabular-nums")} onChange={(e) => { setAmount(e.target.value); }} />
        <Select aria-label={tmoney.currencyOf(label)} value={currency} className={cn(BIG, "w-auto shrink-0")} onChange={(e) => { setCurrency(e.target.value); }}>
          {currencies.map((c) => <option key={c} value={c}>{c}</option>)}
        </Select>
      </div>
    </Form>
  );
}

function MultiForm({ item, label, def, fieldId, edit, save, onClose, onNext }: FieldFormProps) {
  const raw = item.fields[fieldId];
  const value = Array.isArray(raw) ? raw.filter((x): x is string => typeof x === "string") : [];
  const [draft, setDraft] = useState(value);
  const choices = (def?.options.choices ?? []).filter((c) => !c.archived || value.includes(c.id));
  const add = canAddChoice(edit, def) ? edit.addChoice : undefined;
  return (
    <>
      <Form onClose={onClose} onNext={onNext} save={() => {
        const same = draft.length === value.length && draft.every((x) => value.includes(x));
        if (!same) save(draft.length > 0 ? draft : null);
        return undefined;
      }}>
        <fieldset className="flex flex-col">
          <legend className="sr-only">{label}</legend>
          {choices.map((c) => (
            <label key={c.id} className="flex min-h-12 items-center gap-3 text-sm">
              <input type="checkbox" className="size-5 shrink-0 accent-brand-600" checked={draft.includes(c.id)}
                onChange={(e) => { setDraft(e.target.checked ? [...draft, c.id] : draft.filter((x) => x !== c.id)); }} />
              {c.label}
            </label>
          ))}
        </fieldset>
      </Form>
      {/* Outside the form: its own input's Enter must not save the cell. */}
      {add && <div className="mt-3"><AddChoice label={label} onAdd={(l) => add(fieldId, l)} onAdded={(id) => { setDraft((d) => (d.includes(id) ? d : [...d, id])); }} /></div>}
    </>
  );
}
