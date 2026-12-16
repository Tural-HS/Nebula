import { createContext, use } from "react";

/** success: a saved change; info: something that happened elsewhere (an
 * incoming notification, with a chime); request: a colleague's request
 * (ADR-0119, its own look and sound); error: a failure. */
export type Kind = "success" | "info" | "request" | "error";

/** An optional button in a success toast, e.g. "Geri qaytar" after a one-click edit. */
export interface ToastAction {
  label: string;
  run: () => void;
  /** How long the toast stays (ms); default 8 s. */
  ttlMs?: number | undefined;
}

export const ToastContext = createContext<(kind: Kind, text: string, action?: ToastAction) => void>(() => undefined);

export function useToast() {
  return use(ToastContext);
}
