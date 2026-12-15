import { useState } from "react";

import { BulkFailedError, bulkItemText, type BulkItemError } from "../api/bulk";
import { ApiError } from "../api/client";
import { usePassiveLinked, useSetPassive, type PassiveCandidate } from "../api/passive";
import type { Item } from "../api/types";
import { t } from "../i18n";
import { tps } from "../i18n-passive";
import { useToast } from "./toast-context";
import { Button, Dialog } from "./ui";

/**
 * Makes items passive or active again (ADR-0131). The linked items of other
 * projects (a lease's payments, its risk entry) are listed, ticked by
 * default, and changed with the selection only as confirmed here.
 */
export function PassiveDialog({ ws, project, items, passive, open, onClose, onDone }: {
  ws: string;
  project: string;
  items: readonly Item[];
  /** true: make passive; false: make active again. */
  passive: boolean;
  open: boolean;
  onClose: () => void;
  onDone?: () => void;
}) {
  const toast = useToast();
  const numbers = items.map((it) => it.number);
  const linked = usePassiveLinked(ws, project, numbers, passive, open);
  const save = useSetPassive(ws, project);
  // Unticked keys; everything else offered goes along.
  const [skip, setSkip] = useState<ReadonlySet<string>>(new Set());
  const [failed, setFailed] = useState<BulkItemError[] | null>(null);
  const offered = linked.data ?? [];
  const chosen = offered.filter((c) => !skip.has(c.key));

  const close = () => {
    setSkip(new Set());
    setFailed(null);
    onClose();
  };
  const run = () => {
    setFailed(null);
    save.mutate(
      { targets: items, passive, linked: chosen },
      {
        onSuccess: (res) => {
          const n = res.items.length + res.linked.length;
          toast("success", passive ? tps.donePassive(n) : tps.doneActive(n));
          setSkip(new Set());
          onDone?.();
          onClose();
        },
        onError: (err) => {
          if (err instanceof BulkFailedError) setFailed(err.items);
          else toast("error", err instanceof ApiError ? err.message : tps.failed);
        },
      },
    );
  };
  const toggle = (c: PassiveCandidate) => {
    const next = new Set(skip);
    if (next.has(c.key)) next.delete(c.key);
    else next.add(c.key);
    setSkip(next);
  };

  return (
    <Dialog open={open} onClose={close} title={passive ? tps.titlePassive(items.length) : tps.titleActive(items.length)}>
      <div className="text-sm" data-testid="passive-dialog">
        <p className="text-zinc-600 dark:text-zinc-300">{passive ? tps.explainPassive : tps.explainActive}</p>
        <h3 className="mt-4 font-medium">{tps.linked}</h3>
        {linked.isPending ? (
          <p role="status" className="mt-1 text-zinc-500 dark:text-zinc-400">{tps.linkedLoading}</p>
        ) : linked.isError ? (
          <p role="alert" className="mt-1">{tps.linkedFailed}</p>
        ) : offered.length === 0 ? (
          <p className="mt-1 text-zinc-500 dark:text-zinc-400">{tps.linkedNone}</p>
        ) : (
          <>
            <p className="mt-1 text-zinc-500 dark:text-zinc-400">{tps.linkedHint}</p>
            <ul className="mt-2 max-h-64 overflow-y-auto rounded-md ring-1 ring-zinc-200 dark:ring-zinc-800" data-testid="passive-linked">
              {offered.map((c) => (
                <li key={c.key} className="border-b border-zinc-100 last:border-0 dark:border-zinc-800">
                  <label className="flex items-center gap-2 px-3 py-1.5 pointer-coarse:min-h-11">
                    <input type="checkbox" className="size-4 accent-brand-600" checked={!skip.has(c.key)} onChange={() => { toggle(c); }} />
                    <span className="shrink-0 font-mono text-xs">{c.key}</span>
                    <span className="min-w-0 truncate">{c.title}</span>
                    <span className="ml-auto shrink-0 text-xs text-zinc-500 dark:text-zinc-400">{c.project_name}</span>
                  </label>
                </li>
              ))}
            </ul>
          </>
        )}
        {failed && (
          <div role="alert" className="mt-3">
            <ul className="max-h-40 list-disc overflow-y-auto pl-5" data-testid="passive-errors">
              {failed.map((e) => (
                <li key={e.key ?? e.number}>
                  <span className="font-mono">{e.key ?? `${project}-${String(e.number)}`}</span>: {bulkItemText(e)}
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button onClick={close}>{t.cancel}</Button>
        <Button variant="primary" disabled={save.isPending || linked.isPending} onClick={run}>
          {passive ? tps.titlePassive(items.length + chosen.length) : tps.titleActive(items.length + chosen.length)}
        </Button>
      </div>
    </Dialog>
  );
}
