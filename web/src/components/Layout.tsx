import { useEffect, type ReactNode } from "react";
import { Link, useParams, useSearchParams } from "react-router";

import { useAuth } from "../auth/context";
import { useMyRequestsUnseen } from "../api/forms";
import { useMemberRequestCounts } from "../api/memberRequests";
import { useMe } from "../api/hooks";
import { t } from "../i18n";
import { tab } from "../i18n-absences";
import { tf } from "../i18n-forms";
import { tth } from "../i18n-theme";
import { cn } from "../lib/cn";
import { GlobalSearch } from "./GlobalSearch";
import { AbsenceBanner } from "./Absence";
import { ArchivedWorkspaceBanner } from "./Lifecycle";
import { Icon } from "./icons";
import { LanguageMenu } from "./LanguageMenu";
import { NotificationBell } from "./NotificationBell";
import { AddPasskey } from "./Passkey";
import { PushSettings } from "./PushSettings";
import { ProjectSwitcher } from "./ProjectSwitcher";
import { ThemeMenu } from "./ThemeMenu";
import { Popover } from "../pages/ViewTools";
import { Avatar, Button } from "./ui";

export interface Crumb {
  label: string;
  to?: string;
  /** A project crumb: a menu to jump to the workspace's other projects. */
  switcher?: { ws: string; project: string; suffix?: string };
}

export function Layout({ crumbs, title, actions, children }: {
  crumbs: Crumb[];
  /** The browser tab's name when the last crumb is too general. */
  title?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const { logout } = useAuth();
  const me = useMe();
  // Form submissions with news (ADR-0032) plus member requests not opened
  // yet and answers not read yet (ADR-0119).
  const requestCounts = useMemberRequestCounts().data;
  const unseen = (useMyRequestsUnseen().data ?? 0) + (requestCounts?.inbox_unseen ?? 0) + (requestCounts?.sent_unseen ?? 0);
  // Absences are per workspace (ADR-0042): the menu entry exists inside one.
  const { ws = "", project = "" } = useParams();
  const absenceLink = ws ? `/w/${encodeURIComponent(ws)}/absence` : "";
  // Every tab, bookmark and history entry says what it is. An open card adds
  // its key only: its title is a customer's name.
  const item = useSearchParams()[0].get("item");
  const page = title ?? crumbs.at(-1)?.label ?? "";
  const tabTitle = [project && item ? `${project}-${item}` : "", page, t.appName].filter(Boolean).join(" · ");
  useEffect(() => { document.title = tabTitle; }, [tabTitle]);
  return (
    <div className="flex h-full flex-col">
      {/* WCAG 2.4.1: keyboard users skip the header (search, menus) to the page. */}
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-white focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:shadow-lg focus:ring-2 focus:ring-brand-500 dark:focus:bg-zinc-900">
        {t.skipToContent}
      </a>
      {/* Phones (ADR-0019): no app name, avatar or upper crumbs, so the
          header fits 375 px; safe-area padding clears notches in landscape. */}
      <header className="flex min-h-12 shrink-0 items-center gap-2 border-b max-sm:flex-wrap max-sm:gap-y-0 border-zinc-200 bg-white pt-[env(safe-area-inset-top)] max-sm:pt-[max(0.25rem,env(safe-area-inset-top))] pr-[max(0.75rem,env(safe-area-inset-right))] pl-[max(0.75rem,env(safe-area-inset-left))] sm:gap-3 sm:pr-[max(1rem,env(safe-area-inset-right))] sm:pl-[max(1rem,env(safe-area-inset-left))] dark:border-zinc-800 dark:bg-zinc-900">
        <Link to="/" aria-label={t.appName} className="flex shrink-0 items-center gap-2 font-semibold text-brand-900 dark:text-zinc-50">
          <img src="/logo-mark.png" alt="" className="size-7" />
          <span className="hidden sm:inline">{t.appName}</span>
        </Link>
        {/* Phones: the crumbs take their own line under the buttons, so the page
            name is never squeezed to nothing (320 px, long translations). */}
        <nav aria-label={t.breadcrumb} className="flex min-w-0 items-center gap-1.5 text-sm text-zinc-500 max-sm:order-last max-sm:basis-full max-sm:pb-2 dark:text-zinc-400">
          {crumbs.map((c, i) => (
            <span key={`${c.label}-${String(i)}`} className={cn("flex min-w-0 items-center gap-1.5", i < crumbs.length - 2 && "max-2xl:hidden")}>
              {/* Phones: the crumbs start their own line, so the first one has no separator. */}
              <span aria-hidden className={cn(i === Math.max(0, crumbs.length - 2) && "max-sm:hidden")}>/</span>
              {c.switcher && !c.to ? (
                <ProjectSwitcher ws={c.switcher.ws} current={c.switcher.project} label={c.label} />
              ) : c.to ? (
                <Link to={c.to} className="truncate hover:text-zinc-900 dark:hover:text-zinc-100">
                  {c.label}
                </Link>
              ) : (
                <span className="truncate font-medium text-zinc-900 dark:text-zinc-100" aria-current="page">
                  {c.label}
                </span>
              )}
              {c.switcher && c.to && <ProjectSwitcher ws={c.switcher.ws} current={c.switcher.project} label="" {...(c.switcher.suffix ? { suffix: c.switcher.suffix } : {})} />}
            </span>
          ))}
        </nav>
        <div className="ml-auto flex shrink-0 items-center gap-2 max-sm:gap-1">
          {actions}
          <GlobalSearch />
          {/* Requesters follow their intake-form submissions here (ADR-0032).
              Labels (this one and the user's name) only from xl: below that the
              header with project actions overflows a 1024 px tablet. */}
          <Link
            to="/requests"
            aria-label={unseen > 0 ? `${tf.myRequests}: ${tf.unseen(unseen)}` : tf.myRequests}
            className="relative inline-flex items-center gap-1 rounded-md px-2 py-1.5 text-sm text-zinc-700 hover:bg-zinc-100 max-sm:hidden pointer-coarse:min-h-11 dark:text-zinc-300 dark:hover:bg-zinc-800"
          >
            <Icon name="mail" />
            <span className="hidden xl:inline">{tf.myRequests}</span>
            {unseen > 0 && (
              <span aria-hidden className="absolute -top-0.5 -right-0.5 min-w-4 rounded-full bg-brand-600 px-1 text-center text-2xs leading-4 font-semibold text-white">
                {unseen > 99 ? "99+" : unseen}
              </span>
            )}
          </Link>
          <NotificationBell />
          <LanguageMenu className="max-sm:hidden" />
          {/* Only from xl: a 1024 px tablet header is full (ADR-0019); smaller screens pick it on the workspace list. */}
          <ThemeMenu className="max-xl:hidden" />
          {me.data && (
            <span className="max-sm:hidden">
              <Popover
                align="right"
                summaryLabel={`${t.account}: ${me.data.display_name}`}
                label={
                  <>
                    <Avatar name={me.data.display_name} />
                    <span className="hidden whitespace-nowrap xl:inline">{me.data.display_name}</span>
                  </>
                }
              >
                <div className="flex flex-col gap-2">
                  <p className="font-medium [overflow-wrap:anywhere]">{me.data.display_name}</p>
                  {absenceLink && (
                    <Link to={absenceLink} className="inline-flex items-center gap-2 rounded-md py-1.5 hover:underline">
                      <Icon name="away" />
                      {tab.nav}
                    </Link>
                  )}
                  <PushSettings className="rounded-md border px-2" />
                <AddPasskey />
                  {/* Below xl the header has no room for the theme picker (ADR-0019): it lives here. */}
                  <label className="flex flex-col gap-1 text-xs text-zinc-600 xl:hidden dark:text-zinc-400">
                    {tth.theme}
                    <ThemeMenu labelled />
                  </label>
                </div>
              </Popover>
            </span>
          )}
          <Button variant="ghost" className="max-sm:hidden" onClick={() => void logout()}>
            {t.signOut}
          </Button>
          {/* Phones (320 px): requests, language, theme and sign-out share one
              account menu, so the header keeps the page title visible. */}
          <span className="sm:hidden">
            <Popover
              plain
              align="right"
              summaryLabel={unseen > 0 ? `${t.account}: ${tf.unseen(unseen)}` : t.account}
              label={me.data ? <Avatar name={me.data.display_name} /> : <span aria-hidden>👤</span>}
            >
              <div className="flex flex-col gap-3">
                {me.data && <p className="font-medium [overflow-wrap:anywhere]">{me.data.display_name}</p>}
                <div className="flex flex-col">
                  <Link to="/requests" className="inline-flex items-center gap-2 rounded-md py-1.5 hover:underline pointer-coarse:min-h-11">
                    <Icon name="mail" />
                    {tf.myRequests}
                    {unseen > 0 && <span className="rounded-full bg-brand-600 px-1.5 text-2xs font-semibold text-white">{tf.unseen(unseen)}</span>}
                  </Link>
                  {absenceLink && (
                    <Link to={absenceLink} className="inline-flex items-center gap-2 rounded-md py-1.5 hover:underline pointer-coarse:min-h-11">
                      <Icon name="away" />
                      {tab.nav}
                    </Link>
                  )}
                </div>
                <PushSettings className="rounded-md border px-2" />
                <AddPasskey />
                <LanguageMenu />
                <ThemeMenu labelled />
                <Button className="self-start" onClick={() => void logout()}>
                  {t.signOut}
                </Button>
              </div>
            </Popover>
          </span>
        </div>
      </header>
      {/* The logo's navy → blue → teal gradient as a hairline under the header (ADR-0047); follows the workspace accent. */}
      <div aria-hidden className="h-0.5 shrink-0 bg-linear-to-r from-brand-900 via-brand-600 to-brand-400" />
      <ArchivedWorkspaceBanner />
      <AbsenceBanner />
      <main id="main" tabIndex={-1} className="min-h-0 flex-1">{children}</main>
    </div>
  );
}
