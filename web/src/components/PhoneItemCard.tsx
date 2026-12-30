// The item panel's phone parts (ADR-0155): how much of this month is in, the
// tabs that replace one long page, and the bar of daily actions at the bottom.
import { useId, type ReactNode } from "react";

import { tlg } from "../i18n-ledger";
import { tm } from "../i18n-mobile";
import { cn } from "../lib/cn";
import { CARD_TABS, type CardTab } from "./cardTabs";
import type { Payment } from "../lib/phoneCards";
import { Icon } from "./icons";
import { Button } from "./ui";

/** What is left of this month's payment, in large type. */
export function PayPanel({ pay, money }: { pay: Payment; money: (n: number) => string }) {
  return (
    <section aria-label={tm.card.payment} data-testid="pay-panel" className="rounded-xl bg-zinc-50 p-3 ring-1 ring-zinc-200 dark:bg-zinc-800/50 dark:ring-zinc-700">
      <div className="flex items-end justify-between gap-3 tabular-nums">
        <p className="min-w-0">
          <span className="block text-xs text-zinc-600 dark:text-zinc-300">{tm.card.left}</span>
          <span className="block text-2xl leading-8 font-bold [overflow-wrap:anywhere]">{money(pay.remaining)}</span>
        </p>
        <p className="shrink-0 text-right">
          <span className="block text-xs text-zinc-600 dark:text-zinc-300">{tm.list.paidOf(money(pay.plan - pay.remaining), money(pay.plan))}</span>
          <span className={cn("block text-2xl leading-8 font-bold", pay.paid && "text-emerald-700 dark:text-emerald-300")}>{pay.percent}%</span>
        </p>
      </div>
      <PercentBar percent={pay.percent} className="mt-2" />
    </section>
  );
}

/** Decorative: the percent is always written beside it. */
export function PercentBar({ percent, className }: { percent: number; className?: string }) {
  return (
    <span aria-hidden className={cn("block h-1.5 overflow-hidden rounded-full bg-zinc-950/10 dark:bg-white/15", className)}>
      <span className={cn("block h-full rounded-full", percent >= 100 ? "bg-emerald-600 dark:bg-emerald-400" : "bg-brand-600 dark:bg-brand-300")} style={{ width: `${String(percent)}%` }} />
    </span>
  );
}

/** Every panel stays in the page, so a half-written comment survives a look at another tab. */
export function CardTabs({ tab, onTab, counts, panels }: {
  tab: CardTab; onTab: (t: CardTab) => void; counts: Partial<Record<CardTab, string>>; panels: Record<CardTab, ReactNode>;
}) {
  const base = useId();
  return (
    <>
      <div role="tablist" aria-label={tlg.details} data-card-tabs="" className="flex scroll-mt-16 justify-between gap-2 border-b border-zinc-200 px-4 text-sm dark:border-zinc-700">
        {CARD_TABS.map((x, i) => (
          <button key={x} id={`${base}-tab-${x}`} type="button" role="tab" aria-selected={tab === x} aria-controls={`${base}-panel-${x}`} tabIndex={tab === x ? 0 : -1}
            onClick={() => { onTab(x); }}
            onKeyDown={(e) => {
              const last = CARD_TABS.length - 1;
              const to = e.key === "ArrowRight" ? (i === last ? 0 : i + 1) : e.key === "ArrowLeft" ? (i === 0 ? last : i - 1) : e.key === "Home" ? 0 : e.key === "End" ? last : -1;
              const next = CARD_TABS[to];
              if (!next) return;
              e.preventDefault();
              onTab(next);
              document.getElementById(`${base}-tab-${next}`)?.focus();
            }}
            className={cn("-mb-px min-h-11 border-b-2 font-medium whitespace-nowrap", tab === x ? "border-brand-600 dark:border-brand-400" : "border-transparent text-zinc-600 dark:text-zinc-300")}>
            {tm.card.tab[x]}{counts[x] && <> <span className="text-xs tabular-nums">{counts[x]}</span></>}
          </button>
        ))}
      </div>
      {CARD_TABS.map((x) => (
        <div key={x} role="tabpanel" id={`${base}-panel-${x}`} aria-labelledby={`${base}-tab-${x}`} hidden={tab !== x} 
          // Clear of the fixed header and bar when a field is focused.
          className="min-w-0 space-y-5 p-4 [&_:is(input,select,textarea)]:scroll-my-20">
          {panels[x]}
        </div>
      ))}
    </>
  );
}

/**
 * Call, documents, paid: always within the thumb's reach. Absent actions leave
 * their room to the others; the bar steps aside while the keyboard is open.
 */
export function ActionBar({ callHref, onCall, onDocs, onPay }: {
  callHref: string | null; onCall: () => void; onDocs?: (() => void) | undefined; onPay?: (() => void) | undefined;
}) {
  if (!callHref && !onDocs && !onPay) return null;
  const button = "min-h-12 flex-1 basis-0 gap-2 px-2 text-sm";
  return (
    <div role="toolbar" aria-label={tm.card.actions}
      className="sticky bottom-0 z-10 mt-auto flex in-data-typing:hidden gap-2 border-t border-zinc-200 bg-white px-3 pt-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] dark:border-zinc-700 dark:bg-zinc-900">
      {callHref && (
        <a href={callHref} onClick={onCall}
          className={cn("inline-flex items-center justify-center rounded-md font-medium whitespace-nowrap ring-1 ring-zinc-300 ring-inset focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:outline-none dark:ring-zinc-600", button)}>
          <Icon name="phone" />{tm.list.call}
        </a>
      )}
      {onDocs && <Button className={cn("justify-center", button)} onClick={onDocs}><Icon name="file" />{tm.card.docs}</Button>}
      {onPay && <Button variant="primary" className={cn("justify-center", button)} onClick={onPay}><Icon name="tick" />{tm.list.pay}</Button>}
    </div>
  );
}
