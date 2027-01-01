"use client";

import { useEffect, useRef, useState } from "react";
import { IconX, IconLoader2, IconAlertTriangle, IconTerminal2 } from "@tabler/icons-react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { CursorMcpDiscoveryDetails } from "./cursor-mcp-discovery-details";
import { ExpandableRow } from "@/components/task/chat/messages/expandable-row";
import { cn } from "@/lib/utils";
import { stripAnsi } from "@/lib/utils/ansi";
import { isSetupScriptMessage } from "@/hooks/use-processed-messages";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import type { Message } from "@/lib/types/http";
import { AgentMcpPrepareActions } from "@/components/task/agent-mcp-prepare-actions";
import { StepRowSummary } from "./prepare-progress-step-row-summary";
import { isAgentMcpAuthWarning } from "@/lib/prepare/agent-mcp-warning";
import { isEnvironmentScriptStep } from "@/lib/prepare/environment-script-step";
import { failureNoticeExplainsPreparation } from "@/components/task/chat/prepare-failure-notice";
import { formatEnvironmentLabel } from "@/lib/environment-label";
import { formatBytes } from "@/lib/utils/format-bytes";
import { SessionInfo } from "./prepare-progress-session-info";
import { StepDetails, StepMessages } from "./prepare-progress-details";
import { createDebugLogger, isDebug } from "@/lib/debug/log";
import type {
  PrepareStepInfo,
  SessionPrepareState,
} from "@/lib/state/slices/session-runtime/types";
import {
  failedPreparationWithoutAttempt,
  failedStepErrorDuplicatesSummary,
  formatStepDuration,
  isSpriteSetupFailure,
} from "./prepare-progress-status";
import {
  getHeaderLabel,
  isCheckoutStep,
  isVisibleStep,
  remoteHelperDownloadStepLabel,
  type EffectiveStatus,
} from "./prepare-progress-labels";

const debug = createDebugLogger("chat:prepare-progress");

type PrepareProgressProps = {
  sessionId: string;
};

/** True when the command is short enough to display inline next to the step name. */
function isInlineCommand(cmd: string): boolean {
  return !cmd.includes("\n") && cmd.length <= 60;
}

const AGENT_MCP_STEP_LABEL_KEYS: Record<string, string> = {
  agent_mcp_discovery: "task:agentMcpDiscoveryStep",
  agent_mcp_selection: "task:agentMcpSelectionStep",
  agent_mcp_credentials: "task:agentMcpCredentialsStep",
  agent_mcp_approval: "task:agentMcpApprovalStep",
  agent_mcp_verification: "task:agentMcpVerificationStep",
};

function agentMcpStepLabel(t: TFunction, step: PrepareStepInfo): string {
  const labelKey =
    step.kind === "agent_mcp_discovery" && step.mcpProvider === "cursor"
      ? "task:agentMcpCursorDiscoveryStep"
      : (AGENT_MCP_STEP_LABEL_KEYS[step.kind ?? ""] ?? "task:agentMcpPreparationStep");
  const stage = t(labelKey);
  return step.mcpServerId
    ? t("task:agentMcpServerStep", { stage, server: step.mcpServerId })
    : stage;
}

function StepRowActions({
  isAgentMcp,
  step,
  sessionId,
  taskId,
}: {
  isAgentMcp: boolean;
  step: PrepareStepInfo;
  sessionId: string;
  taskId?: string;
}) {
  if (isAgentMcp) {
    if (step.status === "failed" && taskId) {
      return <AgentMcpPrepareActions step={step} sessionId={sessionId} taskId={taskId} />;
    }
    return null;
  }
  return <StepMessages step={step} />;
}

function resolveStepCommands(isAgentMcp: boolean, command?: string) {
  if (isAgentMcp || !command) {
    return { inlineCommand: undefined, blockCommand: undefined };
  }
  const isInline = isInlineCommand(command);
  return {
    inlineCommand: isInline ? command : undefined,
    blockCommand: !isInline ? command : undefined,
  };
}

function StepRow({
  step,
  setupContinued,
  sessionId,
  taskId,
}: {
  step: PrepareStepInfo;
  /** Setup went on after its failed scripts, so they are warnings. */
  setupContinued: boolean;
  sessionId: string;
  taskId?: string;
}) {
  const { t } = useTranslation();
  const isAgentMcp = step.kind?.startsWith("agent_mcp_") === true;
  const isWarning =
    isAgentMcpAuthWarning(step) || (setupContinued && isEnvironmentScriptStep(step));
  const displayName = isAgentMcp
    ? agentMcpStepLabel(t, step)
    : remoteHelperDownloadStepLabel(t, step);
  const { inlineCommand, blockCommand } = resolveStepCommands(isAgentMcp, step.command);
  const hasExpandable = !isAgentMcp && (Boolean(step.output) || Boolean(blockCommand));
  const [detailsExpanded, setDetailsExpanded] = useState(
    step.status === "running" || step.status === "failed",
  );
  const duration = formatStepDuration(step.startedAt, step.endedAt);

  const nameClass = cn(
    "text-muted-foreground",
    step.status === "completed" && !step.warning && "line-through text-muted-foreground/60",
  );

  return (
    <div className="text-xs">
      <StepRowSummary
        step={step}
        isWarning={isWarning}
        nameClass={nameClass}
        displayName={displayName || t("task:preparingEllipsis")}
        inlineCommand={inlineCommand}
        duration={duration}
        hasExpandable={hasExpandable}
        detailsExpanded={detailsExpanded}
        onToggle={() => setDetailsExpanded(!detailsExpanded)}
      />
      <div className="ml-[22px]">
        {detailsExpanded && !isAgentMcp && <StepDetails step={step} blockCommand={blockCommand} />}
        <CursorMcpDiscoveryDetails step={step} />
        <StepRowActions isAgentMcp={isAgentMcp} step={step} sessionId={sessionId} taskId={taskId} />
      </div>
    </div>
  );
}

// deriveStatus maps the raw prepare state + ambient signals into the effective
// UI status. Kept small/pure so the hook stays a thin Zustand selector wrapper.
type DeriveStatusInput = {
  prepareStatus: string;
  sessionState: string | undefined;
  agentctlStatus: string | undefined;
  hasFailedStep: boolean;
  hasWarnings: boolean;
  hasRunningStep: boolean;
};

export function deriveStatus(input: DeriveStatusInput): EffectiveStatus {
  const {
    prepareStatus,
    sessionState,
    agentctlStatus,
    hasFailedStep,
    hasWarnings,
    hasRunningStep,
  } = input;
  if (prepareStatus === "failed") return "failed";
  if (prepareStatus === "completed") {
    if (hasFailedStep) return "completed_with_error";
    if (hasWarnings) return "completed_with_warnings";
    return "completed";
  }
  if (sessionState === "FAILED" || sessionState === "CANCELLED") return "failed";
  if (sessionState === "COMPLETED") return "completed";
  const sessionHasStarted =
    sessionState !== undefined && sessionState !== "CREATED" && sessionState !== "STARTING";
  if (agentctlStatus === "ready" && sessionHasStarted) {
    if (hasFailedStep) return "completed_with_error";
    if (hasWarnings) return "completed_with_warnings";
    return "completed";
  }
  if (hasRunningStep) return "preparing";
  return "preparing";
}

function usePrepareStatus(sessionId: string) {
  const prepareState = useAppStore((state) => state.prepareProgress.bySessionId[sessionId] ?? null);
  const session = useAppStore((state) => state.taskSessions.items[sessionId] ?? null);
  const agentctlStatus = useAppStore(
    (state) => state.sessionAgentctl.itemsBySessionId[sessionId]?.status,
  );

  if (!prepareState) {
    if (isSpriteSetupFailure(session)) return { status: "failed" as const, prepareState: null };
    const failedPreparation = failedPreparationWithoutAttempt(sessionId, session);
    if (failedPreparation) return failedPreparation;

    // No live or hydrated prepare state. If the session has moved past the
    // initial state, preparation must have completed — show a minimal panel
    // so it doesn't vanish on refresh.
    const sessionStarted =
      session?.state && session.state !== "CREATED" && session.state !== "STARTING";
    if (sessionStarted) {
      return {
        status: "completed" as EffectiveStatus,
        prepareState: { sessionId, status: "completed", steps: [] } as SessionPrepareState,
      };
    }
    const pending: SessionPrepareState | null =
      session?.state === "STARTING" ? { sessionId, status: "preparing", steps: [] } : null;
    return { status: "preparing" as const, prepareState: pending };
  }

  const status = deriveStatus({
    prepareStatus: prepareState.status,
    sessionState: session?.state,
    agentctlStatus,
    hasFailedStep: prepareState.steps.some(
      (s) => s.status === "failed" && !isAgentMcpAuthWarning(s) && !isEnvironmentScriptStep(s),
    ),
    hasWarnings: prepareState.steps.some(
      (s) =>
        Boolean(s.warning) ||
        isAgentMcpAuthWarning(s) ||
        (s.status === "failed" && isEnvironmentScriptStep(s)),
    ),
    hasRunningStep: prepareState.steps.some((s) => s.status === "running"),
  });
  return { status, prepareState };
}

// Tracks whether the panel is expanded. Starts from the status-derived default
// (`autoExpand`) and flips back to that default whenever the status transitions
// or the session changes — the "new context" rule. User's manual toggles stick
// within a single status window. Prev-value pattern (not useEffect) avoids a
// cascading re-render.
function useExpandedFlag(sessionId: string, autoExpand: boolean) {
  const [expanded, setExpanded] = useState(autoExpand);
  const [prevSessionId, setPrevSessionId] = useState(sessionId);
  const [prevAutoExpand, setPrevAutoExpand] = useState(autoExpand);
  if (sessionId !== prevSessionId) {
    setPrevSessionId(sessionId);
    setExpanded(autoExpand);
  } else if (autoExpand !== prevAutoExpand) {
    setPrevAutoExpand(autoExpand);
    setExpanded(autoExpand);
  }
  return [expanded, setExpanded] as const;
}

function HeaderIcon({ status, quiet }: { status: EffectiveStatus; quiet: boolean }) {
  if (quiet) return <IconTerminal2 className="h-4 w-4 text-muted-foreground" />;
  if (status === "preparing") {
    return (
      <IconLoader2
        data-testid="prepare-progress-header-spinner"
        className="h-4 w-4 text-muted-foreground animate-spin"
      />
    );
  }
  if (status === "failed" || status === "completed_with_error") {
    return <IconX className="h-4 w-4 text-destructive" />;
  }
  if (status === "completed_with_warnings") {
    return <IconAlertTriangle className="h-4 w-4 text-amber-500" />;
  }
  return <IconTerminal2 className="h-4 w-4 text-muted-foreground" />;
}

type ScriptStatus = "starting" | "running" | "exited" | "failed";

// Map the script_execution status vocabulary (starting/running/exited/failed)
// onto the PrepareStep status vocabulary (running/completed/failed).
function scriptStatusToStepStatus(
  status: ScriptStatus | undefined,
  exitCode: number | undefined,
): string {
  if (status === "starting" || status === "running") return "running";
  if (status === "failed") return "failed";
  if (status === "exited") {
    if (exitCode === undefined || exitCode === 0) return "completed";
    return "failed";
  }
  return status ?? "running";
}

type ScriptMetadata = {
  script_type?: string;
  command?: string;
  status?: ScriptStatus;
  exit_code?: number;
  error?: string;
  started_at?: string;
  completed_at?: string;
};

// Convert a setup-script `script_execution` message into the same step shape
// the existing prepare panel renders, so it slots in alongside Validate/Sync/
// Create-worktree without a parallel render path.
function setupScriptMessageToStep(t: TFunction, message: Message): PrepareStepInfo {
  const meta = (message.metadata ?? {}) as ScriptMetadata;
  const command = meta.command ?? "";
  const status = scriptStatusToStepStatus(meta.status, meta.exit_code);
  const stepError =
    status === "failed"
      ? meta.error ||
        (meta.exit_code !== undefined && meta.exit_code !== 0
          ? t("task:scriptExitedWithCode", { code: meta.exit_code })
          : t("task:scriptFailed"))
      : undefined;
  return {
    name: t("task:runRepositorySetupScript"),
    command,
    status,
    output: message.content || undefined,
    error: stepError,
    startedAt: meta.started_at,
    endedAt: meta.completed_at,
  };
}

function useSetupScriptSteps(sessionId: string): PrepareStepInfo[] {
  const { t } = useTranslation();
  const messages = useAppStore((state) => timelineMessages(state.messages, sessionId));
  if (!messages || messages.length === 0) return [];
  return messages.filter(isSetupScriptMessage).map((m) => setupScriptMessageToStep(t, m));
}

function displaySettledPrepareState(
  prepareState: SessionPrepareState,
  status: EffectiveStatus,
): SessionPrepareState {
  if (status === "preparing") return prepareState;
  const steps = prepareState.steps.filter((step) => step.status !== "running");
  return steps.length === prepareState.steps.length ? prepareState : { ...prepareState, steps };
}

function hasActiveCheckout(prepareState: SessionPrepareState, status: EffectiveStatus): boolean {
  return (
    status === "preparing" &&
    prepareState.steps.some((step) => isCheckoutStep(step) && step.status === "running")
  );
}

type PrepareSnapshot = {
  status: string;
  autoExpand: boolean;
  expanded: boolean;
  visibleSteps: number;
  hasPrepareState: boolean;
};

function prepareSnapshotChanged(prev: PrepareSnapshot | null, next: PrepareSnapshot): boolean {
  if (!prev) return true;
  return (
    prev.status !== next.status ||
    prev.autoExpand !== next.autoExpand ||
    prev.expanded !== next.expanded ||
    prev.visibleSteps !== next.visibleSteps ||
    prev.hasPrepareState !== next.hasPrepareState
  );
}

function logPrepareSnapshotChange(
  prev: PrepareSnapshot | null,
  next: PrepareSnapshot,
  sessionId: string,
  rawPrepareStatus: string,
  sessionState: string,
) {
  debug(prev ? "transition" : "init", {
    sessionId,
    ...next,
    prevStatus: prev?.status ?? "-",
    prevAutoExpand: prev?.autoExpand ?? null,
    prevExpanded: prev?.expanded ?? null,
    prevVisibleSteps: prev?.visibleSteps ?? -1,
    rawPrepareStatus,
    sessionState,
  });
}

function hasPrepareDetails(
  visibleStepCount: number,
  hasSessionInfo: boolean,
  hasFailureDetails: boolean,
): boolean {
  return visibleStepCount > 0 || hasSessionInfo || hasFailureDetails;
}

type PrepareProgressViewProps = {
  sessionId: string;
  taskId?: string;
  status: EffectiveStatus;
  prepareState: NonNullable<ReturnType<typeof usePrepareStatus>["prepareState"]>;
  visibleSteps: PrepareStepInfo[];
  environmentLabel: string;
  hasSessionInfo: boolean;
  expanded: boolean;
  setExpanded: (expanded: boolean) => void;
};

export function PrepareProgress({ sessionId }: PrepareProgressProps) {
  const { status, prepareState } = usePrepareStatus(sessionId);
  const session = useAppStore((state) => state.taskSessions.items[sessionId]);
  const setupScriptSteps = useSetupScriptSteps(sessionId);
  const checkoutOnly = prepareState ? hasActiveCheckout(prepareState, status) : false;
  const autoExpand =
    (status === "preparing" && !checkoutOnly) || status === "completed_with_warnings";
  const [expanded, setExpanded] = useExpandedFlag(sessionId, autoExpand);
  const prevSnapshotRef = useRef<PrepareSnapshot | null>(null);

  usePrepareProgressDebugSnapshot({
    sessionId,
    status,
    autoExpand,
    expanded,
    prepareState,
    sessionState: session?.state ?? "-",
    previous: prevSnapshotRef,
  });

  if (!prepareState) return null;
  const displayPrepareState = displaySettledPrepareState(prepareState, status);
  const visibleSteps = [...displayPrepareState.steps.filter(isVisibleStep), ...setupScriptSteps];
  const environmentLabel = formatEnvironmentLabel(
    session?.executor_name,
    session?.executor_profile_name,
  );
  return (
    <PrepareProgressView
      sessionId={sessionId}
      taskId={session?.task_id}
      status={status}
      prepareState={displayPrepareState}
      visibleSteps={visibleSteps}
      environmentLabel={environmentLabel}
      hasSessionInfo={Boolean(session?.worktree_path || session?.worktree_branch)}
      expanded={expanded}
      setExpanded={setExpanded}
    />
  );
}

function usePrepareProgressDebugSnapshot(args: {
  sessionId: string;
  status: EffectiveStatus;
  autoExpand: boolean;
  expanded: boolean;
  prepareState: ReturnType<typeof usePrepareStatus>["prepareState"];
  sessionState: string;
  previous: React.MutableRefObject<PrepareSnapshot | null>;
}) {
  useEffect(() => {
    if (!isDebug()) return;
    const snapshot: PrepareSnapshot = {
      status: args.status,
      autoExpand: args.autoExpand,
      expanded: args.expanded,
      visibleSteps: args.prepareState ? args.prepareState.steps.filter(isVisibleStep).length : 0,
      hasPrepareState: Boolean(args.prepareState),
    };
    const previous = args.previous.current;
    if (!prepareSnapshotChanged(previous, snapshot)) return;
    logPrepareSnapshotChange(
      previous,
      snapshot,
      args.sessionId,
      args.prepareState?.status ?? "-",
      args.sessionState,
    );
    args.previous.current = snapshot;
  }, [args]);
}

function PrepareProgressView({
  sessionId,
  taskId,
  status,
  prepareState,
  visibleSteps,
  environmentLabel,
  hasSessionInfo,
  expanded,
  setExpanded,
}: PrepareProgressViewProps) {
  const hasFailureDetails = isPrepareProgressError(status) && Boolean(prepareState.errorMessage);
  const explainedByNotice =
    status === "failed" && failureNoticeExplainsPreparation(prepareState.steps);
  const duplicateFailureSummary = failedStepErrorDuplicatesSummary(
    prepareState.errorMessage,
    visibleSteps,
  );
  const hasExpandableContent = hasPrepareDetails(
    visibleSteps.length,
    hasSessionInfo,
    hasFailureDetails,
  );
  return (
    <div
      data-testid="prepare-progress-panel"
      data-status={status}
      data-expanded={expanded}
      className="min-w-0 max-w-full"
    >
      <ExpandableRow
        icon={<HeaderIcon status={status} quiet={explainedByNotice} />}
        keepStatusIcon={status === "preparing"}
        header={
          <PrepareProgressHeader
            status={status}
            explainedByNotice={explainedByNotice}
            prepareState={prepareState}
            visibleSteps={visibleSteps}
            environmentLabel={environmentLabel}
            hasExpandableContent={hasExpandableContent}
            expanded={expanded}
            setExpanded={setExpanded}
          />
        }
        hasExpandableContent={hasExpandableContent}
        isExpanded={expanded}
        onToggle={() => setExpanded(!expanded)}
      >
        {hasFailureDetails && !duplicateFailureSummary && (
          <pre className="mb-2 max-h-48 max-w-full overflow-y-auto whitespace-pre-wrap break-words rounded bg-muted/40 p-2 text-xs text-muted-foreground">
            {stripAnsi(prepareState.errorMessage ?? "")}
          </pre>
        )}
        <div className="space-y-1">
          {visibleSteps.map((step, index) => (
            <StepRow
              key={index}
              step={step}
              setupContinued={status !== "failed"}
              sessionId={sessionId}
              taskId={taskId}
            />
          ))}
        </div>
        <SessionInfo sessionId={sessionId} />
      </ExpandableRow>
    </div>
  );
}

function isPrepareProgressError(status: EffectiveStatus): boolean {
  return status === "failed" || status === "completed_with_error";
}

function PrepareProgressHeader({
  status,
  explainedByNotice,
  prepareState,
  visibleSteps,
  environmentLabel,
  hasExpandableContent,
  expanded,
  setExpanded,
}: Pick<
  PrepareProgressViewProps,
  "status" | "prepareState" | "visibleSteps" | "environmentLabel" | "expanded" | "setExpanded"
> & {
  explainedByNotice: boolean;
  hasExpandableContent: boolean;
}) {
  const { t } = useTranslation();
  const baseHeaderLabel = explainedByNotice
    ? t("task:environmentPreparationSteps")
    : getHeaderLabel(t, status, prepareState);
  const transfer =
    status === "preparing"
      ? visibleSteps.findLast((step) => step.status === "running")?.transfer
      : undefined;
  const headerLabel = environmentLabel
    ? `${baseHeaderLabel} · ${environmentLabel}`
    : baseHeaderLabel;
  return (
    <div className="flex min-w-0 items-center justify-between gap-2">
      <span
        data-testid="prepare-progress-toggle"
        className={cn(
          "text-xs",
          isPrepareProgressError(status) && !explainedByNotice
            ? "text-destructive"
            : "text-muted-foreground",
          "min-w-0 break-words font-medium",
        )}
      >
        <span role="status">{headerLabel}</span>
        {transfer && (
          <span className="block whitespace-nowrap tabular-nums md:ml-2 md:inline">
            {transfer.percent}% {transfer.bytes !== undefined && formatBytes(transfer.bytes)}
          </span>
        )}
      </span>
      {hasExpandableContent && (
        <button
          type="button"
          aria-expanded={expanded}
          aria-label={
            expanded ? t("task:hidePreparationDetails") : t("task:showPreparationDetails")
          }
          className="min-h-11 shrink-0 cursor-pointer whitespace-nowrap text-xs text-muted-foreground underline-offset-4 hover:underline md:min-h-0 pointer-coarse:min-h-11"
          onClick={(event) => {
            event.stopPropagation();
            setExpanded(!expanded);
          }}
        >
          {expanded ? t("task:hideDetails") : t("task:showDetails")}
        </button>
      )}
    </div>
  );
}
