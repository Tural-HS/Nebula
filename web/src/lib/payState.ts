import { tc } from "../i18n-calendar";
import type { PayState, WeekEntry } from "./calendarWeek";

/** The colours of a payment state on the calendar's cards. */
export const TONE: Record<PayState, { head: string; border: string }> = {
  paid: { head: "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-200", border: "border-emerald-300 dark:border-emerald-800" },
  partly: { head: "bg-amber-100 text-amber-900 dark:bg-amber-950 dark:text-amber-200", border: "border-amber-400 dark:border-amber-700" },
  late: { head: "bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-200", border: "border-red-300 dark:border-red-800" },
  unpaid: { head: "bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-200", border: "border-red-300 dark:border-red-800" },
  expected: { head: "bg-zinc-100 text-zinc-800 dark:bg-zinc-800 dark:text-zinc-200", border: "border-zinc-300 dark:border-zinc-700" },
  none: { head: "bg-zinc-100 text-zinc-800 dark:bg-zinc-800 dark:text-zinc-200", border: "border-zinc-300 dark:border-zinc-700" },
};

/** The state in words, so it does not hang on colour alone. */
export function stateText(e: WeekEntry): string {
  const late = e.days > 0 ? tc.weekLate(e.days) : "";
  switch (e.state) {
    case "late": return late;
    case "partly": return late ? `${tc.weekState.partly}, ${late}` : tc.weekState.partly;
    case "none": return late ? `${e.status}, ${late}` : e.status;
    default: return tc.weekState[e.state];
  }
}
