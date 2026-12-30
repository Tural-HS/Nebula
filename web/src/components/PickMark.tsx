import { cn } from "../lib/cn";

/** The round tick of a row or card being picked on a touch screen. */
export function PickMark({ on, className }: { on: boolean; className?: string }) {
  return (
    <span aria-hidden className={cn("grid size-6 shrink-0 place-items-center rounded-full text-sm leading-none font-bold", on ? "bg-brand-600 text-white" : "ring-2 ring-zinc-400 ring-inset dark:ring-zinc-500", className)}>
      {on && "✓"}
    </span>
  );
}
