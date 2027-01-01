import { useId, useState } from "react";

import { ApiError } from "../api/client";
import { useSetArrear } from "../api/payments";
import type { Item } from "../api/types";
import { tdb } from "../i18n-debt";
import { cn } from "../lib/cn";
import type { DebtMonth } from "../lib/debt";
import { errorText } from "../lib/errors";
import { formatDate } from "../lib/format";
import { useToast } from "./toast-context";
import { touchField } from "./ui";

/** What is left of a late customer's closed months (ADR-0159): each is corrected on its own, away from this month's balance. */
export function Arrears({ ws, project, item, canEdit, money }: {
  ws: string; project: string; item: Item; canEdit: boolean; money: (n: number) => string;
}) {
  const closed = item.debt?.months.filter((m) => m.closed) ?? [];
  const title = useId();
  if (!item.debt || closed.length === 0) return null;
  return (
    <section aria-labelledby={title} data-testid="arrears" className="rounded-xl bg-red-50 p-3 text-sm ring-1 ring-red-200 dark:bg-red-950/40 dark:ring-red-900">
      <h3 id={title} className="font-semibold">{tdb.closedTitle}</h3>
      <ul className="mt-2 space-y-1.5">
        {closed.map((m) => <Month key={m.day} ws={ws} project={project} n={item.number} month={m} canEdit={canEdit} money={money} />)}
      </ul>
      <p className="mt-2 flex justify-between gap-3 border-t border-red-200 pt-2 font-semibold tabular-nums dark:border-red-900">
        <span>{tdb.total}</span><span>{money(item.debt.total)}</span>
      </p>
      {canEdit && <p className="mt-1.5 text-xs text-zinc-700 dark:text-zinc-300">{tdb.closedHint}</p>}
    </section>
  );
}

function Month({ ws, project, n, month, canEdit, money }: {
  ws: string; project: string; n: number; month: DebtMonth; canEdit: boolean; money: (n: number) => string;
}) {
  const save = useSetArrear(ws, project);
  const toast = useToast();
  const id = useId();
  // null: not being edited, so a change made elsewhere shows.
  const [draft, setDraft] = useState<string | null>(null);
  const commit = () => {
    if (draft === null) return;
    const amount = Number(draft.replace(",", "."));
    if (draft.trim() === "" || !Number.isFinite(amount) || amount < 0 || amount === month.amount) { setDraft(null); return; }
    save.mutate({ n, day: month.day, amount }, {
      onSuccess: () => { toast("success", tdb.saved); },
      onError: (err) => { toast("error", `${tdb.saveFailed}: ${err instanceof ApiError && err.code === "arrear_first_zero" ? tdb.closedHint : errorText(err)}`); },
      onSettled: () => { setDraft(null); },
    });
  };
  return (
    <li className="flex items-center justify-between gap-3 tabular-nums">
      <label htmlFor={canEdit ? id : undefined}>{formatDate(month.day)}{month.partly && <span className="text-zinc-700 dark:text-zinc-300"> · {tdb.partly}</span>}</label>
      {canEdit ? (
        <input
          id={id}
          inputMode="decimal"
          aria-label={tdb.monthOf(formatDate(month.day))}
          value={draft ?? String(month.amount)}
          disabled={save.isPending}
          onChange={(e) => { setDraft(e.target.value); }}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key === "Enter") e.currentTarget.blur();
            if (e.key === "Escape") { e.stopPropagation(); setDraft(null); }
          }}
          className={cn("w-28 rounded-md border border-zinc-300 bg-white px-2 py-1 text-right dark:border-zinc-700 dark:bg-zinc-900", touchField)}
        />
      ) : <span>{money(month.amount)}</span>}
    </li>
  );
}
