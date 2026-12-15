import { tps } from "../i18n-passive";
import { cn } from "../lib/cn";

/** Marks a passive item (ADR-0131) in lists and on its card. */
export function PassiveBadge({ className, title }: { className?: string; title?: string }) {
  return (
    <span
      data-testid="passive-badge"
      title={title ?? tps.badgeTitle}
      className={cn("shrink-0 rounded-sm bg-zinc-200 px-1.5 py-px text-2xs font-medium text-zinc-700 dark:bg-zinc-700 dark:text-zinc-200", className)}
    >
      {tps.badge}
    </span>
  );
}
