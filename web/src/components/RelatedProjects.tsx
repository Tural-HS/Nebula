import { Link } from "react-router";

import { useRelatedProjects } from "../api/related";
import { tp } from "../i18n-project";
import { cn } from "../lib/cn";

/**
 * Quick links to the projects that work together with this one (ADR-0122),
 * e.g. REY · MAH · RSK · ETB · RST: one thin row of tabs above the list,
 * the current project marked. Phones show the keys only and scroll the row
 * sideways, so it never takes a second line. Hidden when the project has
 * no related project the viewer can open.
 */
export function RelatedProjects({ ws, project }: { ws: string; project: string }) {
  const related = useRelatedProjects(ws, project);
  const list = related.data ?? [];
  if (list.length < 2) return null;
  return (
    <nav
      aria-label={tp.related.label}
      className="flex items-center gap-1 overflow-x-auto border-b border-zinc-200 bg-white px-3 py-1 text-xs whitespace-nowrap [scrollbar-width:none] md:px-4 dark:border-zinc-800 dark:bg-zinc-900"
    >
      <span aria-hidden className="mr-1 shrink-0 text-zinc-500 max-md:hidden dark:text-zinc-400">{tp.related.label}:</span>
      <ul className="flex items-center gap-1">
        {list.map((p) => (
          <li key={p.key} className="shrink-0">
            <Link
              to={`/w/${encodeURIComponent(ws)}/p/${encodeURIComponent(p.key)}`}
              aria-current={p.current ? "page" : undefined}
              aria-label={`${p.key} — ${p.name}`}
              title={p.name}
              className={cn(
                "inline-flex min-h-6 items-center gap-1 rounded-full px-2 ring-1 ring-zinc-200 hover:bg-zinc-100 pointer-coarse:min-h-8 dark:ring-zinc-700 dark:hover:bg-zinc-800",
                p.current && "bg-brand-50 font-semibold text-brand-800 ring-brand-300 dark:bg-brand-950 dark:text-brand-200 dark:ring-brand-800",
              )}
            >
              <span className="tabular-nums">{p.key}</span>
              <span className="max-w-40 truncate text-zinc-600 max-md:hidden dark:text-zinc-300">{p.name}</span>
              {p.visibility === "private" && <span aria-hidden>🔒</span>}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
