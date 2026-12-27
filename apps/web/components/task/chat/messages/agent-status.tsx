"use client";

import type { TFunction } from "i18next";
import { useMemo } from "react";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import type { Message, TaskSessionState } from "@/lib/types/http";
import { useSessionTurn } from "@/hooks/domains/session/use-session-turn";
import { useAppStore } from "@/components/state-provider";
import { timelineMessages } from "@/lib/state/slices/session/timeline";
import { SessionErrorDetails } from "@/components/task/session-error-details";
import { hasSessionRecoveryMessage } from "@/lib/session-recovery-presentation";
import { readLastAgentError } from "@/lib/session-last-agent-error";
import { GridSpinner } from "@/components/grid-spinner";
import { resolveAgentErrorLabelKey } from "./agent-error-label";
import { useTranslation } from "react-i18next";
import { useActivityDisplay } from "./agent-status-mode";
import { formatDuration, TurnElapsedTime } from "./turn-elapsed-time";

type AgentStatusProps = {
  hideDuration?: boolean;
  sessionState?: TaskSessionState;
  sessionId: string | null;
  messages?: Message[];
  isWorking?: boolean;
  /** A foreground activity group already shows the live status. */
  suppressRunningStatus?: boolean;
};

// Labels are catalog keys, not copy: this table is built at module load, where
// a `t()` call would freeze at the boot locale. They resolve at render.
type StatusConfig = {
  labelKey: string;
  dynamicLabel?: boolean;
  icon: "spinner" | "error" | "warning" | null;
};

const RUNNING_LABEL_KEY = "task:agentIsRunning";

const STATE_CONFIG: Record<TaskSessionState, StatusConfig> = {
  CREATED: { labelKey: "", icon: null },
  STARTING: { labelKey: "task:agentIsStarting", dynamicLabel: true, icon: "spinner" },
  RUNNING: { labelKey: RUNNING_LABEL_KEY, icon: "spinner" },
  IDLE: { labelKey: "", icon: null },
  WAITING_FOR_INPUT: { labelKey: "", icon: null },
  COMPLETED: { labelKey: "", icon: null },
  FAILED: { labelKey: "task:agentHasEncounteredAnError", icon: "error" },
  CANCELLED: { labelKey: "", icon: null },
};

const BACKGROUND_WORK_CONFIG: StatusConfig = {
  labelKey: "task:backgroundWorkIsRunning",
  icon: "spinner",
};

export function resolveAgentStatusConfig(
  sessionState: TaskSessionState | undefined,
  isWorking: boolean,
  hasBackgroundWork = false,
): StatusConfig | null {
  // Background work shows through two coarse states (ADR-0049): a RUNNING
  // session whose foreground turn has yielded, and a WAITING_FOR_INPUT session
  // holding detached work. Both must read "background", not the coarse label.
  if (isWorking && sessionState === "WAITING_FOR_INPUT") return BACKGROUND_WORK_CONFIG;
  if (isWorking && sessionState === "RUNNING" && hasBackgroundWork) return BACKGROUND_WORK_CONFIG;
  return sessionState ? STATE_CONFIG[sessionState] : null;
}

/**
 * Calculate turn duration from messages as a fallback when turn data is not available.
 * Finds the last user message and the last agent message to estimate duration.
 */
function calculateTurnDurationFromMessages(messages: Message[]): string | null {
  if (messages.length < 2) return null;

  // Find last agent message
  let lastAgentMsg: Message | null = null;
  let lastUserMsgBeforeAgent: Message | null = null;

  for (let i = messages.length - 1; i >= 0; i--) {
    const msg = messages[i];
    if (!lastAgentMsg && msg.author_type === "agent") {
      lastAgentMsg = msg;
    } else if (lastAgentMsg && msg.author_type === "user") {
      lastUserMsgBeforeAgent = msg;
      break;
    }
  }

  if (!lastAgentMsg || !lastUserMsgBeforeAgent) return null;

  const startTime = new Date(lastUserMsgBeforeAgent.created_at).getTime();
  const endTime = new Date(lastAgentMsg.created_at).getTime();
  const durationSeconds = Math.floor((endTime - startTime) / 1000);

  if (durationSeconds < 0) return null;
  return formatDuration(durationSeconds);
}

function AgentErrorStatus({
  config,
  sessionId,
}: {
  config: { labelKey: string };
  sessionId: string | null;
}) {
  const { t } = useTranslation();
  const errorMessage = useAppStore((state) =>
    sessionId
      ? (state.taskSessions.items[sessionId]?.error_message as string | undefined)
      : undefined,
  );
  const displayLabel = t(resolveAgentErrorLabelKey(errorMessage, config.labelKey));
  return (
    <div className="min-w-0 rounded-lg border border-destructive/20 bg-destructive/10 p-3 text-xs text-destructive">
      <div className="flex items-start gap-2">
        <IconAlertCircle className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="min-w-0 wrap-anywhere font-medium">{displayLabel}</span>
      </div>
      {errorMessage && <SessionErrorDetails>{errorMessage}</SessionErrorDetails>}
    </div>
  );
}

function AgentWarningStatus({ config }: { config: { label: string } }) {
  return (
    <div
      className="flex items-center gap-2 px-3 py-2 rounded-lg text-xs bg-yellow-500/10 text-yellow-600 dark:text-yellow-500 border border-yellow-500/20"
      role="status"
      aria-label={config.label}
    >
      <IconAlertTriangle className="h-3.5 w-3.5 flex-shrink-0" aria-hidden="true" />
      <span className="font-medium">{config.label}</span>
    </div>
  );
}

function AgentRunningStatus({
  config,
  sessionId,
}: {
  config: { label: string };
  sessionId: string | null;
}) {
  return (
    <div className="py-2" role="status" aria-label={config.label} aria-atomic="true">
      <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
        {config.label}
        <span className="inline-flex items-center" aria-hidden="true">
          <GridSpinner className="text-muted-foreground" />
        </span>
        <TurnElapsedTime sessionId={sessionId} />
      </span>
    </div>
  );
}

function useAgentStatusData(sessionId: string | null, messages: Message[]) {
  const { lastTurnDuration, isActive: isTurnActive } = useSessionTurn(sessionId);
  const fallbackDuration = useMemo(() => {
    if (lastTurnDuration) return null;
    return calculateTurnDurationFromMessages(messages);
  }, [messages, lastTurnDuration]);
  return { isTurnActive, displayDuration: lastTurnDuration?.formatted ?? fallbackDuration };
}

function renderActiveStatus(
  config: { label: string; labelKey: string; icon: string },
  sessionId: string | null,
): React.ReactNode {
  switch (config.icon) {
    case "error":
      return <AgentErrorStatus config={config} sessionId={sessionId} />;
    case "warning":
      return <AgentWarningStatus config={config} />;
    case "spinner":
      return <AgentRunningStatus config={config} sessionId={sessionId} />;
    default:
      return null;
  }
}

function useAgentLabel(sessionId: string | null, dynamicLabel?: boolean): string | null {
  const agentProfileId = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.agent_profile_id : undefined,
  ) as string | undefined;
  const agentProfiles = useAppStore((state) => state.agentProfiles.items);
  if (!dynamicLabel || !agentProfileId) return null;
  const profile = agentProfiles.find((p) => p.id === agentProfileId);
  return profile ? profile.label.split(" \u2022 ")[0] : null;
}

/** Whether the session's own turn is running, rather than detached background work. */
export function isForegroundRunning(
  sessionState: TaskSessionState | undefined,
  isWorking: boolean,
  hasBackgroundWork: boolean,
) {
  const config = resolveAgentStatusConfig(sessionState, isWorking, hasBackgroundWork);
  return config?.labelKey === RUNNING_LABEL_KEY;
}

function renderRegularStatus(
  config: StatusConfig | null,
  agentLabel: string | null,
  sessionId: string | null,
  runningData: ReturnType<typeof useAgentStatusData>,
  t: TFunction,
): React.ReactNode {
  if (config?.icon) {
    const label = agentLabel ? t("task:startingAgent", { agentLabel }) : t(config.labelKey);
    return renderActiveStatus({ label, labelKey: config.labelKey, icon: config.icon }, sessionId);
  }
  const displayDuration = runningData.displayDuration;
  if (!runningData.isTurnActive && displayDuration) {
    return (
      <div className="flex items-center gap-2 py-2">
        <span className="inline-flex items-center gap-2 text-xs text-muted-foreground tabular-nums">
          {displayDuration}
        </span>
      </div>
    );
  }
  return null;
}

export function AgentStatus({
  hideDuration,
  sessionState,
  sessionId,
  messages = [],
  isWorking = false,
  suppressRunningStatus = false,
}: AgentStatusProps) {
  const { t } = useTranslation();
  const hasBackgroundWork = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId]?.foreground_activity === "background" : false,
  );
  const recoveryOwned = useAppStore((state) => {
    if (!sessionId) return false;
    const error = readLastAgentError(state.taskSessions.items[sessionId]?.metadata);
    return hasSessionRecoveryMessage(
      timelineMessages(state.messages, sessionId) ?? [],
      sessionId,
      error?.stamp,
    );
  });
  const activityDisplay = useActivityDisplay();
  const config = resolveAgentStatusConfig(sessionState, isWorking, hasBackgroundWork);
  const agentLabel = useAgentLabel(sessionId, config?.dynamicLabel);

  const runningData = useAgentStatusData(sessionId, messages);

  if (config?.icon === "error" && recoveryOwned) return null;
  if (suppressRunningStatus) return null;
  if (activityDisplay && isForegroundRunning(sessionState, isWorking, hasBackgroundWork)) {
    return <AgentRunningStatus config={{ label: t("task:working") }} sessionId={sessionId} />;
  }
  if (hideDuration && !config?.icon) return null;
  return renderRegularStatus(config, agentLabel, sessionId, runningData, t);
}
