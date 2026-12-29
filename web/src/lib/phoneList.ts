import { useSyncExternalStore } from "react";

// How a phone shows a project's list (ADR-0153): cards, or the wide table.
// A per-browser choice like the table density (ADR-0048), not a view setting.
export type PhoneList = "cards" | "table";

export const PHONE_LIST_KEY = "nebula.phoneList";
const listeners = new Set<() => void>();

function read(): PhoneList {
  try {
    return localStorage.getItem(PHONE_LIST_KEY) === "table" ? "table" : "cards";
  } catch {
    return "cards"; // storage blocked (private mode, policy)
  }
}

let current: PhoneList | null = null;

export function setPhoneList(v: PhoneList): void {
  try {
    localStorage.setItem(PHONE_LIST_KEY, v);
  } catch {
    // Not persisted; still applied for this page via the listeners.
  }
  current = v;
  for (const l of listeners) l();
}

export function usePhoneList(): PhoneList {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => { listeners.delete(cb); };
    },
    () => (current ??= read()),
    () => "cards",
  );
}
