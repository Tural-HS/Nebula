import { useCallback, useState, type ReactNode } from "react";

import { t } from "../i18n";
import { ToastContext, type Kind, type ToastAction } from "./toast-context";

interface Toast {
  id: number;
  kind: Kind;
  text: string;
  action?: ToastAction | undefined;
}

let nextId = 1;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const dismiss = useCallback((id: number) => {
    setToasts((ts) => ts.filter((x) => x.id !== id));
  }, []);
  const push = useCallback((kind: Kind, text: string, action?: ToastAction) => {
    const id = nextId++;
    setToasts((ts) => [...ts.slice(-3), { id, kind, text, action }]);
    // Errors stay until dismissed (WCAG 2.2.1): a failed save must not vanish
    // before a slow reader or a screen-magnifier user has found it. A toast
    // with an action (undo) stays longer, so the button can be reached.
    // A request from a colleague (ADR-0119) waits longest: it asks for an answer.
    if (kind !== "error") setTimeout(() => { dismiss(id); }, kind === "request" ? 30_000 : kind === "info" ? 10_000 : action ? (action.ttlMs ?? 8000) : 3000);
  }, [dismiss]);
  return (
    <ToastContext value={push}>
      {children}
      {/* No aria-live on the stack: each toast carries its own role, and a
          role=alert nested in a live region was announced twice or not at all. */}
      {/* At the top right, under the header's bell: notices and errors are
          where the eye is, not under the table's last rows, and they do not
          cover the page's title and tools. Centred on phones. */}
      <div className="pointer-events-none fixed top-[calc(3.5rem+env(safe-area-inset-top))] right-4 left-4 z-50 flex flex-col items-center gap-2 sm:left-auto sm:items-end">
        {toasts.map((x) =>
          x.kind === "error" ? (
            <div key={x.id} role="alert" className="pointer-events-auto flex max-w-md items-start gap-2 rounded-lg bg-red-600 py-2.5 pr-2 pl-4 text-sm text-white shadow-lg motion-safe:animate-[toast-in_180ms_ease-out]">
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{x.text}</span>
              <button
                type="button"
                aria-label={t.close}
                title={t.close}
                onClick={() => { dismiss(x.id); }}
                className="-my-1 shrink-0 rounded px-1.5 text-base leading-6 hover:bg-red-700 focus-visible:outline-white pointer-coarse:min-h-11 pointer-coarse:min-w-11"
              >
                <span aria-hidden>✕</span>
              </button>
            </div>
          ) : (
            <div
              key={x.id}
              role="status"
              data-kind={x.kind}
              className={
                x.kind === "request"
                  ? "pointer-events-auto flex max-w-md items-center gap-3 rounded-lg border-l-4 border-amber-500 bg-amber-50 px-4 py-3 text-sm text-amber-950 shadow-xl ring-1 ring-amber-300 motion-safe:animate-[toast-in_180ms_ease-out] dark:bg-amber-950 dark:text-amber-50 dark:ring-amber-700"
                  : x.kind === "info"
                  ? "pointer-events-auto flex max-w-md items-center gap-3 rounded-lg bg-brand-700 px-4 py-3 text-sm text-white shadow-xl ring-1 ring-brand-900/20 motion-safe:animate-[toast-in_180ms_ease-out]"
                  : "pointer-events-auto flex max-w-sm items-center gap-3 rounded-lg bg-zinc-900 px-4 py-2.5 text-sm text-white shadow-lg motion-safe:animate-[toast-in_180ms_ease-out] dark:bg-zinc-100 dark:text-zinc-900"
              }
            >
              {x.kind === "info" && <span aria-hidden className="text-base">🔔</span>}
              {x.kind === "request" && <span aria-hidden className="text-base">📨</span>}
              <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{x.text}</span>
              {x.action && (
                <button
                  type="button"
                  onClick={() => { x.action?.run(); dismiss(x.id); }}
                  className={
                    x.kind === "request"
                      ? "-my-1 shrink-0 rounded bg-amber-600 px-2.5 py-1 font-semibold text-white hover:bg-amber-700 focus-visible:outline-amber-700 pointer-coarse:min-h-11"
                      : x.kind === "info"
                      ? "-my-1 shrink-0 rounded bg-white/15 px-2.5 py-1 font-semibold text-white hover:bg-white/25 focus-visible:outline-white pointer-coarse:min-h-11"
                      : "-my-1 shrink-0 rounded px-2 py-1 font-semibold text-brand-300 underline-offset-2 hover:underline focus-visible:outline-white pointer-coarse:min-h-11 dark:text-brand-700"
                  }
                >
                  {x.action.label}
                </button>
              )}
            </div>
          ),
        )}
      </div>
    </ToastContext>
  );
}
