import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { useMe } from "../api/hooks";
import { tpush } from "../i18n-push";
import { cn } from "../lib/cn";
import { enablePush, turnOffPush, type PushState } from "../lib/push";
import { useToast } from "./toast-context";
import { Button } from "./ui";
import { pushKey, usePushState } from "./usePushState";

/**
 * "Notifications on this device" at the foot of the bell and in the account
 * menu (ADR-0151). Nothing is asked until the person taps the button;
 * PushPrompt offers it by itself.
 */
export function PushSettings({ className }: { className?: string }) {
  const me = useMe().data?.id;
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const key = pushKey(me);
  const state = usePushState(me);

  if (!me || !state) return null;

  const run = (action: () => Promise<PushState>) => {
    setBusy(true);
    action()
      .then((next) => {
        qc.setQueryData(key, next);
        if (next === "on") toast("success", tpush.enabled);
        if (next === "unsupported") toast("error", tpush.failed);
      })
      .catch((err: unknown) => {
        console.error("push", err);
        toast("error", tpush.failed);
        void qc.invalidateQueries({ queryKey: key });
      })
      .finally(() => { setBusy(false); });
  };

  return (
    <div className={cn("flex items-center gap-3 border-t border-zinc-200 px-3 py-2 text-xs text-zinc-600 dark:border-zinc-800 dark:text-zinc-400", className)} data-push={state}>
      <div className="min-w-0 flex-1">
        <p className="font-medium text-zinc-800 dark:text-zinc-200">{tpush.label}</p>
        <p>{state === "install" ? `${tpush.iosFirst} ${tpush.iosSteps}` : state === "denied" ? tpush.denied : state === "unsupported" ? tpush.unsupported : tpush.hint}</p>
      </div>
      {state === "off" && (
        <Button variant="primary" disabled={busy} onClick={() => { run(() => enablePush(me)); }}>{tpush.on}</Button>
      )}
      {state === "on" && (
        <Button disabled={busy} onClick={() => { run(async () => { await turnOffPush(me); return "off"; }); }}>{tpush.off}</Button>
      )}
    </div>
  );
}
