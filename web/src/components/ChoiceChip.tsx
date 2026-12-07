import type { CSSProperties } from "react";

import { cn } from "../lib/cn";

/**
 * A choice with a colour as a tinted chip (ADR-0072): a wash of the colour
 * behind a darker (dark mode: lighter) shade of it, so any hex stays
 * readable in both themes.
 */
export function ChoiceChip({ color, text, className }: { color: string; text: string; className?: string }) {
  return (
    <span data-choice-color={color} style={{ "--chip": color } as CSSProperties}
      className={cn("rounded px-1.5 py-0.5 text-xs font-medium bg-[color-mix(in_srgb,var(--chip)_18%,transparent)] text-[color-mix(in_srgb,var(--chip)_65%,black)] dark:bg-[color-mix(in_srgb,var(--chip)_30%,transparent)] dark:text-[color-mix(in_srgb,var(--chip)_45%,white)]", className)}>
      {text}
    </span>
  );
}
