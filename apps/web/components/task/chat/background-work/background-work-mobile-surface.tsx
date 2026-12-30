"use client";

import { useMemo, useRef, useState } from "react";
import { IconPlayerPause, IconPlayerStop, IconX } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import type {
  TurnProcessGroupListStatus,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import { canRunWorkloadAction } from "@/lib/background-work/capabilities";
import { isActiveWorkload } from "@/lib/background-work/workload-views";
import { turnProcessGroupStopData } from "@/lib/background-work/turn-process-groups";
import { cn } from "@/lib/utils";
import { BackgroundWorkOverview } from "./background-work-overview";
import { WorkloadActivity } from "./workload-activity";
import { WorkloadCommandCopy } from "./workload-command-copy";
import { runWorkloadAction } from "./workload-action";
import {
  workloadDisplayLabel,
  workloadExitStatusKey,
  workloadKindLabelKey,
  workloadOutputUnavailableKey,
} from "./presentation";
import { WorkloadStateBadge } from "./workload-state-badge";
import { WorkloadTiming } from "./workload-timing";

function focusWorkloadRow(overview: HTMLElement | null, workId?: string) {
  requestAnimationFrame(() => {
    requestAnimationFrame(() => {
      if (!overview?.isConnected) return;
      const rows = overview.querySelectorAll<HTMLElement>('[data-testid^="open-workload-"]');
      const target = Array.from(rows).find(
        (row) => row.dataset.testid === `open-workload-${workId}`,
      );
      (target ?? rows[0])?.focus();
    });
  });
}

type BackgroundWorkMobileSurfaceProps = {
  sessionId: string | null;
  workloads: WorkloadRunObservation[];
  isLoading: boolean;
  initialWorkId?: string;
  history?: boolean;
  onBackToSummary?: (workId: string) => void;
  onClose: () => void;
  loadError?: boolean;
  onRetry?: () => void;
  onAction?: (req: {
    action: "stop" | "interrupt";
    work_id?: string;
    run_id?: string;
    data?: string;
  }) => Promise<unknown>;
  turnProcessGroupHandlesByWorkId?: Record<string, string>;
  unreportedTurnProcessGroupWorkIds?: ReadonlySet<string>;
  turnProcessGroupStatus?: TurnProcessGroupListStatus | null;
  turnProcessGroupHoldRevision?: string;
  onRefresh?: () => Promise<void>;
};

// Keep the overview mounted behind detail to preserve tab, search and scroll.
export function BackgroundWorkMobileSurface({
  sessionId,
  workloads,
  isLoading,
  initialWorkId,
  history,
  onBackToSummary,
  onClose,
  loadError = false,
  onRetry,
  onAction,
  turnProcessGroupHandlesByWorkId = {},
  unreportedTurnProcessGroupWorkIds = new Set(),
  turnProcessGroupStatus,
  turnProcessGroupHoldRevision,
  onRefresh,
}: BackgroundWorkMobileSurfaceProps) {
  const { t } = useTranslation();
  const overview = useRef<HTMLDivElement>(null);
  const [selected, setSelected] = useState(initialWorkId);
  const [fromSummary, setFromSummary] = useState(!!initialWorkId);
  const [requestedTab, setRequestedTab] = useState<{
    tab: "active" | "history";
    token: number;
  } | null>(history ? { tab: "history", token: 0 } : null);
  const jobs = useMemo(
    () => workloads.filter((workload) => workload.kind !== "subagent"),
    [workloads],
  );
  const inspected = jobs.find((w) => w.work_id === selected);
  // A later snapshot can restore a missing job, but only a new selection reopens it.
  if (selected && !inspected && !isLoading && !loadError) {
    setSelected(undefined);
    setFromSummary(false);
  }
  const backFromDetail = () => {
    if (fromSummary && inspected?.state === "running") {
      if (onBackToSummary) onBackToSummary(inspected.work_id);
      else onClose();
      return;
    }
    if (fromSummary) {
      setRequestedTab({
        tab: inspected && isActiveWorkload(inspected) ? "active" : "history",
        token: 1,
      });
      setFromSummary(false);
    }
    setSelected(undefined);
    focusWorkloadRow(overview.current, selected);
  };
  return (
    <div
      className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-background"
      data-testid="background-work-mobile-surface"
    >
      <div
        className={cn("min-h-0 min-w-0 flex-1", inspected && "hidden")}
        ref={overview}
        aria-hidden={!!inspected}
      >
        <BackgroundWorkOverview
          workloads={jobs}
          isLoading={isLoading}
          loadError={loadError}
          processGroupsStatus={turnProcessGroupStatus}
          onRetry={onRetry}
          resetKey={sessionId}
          onOpenWorkload={(workload) => {
            setFromSummary(false);
            setSelected(workload.work_id);
          }}
          onClose={onClose}
          closeLabel={t("task:backgroundWorkClose")}
          testId="background-work-mobile-overview"
          touchTargets
          requestedTab={requestedTab}
        />
      </div>
      {inspected && (
        <MobileWorkloadDetail
          sessionId={sessionId}
          workload={inspected}
          processGroupHandle={turnProcessGroupHandlesByWorkId[inspected.work_id]}
          processGroupHoldRevision={turnProcessGroupHoldRevision}
          unreportedProcessGroup={unreportedTurnProcessGroupWorkIds.has(inspected.work_id)}
          onBack={backFromDetail}
          onClose={onClose}
          onAction={onAction}
          onRefresh={onRefresh}
        />
      )}
    </div>
  );
}

function MobileWorkloadActions({
  workload,
  actionsEnabled,
  stopLabel,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  actionsEnabled: boolean;
  stopLabel: string;
  onInterrupt: () => void;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  const canStop = actionsEnabled && canRunWorkloadAction(workload, "stop");
  const canInterrupt = actionsEnabled && canRunWorkloadAction(workload, "interrupt");
  return (
    <>
      {canInterrupt && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onInterrupt}
          className="min-h-11 shrink-0 cursor-pointer px-2 text-[11px]"
          data-testid="interrupt-workload-button"
        >
          <IconPlayerPause className="mr-1 h-3 w-3" aria-hidden="true" />
          {t("task:interruptBackgroundWork")}
        </Button>
      )}
      {canStop && (
        <Button
          type="button"
          variant="destructive"
          size="sm"
          onClick={onStop}
          className="min-h-11 shrink-0 cursor-pointer px-2 text-[11px]"
          data-testid="stop-workload-button"
        >
          <IconPlayerStop className="mr-1 h-3 w-3" aria-hidden="true" />
          {stopLabel}
        </Button>
      )}
    </>
  );
}

type MobileWorkloadAction = "stop" | "interrupt";

function MobileWorkloadDetailHeader({
  workload,
  actionsEnabled,
  stopLabel,
  onBack,
  onClose,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  actionsEnabled: boolean;
  stopLabel: string;
  onBack: () => void;
  onClose: () => void;
  onInterrupt: () => void;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  const exitKey = workloadExitStatusKey(workload);
  const label = workloadDisplayLabel(workload.title, workload.kind);
  const title = label.kind === "text" ? label.text : t(label.key, label.values ?? {});
  return (
    <div className="shrink-0 border-b border-border px-3 py-2">
      <div className="flex min-w-0 items-center gap-2">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={onBack}
          className="min-h-11 min-w-11 shrink-0 cursor-pointer px-2 text-xs"
          data-testid="background-work-drawer-back"
        >
          {t("task:back")}
        </Button>
        <span
          title={title}
          data-testid="background-work-drawer-title"
          className="min-w-0 flex-1 truncate text-xs font-semibold"
        >
          {title}
        </span>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          onClick={onClose}
          aria-label={t("task:backgroundWorkClose")}
          className="min-h-11 min-w-11 shrink-0 cursor-pointer"
          data-testid="background-work-drawer-close"
        >
          <IconX aria-hidden="true" />
        </Button>
      </div>
      <div className="mt-1 flex min-w-0 flex-wrap items-center gap-2">
        <WorkloadStateBadge workload={workload} />
        {exitKey && (
          <Badge
            variant="outline"
            className="text-[10px] font-mono"
            data-testid="background-work-drawer-exit"
          >
            {t(exitKey, { code: workload.exit_code })}
          </Badge>
        )}
        <span className="min-w-0 truncate text-[10px] text-muted-foreground">
          {t(workloadKindLabelKey(workload.kind))}
        </span>
        <WorkloadTiming workload={workload} className="basis-full" />
        <MobileWorkloadActions
          workload={workload}
          actionsEnabled={actionsEnabled}
          stopLabel={stopLabel}
          onInterrupt={onInterrupt}
          onStop={onStop}
        />
      </div>
    </div>
  );
}

function MobileWorkloadDetail({
  sessionId,
  workload,
  processGroupHandle,
  processGroupHoldRevision,
  unreportedProcessGroup,
  onBack,
  onClose,
  onAction,
  onRefresh,
}: {
  sessionId: string | null;
  workload: WorkloadRunObservation;
  processGroupHandle?: string;
  processGroupHoldRevision?: string;
  unreportedProcessGroup: boolean;
  onBack: () => void;
  onClose: () => void;
  onAction?: (req: {
    action: "stop" | "interrupt";
    work_id?: string;
    run_id?: string;
    data?: string;
  }) => Promise<unknown>;
  onRefresh?: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const [actionError, setActionError] = useState<string | null>(null);
  const runAction = async (action: MobileWorkloadAction) => {
    setActionError(null);
    const processGroupStop = action === "stop" && processGroupHandle && processGroupHoldRevision;
    const failure = await runWorkloadAction(
      onAction,
      {
        work_id: workload.work_id,
        action,
        ...(processGroupStop
          ? {
              run_id: processGroupHoldRevision,
              data: turnProcessGroupStopData(processGroupHandle),
            }
          : {}),
      },
      t("task:actionFailed"),
    );
    if (failure) {
      setActionError(
        failure.uncertain ? t("task:backgroundWorkActionUncertain") : t("task:actionFailed"),
      );
    } else if (processGroupStop) {
      await onRefresh?.();
    }
  };
  return (
    <div
      className="flex h-full min-h-0 min-w-0 flex-1 flex-col overflow-hidden pb-[env(safe-area-inset-bottom)]"
      data-testid="background-work-drawer-detail"
    >
      <MobileWorkloadDetailHeader
        workload={workload}
        actionsEnabled={Boolean(onAction)}
        stopLabel={processGroupHandle ? t("task:stopCommand") : t("task:stopBackgroundWork")}
        onBack={onBack}
        onClose={onClose}
        onInterrupt={() => void runAction("interrupt")}
        onStop={() => void runAction("stop")}
      />
      {actionError && (
        <div
          className="shrink-0 bg-destructive/10 px-3 py-1 text-[11px] text-destructive"
          data-testid="background-work-detail-error"
        >
          {actionError}
        </div>
      )}
      <div
        className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden"
        data-testid="background-work-detail-scroll"
      >
        <MobileWorkloadOutput
          sessionId={sessionId}
          workload={workload}
          unreportedProcessGroup={unreportedProcessGroup}
        />
      </div>
    </div>
  );
}

function MobileWorkloadOutput({
  sessionId,
  workload,
  unreportedProcessGroup,
}: {
  sessionId: string | null;
  workload: WorkloadRunObservation;
  unreportedProcessGroup: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      {workload.kind === "shell" ? (
        <WorkloadCommandCopy
          command={workload.command}
          title={workload.title}
          runId={workload.run_id}
          variant="mobile"
        />
      ) : (
        <div className="border-b border-border bg-background p-3">
          <p
            className="whitespace-pre-wrap break-words font-mono text-[11px] text-foreground [overflow-wrap:anywhere]"
            data-testid="background-work-detail-command"
          >
            {workload.title}
          </p>
        </div>
      )}
      <WorkloadActivity sessionId={sessionId} workload={workload} touchTargets />
      <div className="bg-black/95 p-3 font-mono text-xs text-green-400">
        {workload.output_truncated && (
          <div className="mb-2 text-[10px] text-amber-400">
            [{t("task:earlierOutputTruncated")}]
          </div>
        )}
        <pre className="whitespace-pre-wrap break-all">
          {workload.output ||
            t(
              unreportedProcessGroup
                ? "task:turnProcessGroupUnreported"
                : workloadOutputUnavailableKey(workload),
            )}
        </pre>
      </div>
    </>
  );
}

/** Independent phone entry rendered by the mobile panel area (Panels menu). */
export function BackgroundWorkMobilePanel({
  sessionId,
  onClose,
}: {
  sessionId: string | null;
  onClose: () => void;
}) {
  const {
    workloads,
    isLoading,
    isInitialLoading,
    loadError,
    fetchWorkloads,
    executeAction,
    turnProcessGroupHandlesByWorkId,
    unreportedTurnProcessGroupWorkIds,
    turnProcessGroupStatus,
    turnProcessGroupHoldRevision,
  } = useBackgroundWork(sessionId);
  return (
    <BackgroundWorkMobileSurface
      sessionId={sessionId}
      workloads={workloads}
      isLoading={isLoading || isInitialLoading}
      onClose={onClose}
      loadError={loadError}
      onRetry={fetchWorkloads}
      onAction={executeAction}
      turnProcessGroupHandlesByWorkId={turnProcessGroupHandlesByWorkId}
      unreportedTurnProcessGroupWorkIds={unreportedTurnProcessGroupWorkIds}
      turnProcessGroupStatus={turnProcessGroupStatus}
      turnProcessGroupHoldRevision={turnProcessGroupHoldRevision}
      onRefresh={fetchWorkloads}
    />
  );
}
