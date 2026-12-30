// Line icons in the text colour. Emoji look different on every phone and
// ignore the theme, so controls use these instead.
import type { ReactNode } from "react";

import { cn } from "../lib/cn";

const PATHS = {
  list: <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />,
  board: <path d="M4 4h4.5v16H4zM15.5 4H20v10h-4.5zM9.75 4h4.5v7h-4.5z" />,
  calendar: <path d="M4 6h16v14H4zM4 10.5h16M8 3.5V8M16 3.5V8" />,
  clock: <><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></>,
  mail: <path d="M3.5 6h17v12h-17zM4 6.5l8 6.5 8-6.5" />,
  away: <><circle cx="12" cy="12" r="4" /><path d="M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M18.4 5.6 17 7M7 17l-1.4 1.4" /></>,
  chart: <path d="M4 20h16M7 20v-7M12 20V5M17 20v-11" />,
  eye: <><path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12Z" /><circle cx="12" cy="12" r="2.75" /></>,
  sound: <path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM15.5 9a4.2 4.2 0 0 1 0 6M18 6.5a8 8 0 0 1 0 11" />,
  muted: <path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM16 9.5l5 5M21 9.5l-5 5" />,
  check: <><circle cx="12" cy="12" r="8.5" /><path d="m8.5 12.2 2.4 2.4 4.6-5" /></>,
  user: <><circle cx="12" cy="8" r="3.75" /><path d="M4.5 20c.9-3.9 3.9-5.5 7.5-5.5s6.6 1.6 7.5 5.5" /></>,
  edit: <path d="M4 20l.8-3.8L16 5l3 3L7.8 19.2zM13.5 7.5l3 3" />,
  phone: <path d="M6.5 3.5h3l1.5 4-2 1.6a12 12 0 0 0 5.9 5.9l1.6-2 4 1.5v3a2 2 0 0 1-2.2 2A16.5 16.5 0 0 1 4.5 5.7a2 2 0 0 1 2-2.2Z" />,
  file: <path d="M6 3.5h8l4 4v13H6zM14 3.5v4h4" />,
  tick: <path d="m5 12.5 4.5 4.5L19 7.5" />,
  up: <path d="m6 14.5 6-6 6 6" />,
  down: <path d="m6 9.5 6 6 6-6" />,
  open: <path d="M9 5h10v10M19 5 6 18" />,
  more: <path d="M5 12h.01M12 12h.01M19 12h.01" />,
  settings: <><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></>,
} satisfies Record<string, ReactNode>;

export type IconName = keyof typeof PATHS;

export function Icon({ name, className = "size-5" }: { name: IconName; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className={cn("shrink-0", className)}>
      {PATHS[name]}
    </svg>
  );
}
