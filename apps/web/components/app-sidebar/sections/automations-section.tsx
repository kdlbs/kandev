"use client";

import { useTranslation } from "react-i18next";
import { IconBolt, IconListDetails, IconLoader2, IconPlus } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { buildAutomationRows } from "@/components/runs/automation-rows";
import { automationRunPresentation } from "@/components/runs/automation-run-presentation";
import type { AutomationRow } from "@/components/runs/automation-rows";
import { AUTOMATIONS_HREF } from "@/components/runs/runs-view";
import { usePathname } from "@/lib/routing/client-router";
import { useNow } from "@/hooks/use-now";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import { cn, formatRelativeTime } from "@/lib/utils";
import type { Automation, AutomationSummary } from "@/lib/types/automation";
import {
  APP_SIDEBAR_SECTION_IDS,
  SIDEBAR_ITEM_ACTIVE,
  SIDEBAR_ITEM_INACTIVE,
} from "../app-sidebar-constants";
import { shortcutActivityLabel } from "../shortcut-activity-indicator";
import { AppSidebarSection } from "../app-sidebar-section";

function OpenAutomationsLink({ active }: { active: boolean }) {
  const { t } = useTranslation();
  return (
    <Link
      href={AUTOMATIONS_HREF}
      aria-current={active ? "page" : undefined}
      data-testid="automations-all-runs"
      className={cn(
        "flex min-h-8 items-center gap-2.5 px-2.5 py-1.5 [@media(pointer:coarse)]:min-h-11 text-[13px] font-medium rounded-md cursor-pointer",
        active ? SIDEBAR_ITEM_ACTIVE : SIDEBAR_ITEM_INACTIVE,
      )}
    >
      <IconListDetails className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span className="flex-1 truncate">{t("automations:openAutomations")}</span>
    </Link>
  );
}

/** Set while activity is not known, so a row never repeats a status that may be stale. */
type UnavailableActivity = { loading: boolean; error: boolean };

/** Newest outcome and age share one run; activity retains running/paused priority. */
function AutomationRowLink({
  row,
  active,
  unavailable,
}: {
  row: AutomationRow;
  active: boolean;
  unavailable?: UnavailableActivity;
}) {
  const { automation, state } = row;
  const lastRun = unavailable ? null : row.lastRun;
  const { t } = useTranslation();
  // "4m ago" is the one thing here the websocket pipeline will never push an
  // update for: nothing about the automation changed, the clock did. An idle
  // sidebar re-renders only when its data does, so without a tick this label
  // freezes at whatever it said when the section was first opened — and a
  // stale age is worse than no age, because it reads as a fresh reading.
  useNow(30_000);
  const presentation = automationRunPresentation(state, lastRun);
  const age = lastRun ? formatRelativeTime(lastRun.created_at) : null;
  const metadata = presentation.showOutcome
    ? t("automations:runStatusWithAge", { status: t(presentation.outcomeLabelKey!), age })
    : age;
  const stateLabel = unavailable
    ? `${shortcutActivityLabel({ state: "unknown", ...unavailable }, t)}.`
    : presentation.labelKeys
        .filter((key) => !presentation.showOutcome || key !== presentation.outcomeLabelKey)
        .map((key) => `${t(key)}.`)
        .join(" ");
  return (
    <Link
      href={`${AUTOMATIONS_HREF}/${automation.id}`}
      data-testid={`sidebar-automation-${automation.id}`}
      className={cn(
        "flex min-w-0 items-center gap-2.5 px-2.5 py-1.5 text-[13px] font-medium rounded-md cursor-pointer",
        active ? SIDEBAR_ITEM_ACTIVE : SIDEBAR_ITEM_INACTIVE,
      )}
    >
      {state === "running" && !unavailable ? (
        <IconLoader2
          className="h-3.5 w-3.5 shrink-0 animate-spin text-blue-500"
          aria-hidden="true"
          data-testid={`sidebar-automation-running-${automation.id}`}
        />
      ) : (
        <span
          className={cn(
            "h-1.5 w-1.5 shrink-0 rounded-full",
            unavailable ? "bg-muted-foreground/40" : presentation.dotClass,
          )}
          aria-hidden="true"
          title={unavailable ? stateLabel : undefined}
          data-testid={`sidebar-automation-dot-${automation.id}`}
        />
      )}
      <span className="sr-only">{stateLabel}</span>
      <span className="min-w-0 flex-1 truncate">{automation.name}</span>
      {lastRun && (
        <span
          className="min-w-0 max-w-[60%] wrap-anywhere whitespace-normal text-right text-[11px] font-normal tabular-nums text-muted-foreground/70"
          data-testid={`sidebar-automation-last-run-${automation.id}`}
          title={t("automations:lastRan", { when: formatRelativeTime(lastRun.created_at) })}
        >
          {metadata}
        </span>
      )}
    </Link>
  );
}

function NewAutomationLink({ href, active }: { href: string; active: boolean }) {
  const { t } = useTranslation();
  return (
    <Link
      href={href}
      aria-current={active ? "page" : undefined}
      data-testid="sidebar-new-automation"
      className={cn(
        "flex min-h-8 items-center gap-2.5 px-2.5 py-1.5 [@media(pointer:coarse)]:min-h-11 text-[13px] font-medium rounded-md cursor-pointer",
        active ? SIDEBAR_ITEM_ACTIVE : SIDEBAR_ITEM_INACTIVE,
      )}
    >
      <IconPlus className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span className="flex-1 truncate">{t("automations:newAutomation")}</span>
    </Link>
  );
}

type AutomationsSectionProps = {
  collapsed: boolean;
  automations: Automation[];
  summaries: AutomationSummary[];
  summariesLoading?: boolean;
  summariesError?: string | null;
  definitionsError?: string | null;
};

export function AutomationsSection({
  collapsed,
  automations,
  summaries,
  summariesLoading = false,
  summariesError = null,
  definitionsError = null,
}: AutomationsSectionProps) {
  const { t } = useTranslation();
  const pathname = usePathname();
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const rows = buildAutomationRows(automations, summaries);
  const activityError = summariesError || definitionsError;
  const unavailable =
    summariesLoading || activityError
      ? { loading: summariesLoading, error: Boolean(activityError) }
      : undefined;
  const newAutomationHref = workspaceId
    ? `${workspaceSettingsHref(workspaceId, "automations")}/new`
    : null;

  return (
    <AppSidebarSection
      presentation="navigation"
      id={APP_SIDEBAR_SECTION_IDS.automations}
      label={t("automations:automations")}
      collapsed={collapsed}
      icon={IconBolt}
      defaultExpanded={false}
      collapsedSummary={rows.length > 0 ? rows.length : undefined}
    >
      {rows.map((row) => (
        <AutomationRowLink
          key={row.automation.id}
          row={row}
          unavailable={unavailable}
          active={pathname === `${AUTOMATIONS_HREF}/${row.automation.id}`}
        />
      ))}
      <OpenAutomationsLink active={pathname === AUTOMATIONS_HREF} />
      {newAutomationHref && (
        <NewAutomationLink href={newAutomationHref} active={pathname === newAutomationHref} />
      )}
    </AppSidebarSection>
  );
}
