"use client";

import { useTranslation } from "react-i18next";
import { useCallback, useMemo } from "react";
import { IconBolt, IconPlus, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import Link from "@/components/routing/app-link";
import { PageTopbar } from "@/components/page-topbar";
import { useAppStore } from "@/components/state-provider";
import { useForegroundRefresh } from "@/hooks/use-foreground-refresh";
import { useReconnectRefresh } from "@/hooks/use-reconnect-refresh";
import { useRouter } from "@/lib/routing/client-router";
import { linkToTask } from "@/lib/links";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import { cn } from "@/lib/utils";
import type { AutomationSummary, WorkspaceAutomationRun } from "@/lib/types/automation";
import { buildAgenda, summaryHasActiveWork } from "./automation-rows";
import { automationRunPresentation } from "./automation-run-presentation";
import type { AutomationRow } from "./automation-rows";
import { RunFeedItem } from "./run-feed-item";
import { AUTOMATIONS_HREF, RUNS_FEED_HREF } from "./runs-view";
import { useAutomationSummaries } from "./use-automation-summaries";
import { useLiveRefresh } from "./use-live-refresh";
import { useAutomationChanged } from "./use-automation-changed";
import { useAutomationRunRecorded } from "./use-automation-run-recorded";
import { useInFlightRefresh } from "./use-in-flight-refresh";
import { useWorkspaceAutomations } from "./use-workspace-automations";
import { useWorkspaceRuns } from "./use-workspace-runs";

const CENTERED_BLOCK = "flex flex-col items-center gap-3 py-16 text-center";
const SECTION_LABEL =
  "px-1 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/70";

/** How much of the feed this page shows before sending the reader to the lens. */
const INLINE_FEED_LIMIT = 12;

/**
 * The constraint is stated, not discovered. A schedule that quietly does
 * nothing overnight because the machine was asleep is the single most confusing
 * thing about this feature, and no per-row message can explain it after the
 * fact — the run that would have carried the explanation is the one that never
 * happened. It sits under the agenda because that is exactly what it qualifies.
 */
function SchedulerNote() {
  const { t } = useTranslation();
  return (
    <p className="px-1 pt-2 text-xs text-muted-foreground" data-testid="runs-scheduler-note">
      {t("automations:schedulerNote")}
    </p>
  );
}

function NoAutomationsYet({ createHref }: { createHref: string | null }) {
  const { t } = useTranslation();
  return (
    <div className={CENTERED_BLOCK} data-testid="runs-empty-state">
      <IconBolt className="h-8 w-8 text-muted-foreground/40" />
      <p className="text-sm font-medium">{t("automations:emptyListTitle")}</p>
      <p className="max-w-md text-sm text-muted-foreground">{t("automations:emptyListBody")}</p>
      {createHref && (
        <Button asChild size="sm" className="cursor-pointer">
          <Link href={createHref}>{t("automations:createAnAutomation")}</Link>
        </Button>
      )}
    </div>
  );
}

function NewAutomationLink({
  href,
  label,
  shortLabel,
}: {
  href: string;
  label: string;
  shortLabel: string;
}) {
  return (
    <Link
      href={href}
      aria-label={label}
      data-testid="runs-new-automation"
      className={controlSizingClassName(
        "standard",
        "group inline-flex min-w-11 shrink-0 cursor-pointer items-center justify-center rounded-md outline-none",
      )}
    >
      <span
        data-testid="runs-new-automation-label"
        className="inline-flex h-7 items-center justify-center gap-1 rounded-md bg-primary px-2 text-xs/relaxed font-medium text-primary-foreground transition-colors group-hover:bg-primary/80 group-focus-visible:ring-[2px] group-focus-visible:ring-ring/35"
      >
        <IconPlus className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="hidden md:inline">{label}</span>
        <span className="md:hidden">{shortLabel}</span>
      </span>
    </Link>
  );
}

/**
 * One line of the agenda: when, and what. The name is secondary here — the
 * sidebar already lists automations by name, so this page leads with the time,
 * which is the fact only it can show.
 */
function AgendaRow({ row, onOpen }: { row: AutomationRow; onOpen: (id: string) => void }) {
  const { automation, state, next, lastRun } = row;
  const { t } = useTranslation();
  const presentation = automationRunPresentation(state, lastRun);
  return (
    <button
      type="button"
      onClick={() => onOpen(automation.id)}
      data-testid={`agenda-row-${automation.id}`}
      className="flex w-full min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 rounded-md px-3 py-2 text-left transition-colors cursor-pointer hover:bg-muted/40"
    >
      <span
        className={cn(
          "h-1.5 w-1.5 shrink-0 translate-y-[-1px] rounded-full",
          presentation.dotClass,
        )}
        aria-hidden="true"
      />
      <span className="sr-only">
        {presentation.labelKeys
          .filter((key) => !presentation.showOutcome || key !== presentation.outcomeLabelKey)
          .map((key) => `${t(key)}.`)
          .join(" ")}
      </span>
      <span
        className={cn(
          "min-w-0 w-44 max-w-[calc(100%-1.5rem)] shrink-0 wrap-anywhere text-sm tabular-nums",
          next.kind === "reason" ? "text-amber-600 dark:text-amber-500" : "text-foreground",
        )}
        data-testid="automation-next-run"
      >
        {next.text}
      </span>
      <span className="min-w-24 flex-1 truncate text-sm text-muted-foreground">
        {automation.name}
      </span>
      {presentation.showOutcome && (
        <span className="min-w-0 max-w-full wrap-anywhere text-sm text-muted-foreground">
          {t(presentation.outcomeLabelKey!)}
        </span>
      )}
    </button>
  );
}

function Agenda({ rows, onOpen }: { rows: AutomationRow[]; onOpen: (id: string) => void }) {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-1" data-testid="automation-agenda">
      <p className={SECTION_LABEL}>{t("automations:upNext")}</p>
      {rows.map((row) => (
        <AgendaRow key={row.automation.id} row={row} onOpen={onOpen} />
      ))}
      <SchedulerNote />
    </section>
  );
}

/**
 * What every automation has been saying, newest first. Inline rather than
 * behind a link: "did anything go wrong overnight" is the other half of why
 * someone opens this page, and a link would make them ask for it twice.
 */
function RecentRuns({
  runs,
  loading,
  onOpen,
}: {
  runs: WorkspaceAutomationRun[];
  loading: boolean;
  onOpen: (taskId: string) => void;
}) {
  const { t } = useTranslation();
  if (runs.length === 0) {
    if (loading) return null;
    return (
      <section className="flex flex-col gap-1" data-testid="recent-runs">
        <p className={SECTION_LABEL}>{t("automations:recentRuns")}</p>
        <p className="px-3 py-4 text-sm text-muted-foreground">
          {t("automations:nothingHasRunYet")}
        </p>
      </section>
    );
  }
  return (
    <section className="flex flex-col gap-1" data-testid="recent-runs">
      <div className="flex items-baseline justify-between gap-3">
        <p className={SECTION_LABEL}>{t("automations:recentRuns")}</p>
        <Link
          href={RUNS_FEED_HREF}
          data-testid="runs-feed-link"
          className="cursor-pointer text-xs text-muted-foreground hover:text-foreground transition-colors"
        >
          {t("automations:allRuns")}
        </Link>
      </div>
      <div className="flex flex-col divide-y divide-border/50">
        {runs.slice(0, INLINE_FEED_LIMIT).map((run) => (
          <RunFeedItem
            key={run.id}
            run={run}
            automationName={run.automation_name}
            onOpen={onOpen}
          />
        ))}
      </div>
    </section>
  );
}

function needsPolling(
  rows: AutomationRow[],
  summaries: AutomationSummary[],
  error: string | null,
): boolean {
  return (
    error != null ||
    rows.some((row) => row.state === "running") ||
    summaries.some(summaryHasActiveWork)
  );
}

export function RunsListPage({ workspaceId }: { workspaceId?: string }) {
  const { t } = useTranslation();
  const router = useRouter();
  // The route hands down the boot payload's workspace, which is captured once
  // and never changes for the life of the SPA session. This page follows the
  // ACTIVE workspace, so prefer the live store value.
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId);
  const effectiveWorkspaceId = activeWorkspaceId ?? workspaceId;
  const createHref = effectiveWorkspaceId
    ? `${workspaceSettingsHref(effectiveWorkspaceId, "automations")}/new`
    : null;
  const automationsState = useWorkspaceAutomations(effectiveWorkspaceId);
  const summariesState = useAutomationSummaries(effectiveWorkspaceId);
  const runsState = useWorkspaceRuns(effectiveWorkspaceId);

  const rows = useMemo(
    () => buildAgenda(automationsState.automations, summariesState.summaries),
    [automationsState.automations, summariesState.summaries],
  );
  const loading = automationsState.loading || summariesState.loading || runsState.loading;
  const { refresh: refreshAutomations } = automationsState;
  const { refresh: refreshSummaries } = summariesState;
  const { refresh: refreshRuns } = runsState;
  const load = useCallback((): Promise<void> => {
    return Promise.all([refreshAutomations(), refreshSummaries(), refreshRuns()]).then(
      () => undefined,
    );
  }, [refreshAutomations, refreshRuns, refreshSummaries]);
  const { refresh, refreshIfIdle } = useInFlightRefresh(load);

  const error = automationsState.error ?? summariesState.error ?? runsState.error;
  // Poll only while work is active or a read needs retrying — an idle workspace
  // makes no requests at all.
  useLiveRefresh(needsPolling(rows, summariesState.summaries, error), refreshIfIdle);
  useAutomationChanged(effectiveWorkspaceId, undefined, refresh);
  useAutomationRunRecorded(effectiveWorkspaceId, undefined, refresh);
  useForegroundRefresh(refreshIfIdle, Boolean(effectiveWorkspaceId), effectiveWorkspaceId);
  useReconnectRefresh(refresh, Boolean(effectiveWorkspaceId));

  const empty = rows.length === 0 && !loading;

  return (
    <div className="flex h-full min-h-0 w-full flex-col bg-background">
      <PageTopbar
        title={t("automations:automations")}
        icon={<IconBolt className="h-4 w-4" />}
        actions={
          <>
            <Button
              variant="ghost"
              size="icon"
              className="cursor-pointer"
              onClick={refresh}
              disabled={loading}
              title={t("automations:refresh")}
              aria-label={t("automations:refresh")}
              data-testid="runs-refresh"
            >
              <IconRefresh className={loading ? "h-4 w-4 animate-spin" : "h-4 w-4"} />
            </Button>
            {createHref && (
              <NewAutomationLink
                href={createHref}
                label={t("automations:newAutomation")}
                shortLabel={t("automations:new")}
              />
            )}
          </>
        }
      />
      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-3xl flex-col gap-8 px-4 py-5">
          {error && (
            <div className={CENTERED_BLOCK} data-testid="runs-error">
              <p className="text-sm text-destructive">{error}</p>
              <Button variant="outline" size="sm" className="cursor-pointer" onClick={refresh}>
                {t("automations:tryAgain")}
              </Button>
            </div>
          )}
          {!error && empty && <NoAutomationsYet createHref={createHref} />}
          {!error && !empty && (
            <>
              <Agenda
                rows={rows}
                onOpen={(automationId) => router.push(`${AUTOMATIONS_HREF}/${automationId}`)}
              />
              <RecentRuns
                runs={runsState.runs}
                loading={loading}
                onOpen={(taskId) => router.push(linkToTask(taskId))}
              />
            </>
          )}
        </div>
      </div>
    </div>
  );
}
