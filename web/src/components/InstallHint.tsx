import { useState } from "react";

import { tpush } from "../i18n-push";
import { dismissHint, hintDismissed, isIos, isStandalone, useInstallPrompt } from "../lib/install";
import { useMediaQuery } from "../lib/responsive";
import { Button } from "./ui";

/** Phones and tablets: a touch screen without a mouse. */
const TOUCH_ONLY = "(hover: none) and (pointer: coarse)";

/** How to put Nebula on the home screen (ADR-0151): on the home page of a
 *  phone, until installed or closed once. */
export function InstallHint() {
  const touch = useMediaQuery(TOUCH_ONLY);
  const install = useInstallPrompt();
  const [hidden, setHidden] = useState(() => hintDismissed() || isStandalone());
  if (!touch || hidden) return null;
  return (
    <section aria-label={tpush.installTitle} className="flex items-start gap-3 rounded-lg border border-brand-200 bg-brand-50 p-3 text-sm dark:border-brand-900 dark:bg-brand-950/40">
      <img src="/logo-mark.png" alt="" className="size-10 shrink-0" />
      <div className="min-w-0 flex-1 space-y-1">
        <p className="font-medium text-zinc-900 dark:text-zinc-100">{tpush.installTitle}</p>
        <p className="text-zinc-600 dark:text-zinc-400">{tpush.installWhy}</p>
        {!install && <p className="text-zinc-700 dark:text-zinc-300">{isIos() ? tpush.iosSteps : tpush.menuSteps}</p>}
        <div className="flex flex-wrap gap-2 pt-1">
          {install && <Button variant="primary" onClick={() => { void install(); }}>{tpush.install}</Button>}
          <Button onClick={() => { dismissHint(); setHidden(true); }}>{tpush.dismiss}</Button>
        </div>
      </div>
    </section>
  );
}
