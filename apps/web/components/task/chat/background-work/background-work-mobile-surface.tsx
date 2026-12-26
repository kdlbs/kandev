"use client";

import { useRef, useState } from "react";
import { IconPlayerPause, IconPlayerStop, IconX } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { canRunWorkloadAction } from "@/lib/background-work/capabilities";
import { isActiveWorkload } from "@/lib/background-work/workload-views";
import { cn } from "@/lib/utils";
import { BackgroundWorkOverview } from "./background-work-overview";

import { WorkloadCommandCopy } from "./workload-command-copy";
import { runWorkloadAction } from "./workload-action";
import {
  workloadDisplayLabel,
  workloadExitStatusKey,
  workloadKindLabelKey,
  workloadOutputUnavailableKey,
} from "./presentation";
import { WorkloadStateBadge } from "./workload-state-badge";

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
  onBackToSummary?: (workId: string) => void;
  onClose: () => void;
  loadError?: boolean;
  onRetry?: () => void;
  onAction?: (req: { action: "stop" | "interrupt"; work_id?: string }) => Promise<unknown>;
};

// Keep the overview mounted behind detail to preserve tab, search and scroll.
export function BackgroundWorkMobileSurface({
  sessionId,
  workloads,
  isLoading,
  initialWorkId,
  onBackToSummary,
  onClose,
  loadError = false,
  onRetry,
  onAction,
}: BackgroundWorkMobileSurfaceProps) {
  const { t } = useTranslation();
  const overview = useRef<HTMLDivElement>(null);
  const [selected, setSelected] = useState(initialWorkId);
  const [fromSummary, setFromSummary] = useState(!!initialWorkId);
  const [requestedTab, setRequestedTab] = useState<{
    tab: "active" | "history";
    token: number;
  } | null>(null);
  const inspected = workloads.find((w) => w.work_id === selected);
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
          workloads={workloads}
          isLoading={isLoading}
          loadError={loadError}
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
          workload={inspected}
          onBack={backFromDetail}
          onClose={onClose}
          onAction={onAction}
        />
      )}
    </div>
  );
}

function MobileWorkloadActions({
  workload,
  actionsEnabled,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  actionsEnabled: boolean;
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
          {t("task:stopBackgroundWork")}
        </Button>
      )}
    </>
  );
}

type MobileWorkloadAction = "stop" | "interrupt";

function MobileWorkloadDetailHeader({
  workload,
  actionsEnabled,
  onBack,
  onClose,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  actionsEnabled: boolean;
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
        <MobileWorkloadActions
          workload={workload}
          actionsEnabled={actionsEnabled}
          onInterrupt={onInterrupt}
          onStop={onStop}
        />
      </div>
    </div>
  );
}

function MobileWorkloadDetail({
  workload,
  onBack,
  onClose,
  onAction,
}: {
  workload: WorkloadRunObservation;
  onBack: () => void;
  onClose: () => void;
  onAction?: (req: { action: "stop" | "interrupt"; work_id?: string }) => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [actionError, setActionError] = useState<string | null>(null);
  const runAction = async (action: MobileWorkloadAction) => {
    setActionError(null);
    const failure = await runWorkloadAction(
      onAction,
      { work_id: workload.work_id, action },
      t("task:actionFailed"),
    );
    if (failure) {
      setActionError(
        failure.uncertain ? t("task:backgroundWorkActionUncertain") : t("task:actionFailed"),
      );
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
        <div className="bg-black/95 p-3 font-mono text-xs text-green-400">
          {workload.output_truncated && (
            <div className="mb-2 text-[10px] text-amber-400">
              [{t("task:earlierOutputTruncated")}]
            </div>
          )}
          <pre className="whitespace-pre-wrap break-all">
            {workload.output || t(workloadOutputUnavailableKey(workload))}
          </pre>
        </div>
      </div>
    </div>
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
  const { workloads, isLoading, isInitialLoading, loadError, fetchWorkloads, executeAction } =
    useBackgroundWork(sessionId);
  return (
    <BackgroundWorkMobileSurface
      sessionId={sessionId}
      workloads={workloads}
      isLoading={isLoading || isInitialLoading}
      onClose={onClose}
      loadError={loadError}
      onRetry={fetchWorkloads}
      onAction={executeAction}
    />
  );
}
