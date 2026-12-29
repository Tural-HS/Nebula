import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

import { useAuth } from "../auth/context";
import { canAddPasskey } from "../auth/passkey";
import { tpk } from "../i18n-passkey";
import { useToast } from "./toast-context";

/** Account menu entry: adds this device for Face ID / fingerprint sign-in
 *  (ADR-0152). Hidden where the device cannot do it. */
export function AddPasskey() {
  const { addPasskey } = useAuth();
  const able = useQuery({ queryKey: ["passkey", "able"], queryFn: canAddPasskey, staleTime: Infinity }).data;
  if (!able) return null;
  return (
    <button type="button" className="flex cursor-pointer items-start gap-2 rounded-md py-1.5 text-left hover:underline pointer-coarse:min-h-11" onClick={() => void addPasskey()}>
      <span aria-hidden>🔑</span>
      <span>
        {tpk.add}
        <span className="block max-w-56 text-xs text-zinc-600 dark:text-zinc-400">{tpk.hint}</span>
      </span>
    </button>
  );
}

/** Says once how adding the device ended, after Keycloak sent the person back. */
export function PasskeyResultToast() {
  const { passkeyResult } = useAuth();
  const toast = useToast();
  const said = useRef(false);
  useEffect(() => {
    if (!passkeyResult || said.current) return;
    said.current = true;
    if (passkeyResult === "added") toast("success", tpk.added);
    else toast("error", tpk.failed);
  }, [passkeyResult, toast]);
  return null;
}
