"use client";

import { useEffect, useMemo, useState } from "react";
import { IconChevronRight, IconCpu, IconSearch, IconTerminal2, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useTranslation } from "react-i18next";
import { hasReadableOutput } from "@/lib/background-work/capabilities";
import type {
  TurnProcessGroupListStatus,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import {
  filterWorkloadsByQuery,
  resolveInitialBackgroundWorkTab,
  selectActiveWorkloads,
  selectHistoryWorkloads,
  selectWorkloadsForTab,
  type BackgroundWorkTab,
} from "@/lib/background-work/workload-views";
import { cn } from "@/lib/utils";

const TOUCH_TARGET_CLASS = "min-h-11 min-w-11";
import {
  workloadKindLabelKey,
  workloadRowStatusLabelKey,
  workloadStateLabelKey,
} from "./presentation";
import { WorkloadStateBadge } from "./workload-state-badge";

export type BackgroundWorkOverviewProps = {
  workloads: WorkloadRunObservation[];
  isLoading: boolean;
  onOpenWorkload: (workload: WorkloadRunObservation) => void;
  /** Session identity; a change resets the selected tab and search. */
  resetKey?: string | null;
  onClose?: () => void;
  closeLabel?: string;
  className?: string;
  testId?: string;
  showHeader?: boolean;
  /** Phone surfaces keep 44px targets even on a narrow fine pointer. */
  touchTargets?: boolean;
  /** One-shot tab navigation from the mobile detail Back fallback. */
  requestedTab?: { tab: BackgroundWorkTab; token: number } | null;
  /** The last read failed; do not present an unverified empty list. */
  loadError?: boolean;
  onRetry?: () => void;
  processGroupsStatus?: TurnProcessGroupListStatus | null;
};

function useOverviewSelection(
  workloads: WorkloadRunObservation[],
  isLoading: boolean,
  resetKey: string | null | undefined,
) {
  const [tab, setTab] = useState<BackgroundWorkTab | null>(null);
  const [search, setSearch] = useState("");

  useEffect(() => {
    setTab(null);
    setSearch("");
  }, [resetKey]);

  useEffect(() => {
    if (tab !== null || isLoading) return;
    setTab(resolveInitialBackgroundWorkTab(workloads));
  }, [isLoading, tab, workloads]);

  if (isLoading && tab === null) {
    return { tab: null, search, setSearch, setTab };
  }
  return {
    tab: tab ?? resolveInitialBackgroundWorkTab(workloads),
    search,
    setSearch,
    setTab,
  };
}

export function BackgroundWorkOverview({
  workloads,
  isLoading,
  onOpenWorkload,
  resetKey,
  onClose,
  closeLabel,
  className,
  testId = "background-work-overview",
  showHeader = true,
  touchTargets = false,
  requestedTab = null,
  loadError = false,
  onRetry,
  processGroupsStatus = null,
}: BackgroundWorkOverviewProps) {
  const { t } = useTranslation();
  const jobs = useMemo(
    () => workloads.filter((workload) => workload.kind !== "subagent"),
    [workloads],
  );
  const { tab, search, setSearch, setTab } = useOverviewSelection(
    jobs,
    isLoading || (loadError && jobs.length === 0),
    resetKey,
  );
  const activeCount = useMemo(() => selectActiveWorkloads(jobs).length, [jobs]);
  const historyCount = useMemo(() => selectHistoryWorkloads(jobs).length, [jobs]);

  useEffect(() => {
    if (requestedTab) setTab(requestedTab.tab);
  }, [requestedTab, setTab]);

  return (
    <div
      className={cn("flex h-full min-h-0 min-w-0 flex-col", className)}
      data-process-groups-status={processGroupsStatus ?? "unloaded"}
      data-testid={testId}
    >
      {processGroupsStatus === "unknown" && (
        <p
          role="status"
          className="shrink-0 border-b border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs text-muted-foreground"
          data-testid="turn-process-groups-unknown"
        >
          {t("task:turnProcessGroupInspectionUnavailable")}
        </p>
      )}
      {showHeader && (
        <OverviewTopBar onClose={onClose} closeLabel={closeLabel} touchTargets={touchTargets} />
      )}
      {showOverviewPlaceholder(loadError, jobs.length, tab) ? (
        <OverviewPlaceholder loadError={loadError && jobs.length === 0} onRetry={onRetry} />
      ) : (
        <Tabs
          value={tab ?? "active"}
          onValueChange={(value) => setTab(value === "history" ? "history" : "active")}
          className="flex min-h-0 min-w-0 flex-1 flex-col gap-0"
        >
          <OverviewTabsRow
            search={search}
            setSearch={setSearch}
            activeCount={activeCount}
            historyCount={historyCount}
            touchTargets={touchTargets}
          />
          <div className="min-h-0 min-w-0 flex-1 overflow-y-auto overflow-x-hidden px-2 pt-2 pb-[calc(0.5rem+env(safe-area-inset-bottom,0px))]">
            <TabsContent
              value="active"
              className="min-w-0 outline-none"
              data-testid="background-work-panel-active"
            >
              <OverviewPanelBody
                value="active"
                workloads={jobs}
                search={search}
                onOpenWorkload={onOpenWorkload}
              />
            </TabsContent>
            <TabsContent
              value="history"
              className="min-w-0 outline-none"
              data-testid="background-work-panel-history"
            >
              <OverviewPanelBody
                value="history"
                workloads={jobs}
                search={search}
                onOpenWorkload={onOpenWorkload}
              />
            </TabsContent>
          </div>
        </Tabs>
      )}
    </div>
  );
}

function showOverviewPlaceholder(
  loadError: boolean,
  workloadCount: number,
  tab: BackgroundWorkTab | null,
): boolean {
  return tab === null || (loadError && workloadCount === 0);
}

function OverviewPlaceholder({ loadError, onRetry }: { loadError: boolean; onRetry?: () => void }) {
  const { t } = useTranslation();
  if (!loadError) {
    return (
      <div
        className="flex min-h-0 flex-1 items-center justify-center px-3 py-8 text-center text-xs text-muted-foreground"
        role="status"
      >
        {t("task:loadingBackgroundWork")}
      </div>
    );
  }
  return (
    <div
      className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 px-3 py-8 text-center text-xs text-muted-foreground"
      role="alert"
    >
      <span>{t("task:backgroundWorkLoadFailed")}</span>
      {onRetry && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onRetry}
          className="h-7 cursor-pointer text-xs"
          data-testid="background-work-retry"
        >
          {t("task:retry")}
        </Button>
      )}
    </div>
  );
}

function OverviewTopBar({
  onClose,
  closeLabel,
  touchTargets,
}: {
  onClose?: () => void;
  closeLabel?: string;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div
      className={cn(
        "flex min-w-0 items-center justify-between gap-2 border-b border-border px-3",
        touchTargets ? "py-1" : "py-2",
      )}
    >
      <div className="flex min-w-0 items-center gap-2">
        <IconTerminal2 className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
        <span className="min-w-0 truncate font-semibold">{t("task:backgroundWorkOverview")}</span>
      </div>
      {onClose && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          onClick={onClose}
          aria-label={closeLabel ?? t("task:backgroundWorkClose")}
          className={cn("shrink-0 cursor-pointer", touchTargets ? TOUCH_TARGET_CLASS : "h-7 w-7")}
          data-testid="background-work-overview-close"
        >
          <IconX aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}

function OverviewTabsRow({
  search,
  setSearch,
  activeCount,
  historyCount,
  touchTargets,
}: {
  search: string;
  setSearch: (search: string) => void;
  activeCount: number;
  historyCount: number;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-w-0 flex-wrap items-center justify-between gap-2 border-b border-border px-2 py-1.5">
      <TabsList
        variant={touchTargets ? "line" : "default"}
        className={cn("h-auto min-w-0", touchTargets ? "min-h-11 gap-0 p-0" : "min-h-8")}
      >
        <TabsTrigger
          value="active"
          className={cn("px-2", touchTargets ? OVERVIEW_TOUCH_TAB_CLASS : "min-h-7 min-w-0")}
          data-testid="background-work-tab-active"
        >
          {t("task:backgroundTabActive", { count: activeCount })}
        </TabsTrigger>
        <TabsTrigger
          value="history"
          className={cn("px-2", touchTargets ? OVERVIEW_TOUCH_TAB_CLASS : "min-h-7 min-w-0")}
          data-testid="background-work-tab-history"
        >
          {t("task:backgroundTabHistory", { count: historyCount })}
        </TabsTrigger>
      </TabsList>
      <label
        className={cn(
          "relative flex min-w-[7rem] flex-1 items-center sm:max-w-48",
          touchTargets && "min-h-11",
        )}
      >
        <IconSearch
          className="absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder={t("task:searchJobs")}
          aria-label={t("task:searchJobs")}
          controlSize="none"
          className={cn("min-w-0 pl-7 text-xs", touchTargets ? "h-9" : "h-7")}
          data-testid="background-work-search"
        />
      </label>
    </div>
  );
}

const OVERVIEW_TOUCH_TAB_CLASS =
  "h-11 min-w-11 group-data-[orientation=horizontal]/tabs:after:bottom-1";

function OverviewPanelBody({
  value,
  workloads,
  search,
  onOpenWorkload,
}: {
  value: BackgroundWorkTab;
  workloads: WorkloadRunObservation[];
  search: string;
  onOpenWorkload: (workload: WorkloadRunObservation) => void;
}) {
  return (
    <OverviewBody
      workloads={workloads}
      tab={value}
      search={search}
      onOpenWorkload={onOpenWorkload}
    />
  );
}

function OverviewBody({
  workloads,
  tab,
  search,
  onOpenWorkload,
}: {
  workloads: WorkloadRunObservation[];
  tab: BackgroundWorkTab;
  search: string;
  onOpenWorkload: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  const visible = filterWorkloadsByQuery(selectWorkloadsForTab(workloads, tab), search);
  if (visible.length === 0) {
    return (
      <div
        className="py-8 text-center text-xs text-muted-foreground"
        data-testid="background-work-empty"
      >
        {emptyStateCopy(t, tab, search.trim().length > 0)}
      </div>
    );
  }
  return (
    <ul className="grid min-w-0 gap-2">
      {visible.map((workload) => (
        <WorkloadCard key={workload.work_id} workload={workload} onOpenWorkload={onOpenWorkload} />
      ))}
    </ul>
  );
}

function emptyStateCopy(
  t: (key: string) => string,
  tab: BackgroundWorkTab,
  searching: boolean,
): string {
  if (searching) return t("task:noMatchingBackgroundWork");
  return tab === "active" ? t("task:noActiveBackgroundWork") : t("task:noBackgroundWorkHistory");
}

export function WorkloadCard({
  workload,
  onOpenWorkload,
}: {
  workload: WorkloadRunObservation;
  onOpenWorkload: (workload: WorkloadRunObservation) => void;
}) {
  const { t } = useTranslation();
  const title = workload.title.trim() ? workload.title : undefined;
  const kindLabel = t(workloadKindLabelKey(workload.kind));
  const stateLabelKey = workloadStateLabelKey(workload.state);
  const rowStatusLabelKey = workloadRowStatusLabelKey(workload);
  const showsExitStatus = rowStatusLabelKey !== stateLabelKey;
  const outputNotice =
    !workload.output &&
    t(
      hasReadableOutput(workload.capabilities)
        ? "task:backgroundRowNoOutput"
        : "task:backgroundRowOutputUnavailable",
    );

  return (
    <li className="min-w-0" data-testid={`background-workload-card-${workload.work_id}`}>
      <button
        type="button"
        className="flex w-full min-w-0 cursor-pointer items-center gap-2 rounded-lg border border-border bg-card/60 px-2.5 py-1.5 text-start shadow-sm transition-colors hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring active:bg-muted/60"
        onClick={() => onOpenWorkload(workload)}
        data-testid={`open-workload-${workload.work_id}`}
      >
        <span className="sr-only">{t("task:openBackgroundWork")}</span>
        <WorkloadKindIcon kind={workload.kind} />
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-2">
            <span
              className="min-w-0 flex-1 truncate text-sm font-medium text-foreground"
              title={title}
              data-testid={`background-workload-title-${workload.work_id}`}
            >
              {title ?? kindLabel}
            </span>
            <WorkloadStateBadge
              workload={workload}
              label={
                showsExitStatus ? t(rowStatusLabelKey, { code: workload.exit_code }) : undefined
              }
            />
            {showsExitStatus && <span className="sr-only">{t(stateLabelKey)}</span>}
            <IconChevronRight
              className="size-4 shrink-0 text-muted-foreground"
              aria-hidden="true"
            />
          </span>
          {(title || outputNotice) && (
            <span className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[11px] text-muted-foreground">
              {title && <span className="max-w-full truncate">{kindLabel}</span>}
              {outputNotice && <span>{outputNotice}</span>}
            </span>
          )}
        </span>
      </button>
    </li>
  );
}

function WorkloadKindIcon({ kind }: { kind: WorkloadRunObservation["kind"] }) {
  return (
    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
      {kind === "subagent" ? (
        <IconCpu className="h-4 w-4" aria-hidden="true" />
      ) : (
        <IconTerminal2 className="h-4 w-4" aria-hidden="true" />
      )}
    </span>
  );
}
