"use client";

import { useState, useRef, useEffect, useMemo } from "react";
import {
  IconPlayerStop,
  IconPlayerPause,
  IconSearch,
  IconSend,
  IconTrash,
} from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { useTranslation } from "react-i18next";
import { PanelRoot } from "@/components/task/panel-primitives";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useClearedOutput } from "@/hooks/domains/session/use-cleared-background-output";
import { cn } from "@/lib/utils";
import { useDockviewStore } from "@/lib/state/dockview-store";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { canRunWorkloadAction, hasReadableOutput } from "@/lib/background-work/capabilities";
import { turnProcessGroupStopData } from "@/lib/background-work/turn-process-groups";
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

export type BackgroundWorkPanelProps = {
  panelId: string;
  params?: Record<string, unknown>;
};

export function BackgroundWorkPanel({ panelId, params }: BackgroundWorkPanelProps) {
  const { t } = useTranslation();
  const activeSessionId = useAppStore((state) => state.tasks.activeSessionId);
  const sessionId =
    typeof params?.sessionId === "string" && params.sessionId ? params.sessionId : activeSessionId;
  const workId = typeof params?.workId === "string" ? params.workId : undefined;
  const {
    workloads,
    isLoading,
    isInitialLoading,
    loadError,
    executeAction,
    fetchWorkloads,
    turnProcessGroupHandlesByWorkId,
    unreportedTurnProcessGroupWorkIds,
    turnProcessGroupStatus,
    turnProcessGroupHoldRevision,
  } = useBackgroundWork(sessionId);

  const selectedWorkload = useMemo(() => {
    if (!workId) return null;
    return workloads.find((w) => w.work_id === workId) ?? null;
  }, [workloads, workId]);

  useEffect(() => {
    if (!selectedWorkload) return;
    const label = workloadDisplayLabel(selectedWorkload.title, selectedWorkload.kind);
    const title = label.kind === "text" ? label.text : t(label.key, label.values ?? {});
    const panel = useDockviewStore.getState().api?.getPanel(panelId);
    if (panel && panel.title !== title) panel.api.setTitle(title);
  }, [panelId, selectedWorkload, t]);

  if (selectedWorkload) {
    return (
      <WorkloadDetailView
        sessionId={sessionId ?? ""}
        workload={selectedWorkload}
        processGroupHandle={turnProcessGroupHandlesByWorkId[selectedWorkload.work_id]}
        processGroupHoldRevision={turnProcessGroupHoldRevision}
        unreportedProcessGroup={unreportedTurnProcessGroupWorkIds.has(selectedWorkload.work_id)}
        onAction={executeAction}
        onRefresh={fetchWorkloads}
      />
    );
  }

  return (
    <PanelRoot data-testid="background-work-overview-panel">
      <BackgroundWorkOverview
        workloads={workloads}
        isLoading={isLoading || isInitialLoading}
        loadError={loadError}
        onRetry={fetchWorkloads}
        resetKey={sessionId}
        showHeader={false}
        processGroupsStatus={turnProcessGroupStatus}
        onOpenWorkload={(workload) => {
          useDockviewStore.getState().addBackgroundWorkPanel?.({
            sessionId: sessionId ?? undefined,
            workId: workload.work_id,
            title: workload.title,
            inCenter: true,
          });
        }}
      />
    </PanelRoot>
  );
}

function WorkloadDetailToolbar({
  workload,
  outputAvailable,
  writeInputAvailable,
  stopLabel,
  touchTargets,
  search,
  onSearchChange,
  autoScroll,
  onToggleAutoScroll,
  onClear,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  outputAvailable: boolean;
  writeInputAvailable: boolean;
  stopLabel: string;
  touchTargets: boolean;
  search: string;
  onSearchChange: (v: string) => void;
  autoScroll: boolean;
  onToggleAutoScroll: () => void;
  onClear: () => void;
  onInterrupt: () => void;
  onStop: () => void;
}) {
  return (
    <div
      className="shrink-0 border-b border-border px-3 py-2 text-xs text-muted-foreground"
      data-testid="background-work-detail-toolbar"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5">
        <WorkloadStatusActions
          workload={workload}
          writeInputAvailable={writeInputAvailable}
          stopLabel={stopLabel}
          touchTargets={touchTargets}
          onInterrupt={onInterrupt}
          onStop={onStop}
        />
        {outputAvailable && (
          <WorkloadOutputControls
            search={search}
            onSearchChange={onSearchChange}
            autoScroll={autoScroll}
            onToggleAutoScroll={onToggleAutoScroll}
            onClear={onClear}
          />
        )}
      </div>
    </div>
  );
}

function WorkloadStatusActions({
  workload,
  writeInputAvailable,
  stopLabel,
  touchTargets,
  onInterrupt,
  onStop,
}: {
  workload: WorkloadRunObservation;
  writeInputAvailable: boolean;
  stopLabel: string;
  touchTargets: boolean;
  onInterrupt: () => void;
  onStop: () => void;
}) {
  const { t } = useTranslation();
  const canStop = canRunWorkloadAction(workload, "stop");
  const canInterrupt = canRunWorkloadAction(workload, "interrupt");
  const exitKey = workloadExitStatusKey(workload);

  return (
    <>
      <div className="flex shrink-0 flex-wrap items-center gap-1.5">
        <Badge variant="outline" className="shrink-0 text-[10px]">
          {t(workloadKindLabelKey(workload.kind))}
        </Badge>
        <WorkloadStateBadge workload={workload} />
        {exitKey && (
          <Badge variant="outline" className="shrink-0 text-[10px] font-mono">
            {t(exitKey, { code: workload.exit_code })}
          </Badge>
        )}
      </div>
      <div className="flex min-w-0 shrink-0 flex-wrap items-center gap-1.5">
        {canInterrupt && (
          <Button
            type="button"
            variant="outline"
            size="default"
            onClick={onInterrupt}
            className="h-7 cursor-pointer px-2 text-[11px]"
            data-testid="interrupt-workload-button"
          >
            <IconPlayerPause className="mr-1 h-3 w-3" />
            {t("task:interruptBackgroundWork")}
          </Button>
        )}
        {canStop && (
          <Button
            type="button"
            variant="destructive"
            size="default"
            onClick={onStop}
            className={cn(
              "cursor-pointer px-2 text-[11px]",
              touchTargets ? "min-h-11 min-w-11" : "h-7",
            )}
            data-testid="stop-workload-button"
          >
            <IconPlayerStop className="mr-1 h-3 w-3" />
            {stopLabel}
          </Button>
        )}
        {!canStop && !canInterrupt && !writeInputAvailable && (
          <span
            role="note"
            aria-label={t("task:backgroundActionsUnavailable")}
            title={t("task:backgroundActionsUnavailable")}
            className="text-[11px] text-muted-foreground"
            data-testid="background-work-actions-unavailable"
          >
            {t("task:backgroundWorkReadOnly")}
          </span>
        )}
      </div>
    </>
  );
}

function WorkloadOutputControls({
  search,
  onSearchChange,
  autoScroll,
  onToggleAutoScroll,
  onClear,
}: {
  search: string;
  onSearchChange: (value: string) => void;
  autoScroll: boolean;
  onToggleAutoScroll: () => void;
  onClear: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <div className="relative min-w-[8rem] flex-1 sm:max-w-48">
        <IconSearch
          className="absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground"
          aria-hidden="true"
        />
        <Input
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder={t("task:searchOutput")}
          className="h-6 min-w-0 pl-7 text-[11px]"
        />
      </div>
      <div
        className="flex min-w-0 max-w-full flex-wrap items-center gap-1.5"
        data-testid="background-work-output-actions"
      >
        <Button
          type="button"
          variant="ghost"
          size="default"
          onClick={onToggleAutoScroll}
          className="h-auto min-h-6 max-w-full min-w-0 shrink cursor-pointer whitespace-normal break-words px-2 py-1 text-left text-[11px] leading-tight"
          data-testid="background-work-output-auto-scroll"
        >
          {autoScroll ? t("task:autoScrollOn") : t("task:autoScrollOff")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="default"
          onClick={onClear}
          className="h-6 cursor-pointer text-[11px]"
          data-testid="background-work-output-clear"
        >
          <IconTrash className="mr-1 h-3 w-3" />
          {t("task:clearOutput")}
        </Button>
      </div>
    </>
  );
}

function WorkloadOutputViewer({
  sessionId,
  workload,
  displayOutput,
  outputEndRef,
  unreportedProcessGroup,
}: {
  sessionId: string;
  workload: WorkloadRunObservation;
  displayOutput: string;
  outputEndRef: React.RefObject<HTMLDivElement | null>;
  unreportedProcessGroup: boolean;
}) {
  const { t } = useTranslation();
  const unavailableKey = workloadOutputUnavailableKey(workload);
  return (
    <div
      className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden"
      data-testid="background-work-detail-scroll"
    >
      {workload.kind === "shell" ? (
        <WorkloadCommandCopy
          command={workload.command}
          title={workload.title}
          runId={workload.run_id}
          variant="desktop"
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
      <WorkloadActivity sessionId={sessionId} workload={workload} />
      <div className="bg-black/95 p-3 font-mono text-xs text-green-400">
        {workload.output_truncated && (
          <div className="mb-2 text-[10px] text-amber-400">
            [{t("task:earlierOutputTruncated")}]
          </div>
        )}
        <pre className="whitespace-pre-wrap break-all">
          {displayOutput ||
            t(unreportedProcessGroup ? "task:turnProcessGroupUnreported" : unavailableKey)}
        </pre>
        <div ref={outputEndRef} />
      </div>
    </div>
  );
}

function WorkloadInputForm({
  input,
  onInputChange,
  onSubmit,
  isSending,
}: {
  input: string;
  onInputChange: (v: string) => void;
  onSubmit: (e: React.FormEvent) => void;
  isSending: boolean;
}) {
  const { t } = useTranslation();
  return (
    <form onSubmit={onSubmit} className="flex gap-2 border-t border-border p-2">
      <Input
        value={input}
        onChange={(e) => onInputChange(e.target.value)}
        placeholder={t("task:inputPlaceholder")}
        className="h-7 min-w-0 flex-1 text-xs font-mono"
        disabled={isSending}
      />
      <Button
        type="submit"
        size="default"
        className="h-7 shrink-0 cursor-pointer text-xs"
        disabled={isSending}
      >
        <IconSend className="mr-1 h-3.5 w-3.5" />
        {t("task:sendInput")}
      </Button>
    </form>
  );
}

type WorkloadDetailAction = {
  action: "stop" | "interrupt" | "write_input";
  work_id?: string;
  run_id?: string;
  data?: string;
};

function WorkloadDetailView({
  sessionId,
  workload,
  processGroupHandle,
  processGroupHoldRevision,
  unreportedProcessGroup,
  onAction,
  onRefresh,
}: {
  sessionId: string;
  workload: WorkloadRunObservation;
  processGroupHandle?: string;
  processGroupHoldRevision?: string;
  unreportedProcessGroup: boolean;
  onAction: (req: WorkloadDetailAction) => Promise<unknown>;
  onRefresh: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchTargets = isMobile || !isFinePointer;
  const [autoScroll, setAutoScroll] = useState(true);
  const [search, setSearch] = useState("");
  const { displayOutput, clear } = useClearedOutput(sessionId, workload, search);
  const [actionError, setActionError] = useState<string | null>(null);
  const outputEndRef = useRef<HTMLDivElement>(null);
  const hasMountedRef = useRef(false);

  const runDetailAction = createWorkloadDetailActionRunner({
    onAction,
    setActionError,
    errorMessage: t("task:actionFailed"),
    uncertainMessage: t("task:backgroundWorkActionUncertain"),
    onRefresh,
  });
  const { input, setInput, isSending, handleSubmit } = useWorkloadDetailInput(
    workload.work_id,
    runDetailAction,
  );
  const outputAvailable = hasReadableOutput(workload.capabilities);
  const writeInputAvailable = canRunWorkloadAction(workload, "write_input");
  useEffect(() => {
    // Keep the complete command and status visible when the detail first opens;
    // later output updates may follow the live tail.
    if (!hasMountedRef.current) {
      hasMountedRef.current = true;
      return;
    }
    if (autoScroll && outputEndRef.current) {
      outputEndRef.current.scrollIntoView({ behavior: "smooth" });
    }
  }, [displayOutput, autoScroll]);

  return (
    <PanelRoot data-testid={`background-work-detail-${workload.work_id}`}>
      <WorkloadDetailToolbar
        workload={workload}
        outputAvailable={outputAvailable}
        writeInputAvailable={writeInputAvailable}
        stopLabel={processGroupHandle ? t("task:stopCommand") : t("task:stopBackgroundWork")}
        touchTargets={touchTargets}
        search={search}
        onSearchChange={setSearch}
        autoScroll={autoScroll}
        onToggleAutoScroll={() => setAutoScroll(!autoScroll)}
        onClear={clear}
        onInterrupt={() => void runDetailAction({ work_id: workload.work_id, action: "interrupt" })}
        onStop={() =>
          void runDetailAction(
            {
              work_id: workload.work_id,
              action: "stop",
              ...(processGroupHandle && processGroupHoldRevision
                ? {
                    run_id: processGroupHoldRevision,
                    data: turnProcessGroupStopData(processGroupHandle),
                  }
                : {}),
            },
            Boolean(processGroupHandle && processGroupHoldRevision),
          )
        }
      />
      <WorkloadDetailBody
        sessionId={sessionId}
        workload={workload}
        displayOutput={displayOutput}
        outputEndRef={outputEndRef}
        unreportedProcessGroup={unreportedProcessGroup}
        actionError={actionError}
        writeInputAvailable={writeInputAvailable}
        input={input}
        onInputChange={setInput}
        onSubmit={handleSubmit}
        isSending={isSending}
      />
    </PanelRoot>
  );
}

function useWorkloadDetailInput(
  workId: string,
  runAction: (request: WorkloadDetailAction) => Promise<boolean>,
) {
  const [input, setInput] = useState("");
  const [isSending, setIsSending] = useState(false);
  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!input.trim() || isSending) return;
    setIsSending(true);
    const succeeded = await runAction({ work_id: workId, action: "write_input", data: input });
    if (succeeded) setInput("");
    setIsSending(false);
  };
  return { input, setInput, isSending, handleSubmit };
}

function createWorkloadDetailActionRunner({
  onAction,
  setActionError,
  errorMessage,
  uncertainMessage,
  onRefresh,
}: {
  onAction: (request: WorkloadDetailAction) => Promise<unknown>;
  setActionError: React.Dispatch<React.SetStateAction<string | null>>;
  errorMessage: string;
  uncertainMessage: string;
  onRefresh: () => Promise<void>;
}) {
  return (request: WorkloadDetailAction, refreshAfterSuccess = false) =>
    runWorkloadDetailAction({
      onAction,
      request,
      setActionError,
      errorMessage,
      uncertainMessage,
      onRefresh,
      refreshAfterSuccess,
    });
}

async function runWorkloadDetailAction({
  onAction,
  request,
  setActionError,
  errorMessage,
  uncertainMessage,
  onRefresh,
  refreshAfterSuccess = false,
}: {
  onAction: (request: WorkloadDetailAction) => Promise<unknown>;
  request: WorkloadDetailAction;
  setActionError: React.Dispatch<React.SetStateAction<string | null>>;
  errorMessage: string;
  uncertainMessage: string;
  onRefresh: () => Promise<void>;
  refreshAfterSuccess?: boolean;
}) {
  setActionError(null);
  const failure = await runWorkloadAction(onAction, request, errorMessage);
  if (!failure) {
    if (refreshAfterSuccess) await onRefresh();
    return true;
  }
  let message = errorMessage;
  if (request.action === "write_input") message = failure.error;
  else if (failure.uncertain) message = uncertainMessage;
  setActionError(message);
  return false;
}

function WorkloadDetailBody({
  sessionId,
  workload,
  displayOutput,
  outputEndRef,
  unreportedProcessGroup,
  actionError,
  writeInputAvailable,
  input,
  onInputChange,
  onSubmit,
  isSending,
}: {
  sessionId: string;
  workload: WorkloadRunObservation;
  displayOutput: string;
  outputEndRef: React.RefObject<HTMLDivElement | null>;
  unreportedProcessGroup: boolean;
  actionError: string | null;
  writeInputAvailable: boolean;
  input: string;
  onInputChange: (value: string) => void;
  onSubmit: (event: React.FormEvent) => void;
  isSending: boolean;
}) {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-background">
      <WorkloadOutputViewer
        sessionId={sessionId}
        workload={workload}
        displayOutput={displayOutput}
        outputEndRef={outputEndRef}
        unreportedProcessGroup={unreportedProcessGroup}
      />
      {actionError && (
        <div
          className="bg-destructive/10 px-3 py-1 text-[11px] text-destructive"
          data-testid="background-work-detail-error"
        >
          {actionError}
        </div>
      )}
      {writeInputAvailable && (
        <WorkloadInputForm
          input={input}
          onInputChange={onInputChange}
          onSubmit={onSubmit}
          isSending={isSending}
        />
      )}
    </div>
  );
}
