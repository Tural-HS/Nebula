import type { Band } from "../lib/bands";
import { BAND_CHIP } from "../lib/bands";
import { cn } from "../lib/cn";
import { tf } from "../i18n-formulas";

/** A banded number (ADR-0089): "Orta · 7" on the band's colour (risk level, not the colour name). */
export function BandChip({ band, text, className }: { band: Band; text: string; className?: string }) {
  const label = tf.bandLabels[band] ?? band;
  return (
    <span data-band={band} className={cn("inline-flex max-w-full items-center gap-1 truncate rounded-full px-2 py-0.5 text-xs tabular-nums", BAND_CHIP[band], className)}>
      {label} · {text}
    </span>
  );
}
