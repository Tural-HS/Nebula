// A stable colour per project key for the related-projects strip (ADR-0122):
// the same project gets the same colour on every page and for every user,
// with no setting to keep. Classes are spelled out so Tailwind keeps them.

export interface ProjectColor {
  /** Chip background, text and ring, light and dark. */
  chip: string;
  /** The small dot before the key. */
  dot: string;
}

export const PROJECT_COLORS: readonly ProjectColor[] = [
  {
    chip: "bg-sky-50 text-sky-800 ring-sky-200 hover:bg-sky-100 dark:bg-sky-950 dark:text-sky-200 dark:ring-sky-800 dark:hover:bg-sky-900",
    dot: "bg-sky-500",
  },
  {
    chip: "bg-amber-50 text-amber-800 ring-amber-200 hover:bg-amber-100 dark:bg-amber-950 dark:text-amber-200 dark:ring-amber-800 dark:hover:bg-amber-900",
    dot: "bg-amber-500",
  },
  {
    chip: "bg-rose-50 text-rose-800 ring-rose-200 hover:bg-rose-100 dark:bg-rose-950 dark:text-rose-200 dark:ring-rose-800 dark:hover:bg-rose-900",
    dot: "bg-rose-500",
  },
  {
    chip: "bg-violet-50 text-violet-800 ring-violet-200 hover:bg-violet-100 dark:bg-violet-950 dark:text-violet-200 dark:ring-violet-800 dark:hover:bg-violet-900",
    dot: "bg-violet-500",
  },
  {
    chip: "bg-emerald-50 text-emerald-800 ring-emerald-200 hover:bg-emerald-100 dark:bg-emerald-950 dark:text-emerald-200 dark:ring-emerald-800 dark:hover:bg-emerald-900",
    dot: "bg-emerald-500",
  },
  {
    chip: "bg-orange-50 text-orange-800 ring-orange-200 hover:bg-orange-100 dark:bg-orange-950 dark:text-orange-200 dark:ring-orange-800 dark:hover:bg-orange-900",
    dot: "bg-orange-500",
  },
  {
    chip: "bg-teal-50 text-teal-800 ring-teal-200 hover:bg-teal-100 dark:bg-teal-950 dark:text-teal-200 dark:ring-teal-800 dark:hover:bg-teal-900",
    dot: "bg-teal-500",
  },
  {
    chip: "bg-fuchsia-50 text-fuchsia-800 ring-fuchsia-200 hover:bg-fuchsia-100 dark:bg-fuchsia-950 dark:text-fuchsia-200 dark:ring-fuchsia-800 dark:hover:bg-fuchsia-900",
    dot: "bg-fuchsia-500",
  },
  {
    chip: "bg-indigo-50 text-indigo-800 ring-indigo-200 hover:bg-indigo-100 dark:bg-indigo-950 dark:text-indigo-200 dark:ring-indigo-800 dark:hover:bg-indigo-900",
    dot: "bg-indigo-500",
  },
  {
    chip: "bg-lime-50 text-lime-800 ring-lime-200 hover:bg-lime-100 dark:bg-lime-950 dark:text-lime-200 dark:ring-lime-800 dark:hover:bg-lime-900",
    dot: "bg-lime-600",
  },
];

const NEUTRAL: ProjectColor = {
  chip: "bg-zinc-50 text-zinc-800 ring-zinc-200 hover:bg-zinc-100 dark:bg-zinc-900 dark:text-zinc-200 dark:ring-zinc-700 dark:hover:bg-zinc-800",
  dot: "bg-zinc-400",
};

/** FNV-1a over the key's UTF-16 units: cheap, stable across sessions. */
export function projectColor(key: string): ProjectColor {
  let h = 0x811c9dc5;
  for (let i = 0; i < key.length; i++) {
    h ^= key.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  // The index is always in range; the fallback only satisfies the type checker.
  return PROJECT_COLORS[h % PROJECT_COLORS.length] ?? NEUTRAL;
}
