// The year switcher at the top of a renewed item (ADR-0074): one tab per
// period of its renewal chain, oldest first, each opening that period's item
// in the same drawer.
import { Link, useSearchParams } from "react-router";

import { usePeriods } from "../api/links";
import { tlg } from "../i18n-ledger";
import { cn } from "../lib/cn";
import { periodLabel } from "../lib/periods";

export function PeriodTabs({ ws, project, n }: { ws: string; project: string; n: number }) {
  const periods = usePeriods(ws, project, n);
  const [params] = useSearchParams();
  const list = periods.data ?? [];
  if (list.length < 2) return null;
  const href = (num: number) => {
    const p = new URLSearchParams(params);
    p.set("item", String(num));
    return `?${p.toString()}`;
  };
  return (
    <nav aria-label={tlg.periods} className="flex flex-wrap gap-1 border-b border-zinc-200 px-4 py-2 md:px-5 dark:border-zinc-800">
      {list.map((p) => (
        <Link
          key={p.number}
          to={href(p.number)}
          aria-current={p.current ? "page" : undefined}
          title={p.open ? tlg.periodOpen : tlg.periodClosed}
          className={cn(
            "rounded-md px-2.5 py-1 text-sm tabular-nums ring-1 pointer-coarse:min-h-11 pointer-coarse:content-center",
            p.current
              ? "bg-brand-600 font-medium text-white ring-brand-600 dark:bg-brand-500 dark:text-zinc-950 dark:ring-brand-500"
              : "text-zinc-700 ring-zinc-300 hover:bg-zinc-50 dark:text-zinc-200 dark:ring-zinc-700 dark:hover:bg-zinc-800",
            !p.open && !p.current && "text-zinc-500 dark:text-zinc-400",
          )}
        >
          {periodLabel(p)}
          {!p.open && <span className="sr-only"> ({tlg.periodClosed})</span>}
        </Link>
      ))}
    </nav>
  );
}
