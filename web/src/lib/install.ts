// Installing the web app on a phone (ADR-0151).
import { useSyncExternalStore } from "react";

/** Chrome's install event (not in TypeScript's DOM types: not a standard). */
interface InstallPromptEvent extends Event {
  prompt: () => Promise<unknown>;
}

let promptEvent: InstallPromptEvent | null = null;
const listeners = new Set<() => void>();
const set = (e: InstallPromptEvent | null) => {
  promptEvent = e;
  for (const l of listeners) l();
};

/** Call before the app renders: the browser offers the event only once. */
export function watchInstallPrompt(): void {
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault(); // our own button instead of the browser's bar
    set(e as InstallPromptEvent);
  });
  window.addEventListener("appinstalled", () => { set(null); });
}

/** The browser's install dialog, or null where the person has to use a menu. */
export function useInstallPrompt(): (() => Promise<void>) | null {
  const event = useSyncExternalStore((l) => {
    listeners.add(l);
    return () => { listeners.delete(l); };
  }, () => promptEvent, () => null);
  if (!event) return null;
  return async () => {
    set(null); // an event can be used once
    await event.prompt();
  };
}

/** Opened from the home screen, not in a browser tab. */
export function isStandalone(): boolean {
  return window.matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
}

/** iPhone or iPad; an iPad reports itself as a Mac, but with touch. */
export function isIos(nav: Pick<Navigator, "userAgent" | "maxTouchPoints"> = navigator): boolean {
  return /iPhone|iPad|iPod/.test(nav.userAgent) || (nav.userAgent.includes("Macintosh") && nav.maxTouchPoints > 1);
}

const DISMISSED_KEY = "nebula.installHint";

export function hintDismissed(): boolean {
  try {
    return localStorage.getItem(DISMISSED_KEY) !== null;
  } catch {
    return true; // storage blocked: it could never be closed for good
  }
}

export function dismissHint(): void {
  try {
    localStorage.setItem(DISMISSED_KEY, "1");
  } catch {
    // storage blocked: the hint is not shown at all then
  }
}
