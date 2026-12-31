import { useEffect, useId, useState, type HTMLAttributes, type ReactNode } from "react";
import { createPortal } from "react-dom";

import { tdb } from "../i18n-debt";
import type { Debt } from "../lib/debt";
import { formatDate } from "../lib/format";

const WIDTH = 256;

/**
 * Explains a late customer's debt month by month in a note beside whatever it
 * wraps, on hover and keyboard focus (ADR-0157). A tap still does what the
 * wrapped control does: on touch the months are counted next to the amount.
 */
export function DebtHint({ debt, money, children, ...rest }: {
  debt: Debt | null; money: (n: number) => string; children: ReactNode;
} & HTMLAttributes<HTMLSpanElement>) {
  const id = useId();
  const [at, setAt] = useState<{ left: number; top?: number; bottom?: number } | null>(null);
  const open = debt !== null && at !== null;
  useEffect(() => {
    if (!open) return;
    const close = () => { setAt(null); };
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") close(); };
    // The note is placed once: a scroll would leave it behind.
    window.addEventListener("scroll", close, true);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);
  if (!debt) return <span {...rest}>{children}</span>;
  const show = (el: HTMLElement) => {
    const r = el.getBoundingClientRect();
    const left = Math.max(8, Math.min(r.left, window.innerWidth - WIDTH - 8));
    // Below, or above when the lower half has less room.
    setAt(r.bottom > window.innerHeight / 2 ? { left, bottom: window.innerHeight - r.top + 6 } : { left, top: r.bottom + 6 });
  };
  const hide = () => { setAt(null); };
  return (
    <span
      {...rest}
      aria-describedby={open ? id : undefined}
      onPointerEnter={(e) => { if (e.pointerType !== "touch") show(e.currentTarget); }}
      onPointerLeave={hide}
      onPointerDown={hide}
      onFocus={(e) => { if (e.target.matches(":focus-visible")) show(e.currentTarget); }}
      onBlur={hide}
    >
      {children}
      {open && createPortal(
        <div
          id={id}
          role="tooltip"
          style={{ ...at, width: WIDTH }}
          className="pointer-events-none fixed z-50 rounded-lg bg-white p-3 text-left text-xs font-normal text-zinc-900 shadow-lg ring-1 ring-zinc-300 dark:bg-zinc-900 dark:text-zinc-100 dark:ring-zinc-600"
        >
          <p className="font-semibold">{tdb.title(debt.months.length)}</p>
          <ul className="mt-1.5 space-y-1 tabular-nums">
            {debt.months.map((m) => (
              <li key={m.day} className="flex justify-between gap-3">
                <span>{formatDate(m.day)}{m.partly && <span className="text-zinc-600 dark:text-zinc-400"> · {tdb.partly}</span>}</span>
                <span>{money(m.amount)}</span>
              </li>
            ))}
          </ul>
          <p className="mt-1.5 flex justify-between gap-3 border-t border-zinc-200 pt-1.5 font-semibold tabular-nums dark:border-zinc-700">
            <span>{tdb.total}</span><span>{money(debt.total)}</span>
          </p>
        </div>,
        document.body,
      )}
    </span>
  );
}
