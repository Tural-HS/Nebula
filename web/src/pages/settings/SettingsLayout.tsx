import { useEffect, useRef, type ReactNode } from "react";
import { NavLink, useParams } from "react-router";

import { useWorkspace } from "../../api/hooks";
import { roleAtLeast } from "../../api/types";
import { Layout } from "../../components/Layout";
import { ErrorState, Spinner } from "../../components/ui";
import { t } from "../../i18n";
import { ta } from "../../i18n-admin";
import { tem } from "../../i18n-email";
import { tmr } from "../../i18n-member-requests";
import { ttk } from "../../i18n-tokens";
import { tw } from "../../i18n-workdays";
import { cn } from "../../lib/cn";

const sections = [
  ["general", ta.nav.general],
  ["calendar", tw.nav],
  ["members", ta.nav.members],
  ["fields", ta.nav.fields],
  ["item-types", ta.nav.itemTypes],
  ["workflows", ta.nav.workflows],
  ["email", tem.nav],
  ["webhooks", ta.nav.webhooks],
  ["api-tokens", ttk.nav],
  ["automations", ta.nav.automations],
  ["request-stats", tmr.stats.nav],
  ["changes", ta.changes.title],
  ["audit", ta.nav.audit],
] as const;

/**
 * Shell for workspace settings. Everything except the member list is
 * admin-only; the API enforces this too, the UI just avoids dead ends.
 */
export function SettingsLayout({ title, adminOnly = true, children }: { title: string; adminOnly?: boolean; children: (ws: string) => ReactNode }) {
  const { ws = "" } = useParams();
  const workspace = useWorkspace(ws);
  const isAdmin = roleAtLeast(workspace.data?.role, "admin");
  // Phones: the sections scroll sideways; bring the open one into view.
  const nav = useRef<HTMLElement>(null);
  useEffect(() => {
    const el = nav.current;
    const open = el?.querySelector<HTMLElement>("[aria-current=page]");
    if (el && open) el.scrollLeft = open.offsetLeft - el.offsetLeft - (el.clientWidth - open.offsetWidth) / 2;
  }, []);
  const base = `/w/${encodeURIComponent(ws)}/settings/`;

  return (
    <Layout
      title={title}
      crumbs={[
        { label: t.workspaces, to: "/" },
        { label: workspace.data?.name ?? ws, to: `/w/${encodeURIComponent(ws)}` },
        { label: ta.settings },
      ]}
    >
      <div className="mx-auto flex max-w-6xl flex-col gap-6 p-4 md:flex-row md:p-6">
        <nav ref={nav} aria-label={ta.settings} className="flex shrink-0 gap-1 overflow-x-auto md:w-48 md:flex-col">
          {sections.map(([slug, label]) => (
            <NavLink
              key={slug}
              to={base + slug}
              className={({ isActive }) =>
                cn(
                  "rounded-md px-3 py-1.5 text-sm whitespace-nowrap pointer-coarse:py-3",
                  isActive ? "bg-brand-50 font-semibold text-brand-800 ring-1 ring-brand-200 dark:bg-brand-950 dark:text-brand-200 dark:ring-brand-900" : "text-zinc-600 hover:bg-zinc-100 dark:text-zinc-400 dark:hover:bg-zinc-900",
                )
              }
            >
              {label}
            </NavLink>
          ))}
        </nav>
        <section className="min-w-0 flex-1">
          <h1 className="mb-4 text-lg font-semibold">{title}</h1>
          {workspace.isPending ? (
            <Spinner />
          ) : workspace.isError ? (
            <ErrorState error={workspace.error} />
          ) : adminOnly && !isAdmin ? (
            <p className="rounded-lg bg-zinc-100 p-4 text-sm text-zinc-600 dark:bg-zinc-900 dark:text-zinc-400">{ta.adminOnly}</p>
          ) : (
            children(ws)
          )}
        </section>
      </div>
    </Layout>
  );
}

/** A bordered card used by every settings screen. With a label it becomes a
 *  named region, so assistive tech (and tests) can address it directly. */
export function Card({ children, className, label }: { children: ReactNode; className?: string; label?: string }) {
  const cls = cn("rounded-xl bg-white p-4 ring-1 ring-zinc-200 dark:bg-zinc-900 dark:ring-zinc-800", className);
  return label ? <section aria-label={label} className={cls}>{children}</section> : <div className={cls}>{children}</div>;
}
