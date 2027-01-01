import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { BulkFailedError, bulkItemText, postBulk, useBulkItems, type BulkChange, type BulkItemError } from "../api/bulk";
import { api, ApiError, path } from "../api/client";
import { keys, refreshAfterRules } from "../api/hooks";
import type { FieldDefinition, FieldValue, Item, ItemType, Member, Status } from "../api/types";
import { Icon, type IconName } from "../components/icons";
import { PassiveDialog } from "../components/PassiveDialog";
import { useToast } from "../components/toast-context";
import { Button, Dialog, Input, Select } from "../components/ui";
import { t } from "../i18n";
import { tc } from "../i18n-calendar";
import { tm } from "../i18n-mobile";
import { tps } from "../i18n-passive";
import { undoPlan } from "../lib/bulkUndo";
import { errorText } from "../lib/errors";
import { removeEach, type RemoveFailure } from "../lib/strictRemove";
import { parseDraft } from "../lib/inline";
import { useKeyboardInset } from "../lib/responsive";
import { commonStatusNames, statusByName } from "../lib/statusNames";
import { Choices } from "./CellSheet";

// ---------------------------------------------------------------------------
// Bulk toolbar (ADR-0023): one change for every selected row. The server
// applies it to all of them or to none; when some item fails, the dialog
// lists each failing item and why, and nothing was changed.
// ---------------------------------------------------------------------------

const BULK_FIELD_TYPES = new Set<FieldDefinition["type"]>(["select", "user", "number", "text", "date", "url", "email", "boolean"]);

export function BulkBar({ ws, project, projectKey, selected, types, assignable, fields, isAdmin, strict = false, strictRemove, onClear, phone }: {
  /** A strict project never deletes (ADR-0110). */
  strict?: boolean;
  /**
   * A strict project's "Sil" (ADR-0123): the cancelled status a selected item
   * would move to, undefined for one the page does not offer (not created
   * today, already removed). Absent: no "Sil" for strict items here.
   */
  strictRemove?: ((it: Item) => Status | undefined) | undefined;
  ws: string;
  project: string;
  projectKey: string;
  selected: Item[];
  /** The workspace's item types: each selected item takes its own type's status (by name). */
  types: readonly ItemType[];
  assignable: Member[];
  fields: ReadonlyMap<string, FieldDefinition>;
  isAdmin: boolean;
  onClear: () => void;
  /** The phone's bar (ADR-0154): large buttons at the bottom, each opening a sheet. */
  phone?: { onAll: () => void; busy: boolean } | undefined;
}) {
  const [panel, setPanel] = useState<"status" | "assignee" | "due" | "field" | "more" | null>(null);
  const inset = useKeyboardInset();
  const toast = useToast();
  const qc = useQueryClient();
  const bulk = useBulkItems(ws, project);
  const [due, setDue] = useState("");
  const [fieldKey, setFieldKey] = useState("");
  const [fieldValue, setFieldValue] = useState("");
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [failed, setFailed] = useState<{ items: BulkItemError[]; conflict: boolean } | null>(null);
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [removing, setRemoving] = useState<number | null>(null); // items done so far, while running
  const [removeFailed, setRemoveFailed] = useState<{ failed: RemoveFailure[]; removed: number } | null>(null);
  // Active / passive (ADR-0131): each button acts on the selected items not
  // yet in that state.
  const [passiveFor, setPassiveFor] = useState<boolean | null>(null);
  const toPassive = selected.filter((it) => !it.passive);
  const toActive = selected.filter((it) => it.passive);
  const editable = [...fields.values()].filter((f) => !f.archived && f.next_number == null && f.follows === undefined && BULK_FIELD_TYPES.has(f.type));
  const def = fields.get(fieldKey);
  const statusNames = commonStatusNames(types, selected);
  const setStatus = (name: string) => {
    const byItem = statusByName(types, selected, name);
    if (byItem) run({ statusByItem: byItem });
  };

  const run = (change: BulkChange) => {
    setPanel(null);
    if (selected.length === 0) return;
    bulk.mutate(
      { targets: selected, change },
      {
        onSuccess: (res) => {
          const steps = undoPlan(change, selected, res.items);
          const undo = steps.length === 0 ? undefined : {
            label: tc.undo,
            run: () => {
              void (async () => {
                // One request per previous value: each is all-or-nothing, the
                // set is not, so a failure says how many were put back.
                let restored = 0;
                try {
                  for (const st of steps) {
                    await postBulk(ws, project, st.targets, st.change);
                    restored += st.targets.length;
                  }
                  toast("success", tc.bulkUndone(restored));
                } catch {
                  toast("error", restored > 0 ? tc.bulkUndoPartial(restored, res.changed) : tc.bulkUndoFailed);
                } finally {
                  void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
                }
              })();
            },
          };
          toast("success", change.delete ? tc.bulkDeleted(res.changed) : tc.bulkDone(res.changed), undo);
          onClear();
          setConfirmDelete(false);
        },
        onError: (err) => {
          setConfirmDelete(false);
          if (err instanceof BulkFailedError) setFailed({ items: err.items, conflict: err.isConflict });
          else toast("error", err instanceof ApiError ? err.message : t.errorGeneric);
        },
      },
    );
  };

  const applyField = () => {
    if (!def) return;
    let v: FieldValue | undefined;
    if (def.type === "boolean") v = fieldValue === "" ? null : fieldValue === "true";
    else if (def.type === "select" || def.type === "user") v = fieldValue || null;
    else v = parseDraft(def.type === "number" ? "number" : "text", fieldValue);
    if (v === undefined) {
      toast("error", t.errorGeneric);
      return;
    }
    run({ fields: { [def.key]: v } });
  };

  // Strict "Sil": each item with its own PATCH (own version check, audit
  // event and number release), so one refused item does not undo the rest.
  const removable = strictRemove ? selected.filter((it) => strictRemove(it) !== undefined) : [];
  const skipped = strictRemove ? selected.filter((it) => strictRemove(it) === undefined) : [];
  const runRemove = async () => {
    if (!strictRemove || removable.length === 0) return;
    setRemoving(0);
    try {
      const res = await removeEach(removable, strictRemove,
        (it, statusId) => api("PATCH", path`/workspaces/${ws}/projects/${project}/items/${it.number}`, { version: it.version, status_id: statusId }),
        setRemoving);
      setConfirmRemove(false);
      if (res.removed.length > 0) toast("success", tc.strictDeleted(res.removed.length));
      // On a failure the selection stays: the removed rows leave the list, the
      // refused ones stay ticked next to the reasons.
      if (res.failed.length > 0) setRemoveFailed({ failed: res.failed, removed: res.removed.length });
      else onClear();
    } finally {
      setRemoving(null);
      void qc.invalidateQueries({ queryKey: keys.items(ws, project) });
      refreshAfterRules(qc, ws, project);
    }
  };

  const busy = bulk.isPending || removing !== null;
  const dueForm = (
    <form
      className="flex items-center gap-1 max-md:flex-wrap max-md:gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (due) run({ due_date: due });
      }}
    >
      <Input type="date" aria-label={tc.setDue} value={due} disabled={busy} onChange={(e) => { setDue(e.target.value); }} className={phone ? "min-h-12 w-full" : "w-40"} />
      <Button type="submit" variant={phone ? "primary" : "secondary"} disabled={busy || !due}>{tc.apply}</Button>
      <Button type="button" disabled={busy} onClick={() => { run({ due_date: null }); }}>{tc.clearDue}</Button>
    </form>
  );
  const fieldForm = editable.length > 0 && (
    <form
      className="flex items-center gap-1 max-md:flex-col max-md:items-stretch max-md:gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        applyField();
      }}
    >
      <Select aria-label={tc.setField} value={fieldKey} disabled={busy} className="max-w-44 max-md:max-w-none" onChange={(e) => { setFieldKey(e.target.value); setFieldValue(""); }}>
        <option value="">{tc.setField}</option>
        {editable.map((f) => <option key={f.key} value={f.key}>{f.name}</option>)}
      </Select>
      {def && <BulkFieldInput def={def} value={fieldValue} members={assignable} onChange={setFieldValue} disabled={busy} />}
      {def && <Button type="submit" variant={phone ? "primary" : "secondary"} disabled={busy}>{tc.apply}</Button>}
    </form>
  );
  const moreButtons = (
    <>
      {toPassive.length > 0 && (
        <Button disabled={busy} onClick={() => { setPanel(null); setPassiveFor(true); }}>{tps.makePassive}</Button>
      )}
      {toActive.length > 0 && (
        <Button disabled={busy} onClick={() => { setPanel(null); setPassiveFor(false); }}>{tps.makeActive}</Button>
      )}
      {strictRemove && (
        <Button variant="danger" disabled={busy} onClick={() => { setPanel(null); setConfirmRemove(true); }}>{t.delete}</Button>
      )}
      {isAdmin && !strict && (
        <Button variant="danger" disabled={busy} onClick={() => { setPanel(null); setConfirmDelete(true); }}>{tc.bulkDelete}</Button>
      )}
    </>
  );

  const dialogs = (
    <>
      {passiveFor !== null && (
        <PassiveDialog ws={ws} project={project} items={passiveFor ? toPassive : toActive} passive={passiveFor} open
          onClose={() => { setPassiveFor(null); }} onDone={onClear} />
      )}
      <Dialog open={confirmDelete} onClose={() => { setConfirmDelete(false); }} title={tc.bulkDeleteTitle(selected.length)}>
        <p className="text-sm">{tc.confirmBulkDelete(selected.length)}</p>
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button onClick={() => { setConfirmDelete(false); }}>{t.cancel}</Button>
          <Button variant="danger" disabled={busy} onClick={() => { run({ delete: true }); }}>{tc.bulkDeleteAction(selected.length)}</Button>
        </div>
      </Dialog>
      <Dialog open={confirmRemove} onClose={() => { if (removing === null) setConfirmRemove(false); }}
        title={removable.length > 0 ? tc.strictDeleteTitle(removable.length) : t.delete}>
        <div className="text-sm">
          {removable.length > 0 ? <p className="text-zinc-600 dark:text-zinc-300">{tc.strictDeleteBody}</p> : <p role="alert">{tc.strictDeleteNone}</p>}
          {removable.length > 0 && skipped.length > 0 && (
            <div className="mt-3">
              <p>{tc.strictDeleteSkipped(skipped.length)}</p>
              <ul className="mt-1 max-h-40 list-disc overflow-y-auto pl-5 font-mono" data-testid="strict-skipped">
                {skipped.map((it) => <li key={it.number}>{it.key}</li>)}
              </ul>
            </div>
          )}
          {removing !== null && <p role="status" className="mt-3 tabular-nums">{tc.strictDeleting(removing, removable.length)}</p>}
        </div>
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button disabled={removing !== null} onClick={() => { setConfirmRemove(false); }}>{t.cancel}</Button>
          {removable.length > 0 && (
            <Button variant="danger" disabled={busy} onClick={() => { void runRemove(); }}>{tc.strictDeleteAction(removable.length)}</Button>
          )}
        </div>
      </Dialog>
      <Dialog open={removeFailed !== null} onClose={() => { setRemoveFailed(null); }} title={tc.strictDeleteFailedTitle}>
        {removeFailed && (
          <div className="text-sm" role="alert">
            <p>{tc.strictDeleteFailed(removeFailed.failed.length, removeFailed.removed)}</p>
            <ul className="mt-2 max-h-64 list-disc overflow-y-auto pl-5" data-testid="strict-errors">
              {removeFailed.failed.map((f) => (
                <li key={f.item.number}>
                  <span className="font-mono">{f.item.key}</span>: {errorText(f.error)}
                </li>
              ))}
            </ul>
          </div>
        )}
      </Dialog>
      <Dialog open={failed !== null} onClose={() => { setFailed(null); }} title={tc.bulkFailedTitle}>
        {failed && (
          <div className="text-sm" role="alert">
            <p>{tc.bulkFailed(failed.items.length)}</p>
            <ul className="mt-2 max-h-64 list-disc overflow-y-auto pl-5" data-testid="bulk-errors">
              {failed.items.map((e) => (
                <li key={e.number}>
                  <span className="font-mono">{projectKey}-{e.number}</span>: {bulkItemText(e)}
                </li>
              ))}
            </ul>
            {failed.conflict && <p className="mt-2 text-zinc-600 dark:text-zinc-400">{tc.bulkConflictHint}</p>}
          </div>
        )}
      </Dialog>
    </>
  );

  if (phone) {
    const none = busy || selected.length === 0;
    const action = (id: NonNullable<typeof panel>, icon: IconName, label: string, off = false) => (
      <button type="button" aria-haspopup="dialog" disabled={none || off} onClick={() => { setPanel(id); }}
        className="flex min-h-14 min-w-0 flex-1 flex-col items-center justify-center gap-1 rounded-lg text-xs focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none disabled:opacity-40">
        <Icon name={icon} />
        <span className="max-w-full truncate">{label}</span>
      </button>
    );
    const titles = { status: tc.setStatus, assignee: tc.setAssignee, due: tc.setDue, field: tc.setField, more: tm.moreActions };
    return (
      <div role="toolbar" aria-label={tc.bulkBar} data-testid="bulk-bar"
        className="border-t border-brand-300 bg-white px-2 pt-1 pb-[max(0.25rem,env(safe-area-inset-bottom))] text-sm dark:border-brand-800 dark:bg-zinc-900">
        <div className="flex items-center gap-2">
          <Button variant="ghost" className="min-w-11" aria-label={tc.clearSelection} onClick={onClear} disabled={busy}><span aria-hidden>✕</span></Button>
          <span role="status" className="min-w-0 flex-1 truncate font-semibold tabular-nums">{tc.selected(selected.length)}</span>
          <Button variant="ghost" aria-label={tc.selectAll} onClick={phone.onAll} disabled={busy || phone.busy}>{tm.pick.all}</Button>
        </div>
        <div className="flex">
          {action("status", "check", t.status, statusNames.length === 0)}
          {action("assignee", "user", t.assignee)}
          {action("due", "calendar", t.dueDate)}
          {editable.length > 0 && action("field", "edit", tm.pick.field)}
          {action("more", "more", tm.pick.more)}
        </div>
        <Dialog variant="sheet" open={panel !== null} onClose={() => { setPanel(null); }} title={panel ? titles[panel] : ""}>
          <p className="-mt-2 mb-4 text-sm text-zinc-600 dark:text-zinc-300">{tc.selected(selected.length)}</p>
          {panel === "status" && <Choices label={tc.setStatus} options={statusNames.map((name) => ({ value: name, label: name }))} onPick={setStatus} />}
          {panel === "assignee" && (
            <Choices label={tc.setAssignee} options={[{ value: "", label: t.unassigned }, ...assignable.map((m) => ({ value: m.user_id, label: m.display_name }))]}
              onPick={(v) => { run({ assignee_id: v || null }); }} />
          )}
          {panel === "due" && dueForm}
          {panel === "field" && fieldForm}
          {panel === "more" && <div className="flex flex-col gap-3 [&>button]:min-h-12 [&>button]:justify-center">{moreButtons}</div>}
          {inset > 0 && <div aria-hidden style={{ height: inset }} />}
        </Dialog>
        {dialogs}
      </div>
    );
  }

  return (
    <div
      role="toolbar"
      aria-label={tc.bulkBar}
      data-testid="bulk-bar"
      className="flex flex-wrap items-center gap-2 border-b border-brand-200 bg-brand-50 px-4 py-2 text-sm dark:border-brand-900 dark:bg-brand-950/40"
    >
      <span role="status" className="font-medium tabular-nums">{tc.selected(selected.length)}</span>
      <Select
        aria-label={tc.setStatus}
        value=""
        disabled={busy || statusNames.length === 0}
        title={statusNames.length === 0 ? tc.noCommonStatus : undefined}
        className="max-w-48"
        onChange={(e) => { if (e.target.value) setStatus(e.target.value); }}
      >
        <option value="">{statusNames.length === 0 ? tc.noCommonStatus : tc.setStatus}</option>
        {statusNames.map((name) => <option key={name} value={name}>{name}</option>)}
      </Select>
      <Select
        aria-label={tc.setAssignee}
        value=""
        disabled={busy}
        className="max-w-52"
        onChange={(e) => {
          const v = e.target.value;
          if (v) run({ assignee_id: v === "none" ? null : v });
        }}
      >
        <option value="">{tc.setAssignee}</option>
        <option value="none">{t.unassigned}</option>
        {assignable.map((m) => <option key={m.user_id} value={m.user_id}>{m.display_name}</option>)}
      </Select>
      {dueForm}
      {fieldForm}
      {moreButtons}
      <Button className="ml-auto" onClick={onClear} disabled={busy}>{tc.clearSelection}</Button>

      {dialogs}
    </div>
  );
}

function BulkFieldInput({ def, value, members, onChange, disabled }: {
  def: FieldDefinition; value: string; members: Member[]; onChange: (v: string) => void; disabled: boolean;
}) {
  const label = `${tc.fieldValue}: ${def.name}`;
  switch (def.type) {
    case "select":
      return (
        <Select aria-label={label} value={value} disabled={disabled} className="max-w-44 max-md:max-w-none" onChange={(e) => { onChange(e.target.value); }}>
          <option value="">—</option>
          {(def.options.choices ?? []).filter((c) => !c.archived).map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
        </Select>
      );
    case "user":
      return (
        <Select aria-label={label} value={value} disabled={disabled} className="max-w-44 max-md:max-w-none" onChange={(e) => { onChange(e.target.value); }}>
          <option value="">—</option>
          {members.map((m) => <option key={m.user_id} value={m.user_id}>{m.display_name}</option>)}
        </Select>
      );
    case "boolean":
      return (
        <Select aria-label={label} value={value} disabled={disabled} className="max-w-32 max-md:max-w-none" onChange={(e) => { onChange(e.target.value); }}>
          <option value="">—</option>
          <option value="true">{t.yes}</option>
          <option value="false">{t.no}</option>
        </Select>
      );
    default:
      return (
        <Input
          aria-label={label}
          type={def.type === "date" ? "date" : def.type === "number" ? "text" : def.type}
          inputMode={def.type === "number" ? "decimal" : undefined}
          value={value}
          disabled={disabled}
          className="w-40 max-md:w-full"
          onChange={(e) => { onChange(e.target.value); }}
        />
      );
  }
}
