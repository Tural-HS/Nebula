import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { tpush } from "../i18n-push";
import { isStandalone } from "../lib/install";
import { askLater, enablePush, pushAskDue, type PushState } from "../lib/push";
import { TOUCH_ONLY, useMediaQuery } from "../lib/responsive";
import { pushKey, usePushState } from "./usePushState";
import { useToast } from "./toast-context";
import { Button, Dialog } from "./ui";

/**
 * Notifications are meant to be on (ADR-0151): a phone or an installed app
 * offers them by itself. The browser's own question needs a tap, so this
 * asks first; "not now" is quiet for a week.
 */
export function PushPrompt({ me }: { me: string }) {
  const touch = useMediaQuery(TOUCH_ONLY);
  const state = usePushState(me);
  const qc = useQueryClient();
  const toast = useToast();
  const [due, setDue] = useState(() => pushAskDue(me));
  const [busy, setBusy] = useState(false);
  if (!due || state !== "off" || !(touch || isStandalone())) return null;

  const later = () => { askLater(); setDue(false); };
  const allow = () => {
    setBusy(true);
    enablePush(me)
      .then((next: PushState) => {
        qc.setQueryData(pushKey(me), next);
        if (next === "on") toast("success", tpush.enabled);
        else if (next === "denied") toast("error", tpush.denied);
        else if (next === "unsupported") toast("error", tpush.failed);
        else askLater();
      })
      .catch((err: unknown) => {
        console.error("push", err);
        askLater();
        toast("error", tpush.failed);
      })
      .finally(() => { setBusy(false); setDue(false); });
  };

  return (
    <Dialog open onClose={later} title={tpush.askTitle} variant="sheet">
      <p className="text-sm text-zinc-600 dark:text-zinc-400">{tpush.askWhy}</p>
      <div className="mt-4 flex flex-col gap-2">
        <Button variant="primary" className="w-full" disabled={busy} onClick={allow}>{tpush.on}</Button>
        <Button variant="ghost" className="w-full" disabled={busy} onClick={later}>{tpush.later}</Button>
      </div>
    </Dialog>
  );
}
