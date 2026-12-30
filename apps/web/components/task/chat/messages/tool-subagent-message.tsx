"use client";

import { memo, useMemo } from "react";
import { IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { cn } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import type { SubagentRun } from "@/lib/types/subagent-run";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import type { SubagentTaskPayload, ToolCallMetadata } from "@/components/task/chat/types";
import {
  deriveAgentState,
  matchSubagentWorkload,
  type AgentState,
  runFinishedAt,
} from "@/lib/subagents/subagent-views";
import { isTerminalToolCallStatus } from "@/lib/utils/tool-call-status";
import { normalizeToolCallStatus } from "./tool-status";
import {
  AgentStateIcon,
  agentStateLabelKey,
  computeAgentDurationMs,
  formatAgentDuration,
  isAgentLive,
  useAgentClock,
} from "../subagents/agent-row-status";
import { agentRowMiddleText, firstResultLine } from "../subagents/agent-row-text";
import { useAgentLatestStep } from "../subagents/use-agent-latest-step";
import { useOpenAgent } from "../subagents/open-agent";

type ToolSubagentMessageProps = {
  comment: Message;
  childMessages: Message[];
  isContainingTurnActive?: boolean;
};

function arePropsEqual(
  prevProps: ToolSubagentMessageProps,
  nextProps: ToolSubagentMessageProps,
): boolean {
  return (
    prevProps.comment === nextProps.comment &&
    prevProps.childMessages === nextProps.childMessages &&
    prevProps.isContainingTurnActive === nextProps.isContainingTurnActive
  );
}

const LIVE_SUBAGENT_PAYLOAD_STATUSES = new Set([
  "pendingInit",
  "started",
  "async_launched",
  "running",
]);

// Mirrors backend subagentStatusTerminal: Codex session statuses that mean the
// nested task has already settled, even while the parent turn is still active.
const TERMINAL_SUBAGENT_PAYLOAD_STATUSES = new Set([
  "completed",
  "failed",
  "cancelled",
  "errored",
  "interrupted",
  "shutdown",
  "notFound",
]);

function isSubagentPayloadTerminal(status: string | undefined): boolean {
  if (!status) return false;
  return TERMINAL_SUBAGENT_PAYLOAD_STATUSES.has(status) || isTerminalToolCallStatus(status);
}

function isSubagentPayloadLive(status: string | undefined): boolean {
  if (!status) return false;
  if (LIVE_SUBAGENT_PAYLOAD_STATUSES.has(status)) return true;
  return !isSubagentPayloadTerminal(status);
}

export function isSubagentEffectivelyActive(
  metadata: ToolCallMetadata | undefined,
  isContainingTurnActive: boolean,
): boolean {
  const payloadStatus = metadata?.normalized?.subagent_task?.status;
  if (payloadStatus === "unknown") return false;
  if (payloadStatus && isSubagentPayloadTerminal(payloadStatus)) return false;

  const status = metadata?.status;
  if (status === "unknown") return false;
  if (status === "running") return true;

  const normalized = normalizeToolCallStatus(status);
  if (normalized === "error" || normalized === "cancelled") return false;

  if (!isContainingTurnActive) return false;

  if (status === "in_progress" || isSubagentPayloadLive(payloadStatus)) return true;
  return false;
}

/** Removes a description that opens by restating the already-shown subagent type. */
export function stripSubagentTypePrefix(description: string, subagentType: string): string {
  const normalize = (value: string) => value.toLowerCase().replace(/[\s\-_]+/g, "");
  const target = normalize(subagentType);
  if (!target) return description;
  let consumed = "";
  for (let i = 0; i < description.length; i++) {
    consumed += normalize(description[i]);
    if (consumed.length < target.length) continue;
    if (consumed !== target) return description;
    const rest = description.slice(i + 1);
    if (rest !== "" && !/^[\s:]/.test(rest)) return description;
    return rest.replace(/^[\s:]+/, "");
  }
  return description;
}

function nonEmpty(value: string | null | undefined): string | undefined {
  if (!value) return undefined;
  return value.trim() ? value : undefined;
}

function firstNonEmpty(...values: Array<string | null | undefined>): string | undefined {
  for (const value of values) {
    const found = nonEmpty(value);
    if (found) return found;
  }
  return undefined;
}

function orDefault(value: string | undefined, fallback: string): string {
  return nonEmpty(value) ?? fallback;
}

function resultPreview(resultText: string | undefined): string | undefined {
  const line = firstResultLine(resultText);
  if (!line) return undefined;
  return line;
}

function subagentTaskFromMetadata(metadata: ToolCallMetadata | undefined) {
  return metadata?.normalized?.subagent_task;
}

function subagentRunFromMessage(
  comment: Message,
  taskInput: SubagentTaskPayload | undefined,
): SubagentRun {
  const metadata: ToolCallMetadata = (comment.metadata as ToolCallMetadata | undefined) ?? {};
  const task: SubagentTaskPayload = taskInput ?? {};
  const result = task.result_text;
  return {
    tool_call_id: orDefault(metadata.tool_call_id, comment.id),
    parent_tool_call_id: metadata.parent_tool_call_id,
    source_message_id: comment.id,
    title: firstNonEmpty(task.description, comment.content),
    subagent_type: nonEmpty(task.subagent_type),
    model: nonEmpty(task.model),
    total_tokens: task.total_tokens,
    tool_use_count: task.tool_use_count,
    duration_ms: task.duration_ms,
    agent_id: nonEmpty(task.agent_id),
    child_session_id: nonEmpty(task.child_session_id),
    tool_status: metadata.status,
    agent_status: task.status,
    is_async: Boolean(task.is_async) || task.status === "async_launched",
    observed_at: comment.created_at,
    updated_at: orDefault(comment.updated_at, comment.created_at),
    result_preview: resultPreview(result),
    has_details: Boolean(task.prompt || result),
  };
}

function resolveRowTitle(
  storedRun: SubagentRun | null,
  task: SubagentTaskPayload | undefined,
  comment: Message,
  fallback: string,
): string {
  const rawTitle = firstNonEmpty(storedRun?.title, task?.description, comment.content) ?? fallback;
  const subagentType = firstNonEmpty(storedRun?.subagent_type, task?.subagent_type);
  const stripped = stripSubagentTypePrefix(rawTitle, subagentType ?? "").trim();
  return stripped || rawTitle;
}

function resolveRowResult(
  storedRun: SubagentRun | null,
  task: SubagentTaskPayload | undefined,
  syntheticRun: SubagentRun,
): string {
  return (
    firstNonEmpty(task?.result_text, storedRun?.result_preview, syntheticRun.result_preview) ?? ""
  );
}

function resolveRowDuration({
  effectiveRun,
  storedRun,
  workload,
  state,
  now,
}: {
  effectiveRun: SubagentRun;
  storedRun: SubagentRun | null;
  workload: WorkloadRunObservation | null;
  state: AgentState;
  now: number;
}): number | undefined {
  const startedAt =
    firstNonEmpty(storedRun?.observed_at, workload?.started_at) ?? effectiveRun.observed_at;
  const finishedAt = runFinishedAt(effectiveRun, workload ?? undefined, state);
  return computeAgentDurationMs({
    durationMs: effectiveRun.duration_ms,
    startedAt,
    finishedAt,
    now,
    live: isAgentLive(state),
  });
}

function useMatchedSubagentState({
  comment,
  metadata,
  isContainingTurnActive,
}: {
  comment: Message;
  metadata: ToolCallMetadata | undefined;
  isContainingTurnActive: boolean;
}) {
  const task = subagentTaskFromMetadata(metadata);
  const syntheticRun = useMemo(() => subagentRunFromMessage(comment, task), [comment, task]);
  const sessionKey = comment.session_id;
  const storedRun = useAppStore((state) =>
    sessionKey
      ? (state.subagents.runsBySessionId[sessionKey]?.find(
          (run) => run.tool_call_id === syntheticRun.tool_call_id,
        ) ?? null)
      : null,
  );
  const effectiveRun = storedRun ?? syntheticRun;
  const workload = useAppStore<WorkloadRunObservation | null>((state) =>
    sessionKey
      ? (state.backgroundWork.workloadsBySessionId[sessionKey]?.find((candidate) =>
          matchSubagentWorkload(effectiveRun, candidate),
        ) ?? null)
      : null,
  );
  const state = deriveAgentState({
    run: effectiveRun,
    workload,
    turnActive: isContainingTurnActive,
  });
  return { task, syntheticRun, storedRun, effectiveRun, workload, state };
}

function useSubagentRowState({
  comment,
  metadata,
  childMessages,
  isContainingTurnActive,
}: {
  comment: Message;
  metadata: ToolCallMetadata | undefined;
  childMessages: Message[];
  isContainingTurnActive: boolean;
}) {
  const { t } = useTranslation();
  const matched = useMatchedSubagentState({ comment, metadata, isContainingTurnActive });
  const clockNow = useAgentClock(isAgentLive(matched.state));
  const now = isAgentLive(matched.state) ? clockNow : Date.now();
  const resultText = resolveRowResult(matched.storedRun, matched.task, matched.syntheticRun);
  const latestStep = useAgentLatestStep(
    comment.session_id,
    matched.effectiveRun.tool_call_id,
    comment.id,
    matched.state === "running",
  );
  const title = resolveRowTitle(matched.storedRun, matched.task, comment, t("task:subagent"));
  const middle = agentRowMiddleText(matched.state, latestStep, firstResultLine(resultText), t);
  const durationMs = resolveRowDuration({
    effectiveRun: matched.effectiveRun,
    storedRun: matched.storedRun,
    workload: matched.workload,
    state: matched.state,
    now,
  });
  return {
    state: matched.state,
    title,
    middle,
    durationText: formatAgentDuration(durationMs, t),
    hasDetails: Boolean(
      matched.task?.prompt ||
      resultText ||
      childMessages.length > 0 ||
      matched.storedRun?.has_details ||
      matched.syntheticRun.has_details,
    ),
  };
}

function RowContent({
  state,
  title,
  middle,
  durationText,
  openable,
}: {
  state: AgentState;
  title: string;
  middle: string;
  durationText: string | undefined;
  openable: boolean;
}) {
  return (
    <>
      <AgentStateIcon state={state} />
      <span
        data-testid="subagent-row-title"
        className="min-w-0 max-w-[50%] shrink-0 truncate text-foreground"
      >
        {title}
      </span>
      <span
        data-testid="subagent-row-step"
        className="min-w-0 flex-1 truncate text-muted-foreground"
      >
        {middle}
      </span>
      {durationText && (
        <span
          data-testid="subagent-row-duration"
          className="shrink-0 tabular-nums text-muted-foreground"
        >
          {durationText}
        </span>
      )}
      {openable && (
        <IconChevronRight
          aria-hidden="true"
          size={14}
          data-testid="subagent-row-chevron"
          className="shrink-0 text-muted-foreground"
        />
      )}
    </>
  );
}

export const ToolSubagentMessage = memo(function ToolSubagentMessage({
  comment,
  childMessages,
  isContainingTurnActive = false,
}: ToolSubagentMessageProps) {
  const { t } = useTranslation();
  const metadata = comment.metadata as ToolCallMetadata | undefined;
  const row = useSubagentRowState({
    comment,
    metadata,
    childMessages,
    isContainingTurnActive,
  });
  const openAgent = useOpenAgent();
  const stateLabel = t(agentStateLabelKey(row.state));
  const titleAttr = row.middle ? `${row.title}: ${row.middle}` : row.title;
  const rowClass = cn(
    "-mx-2 flex h-7 w-[calc(100%+1rem)] min-w-0 items-center gap-2.5 overflow-hidden whitespace-nowrap rounded px-2 text-left text-xs max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
    row.hasDetails &&
      "cursor-pointer transition-colors hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
  );
  const content = (
    <RowContent
      state={row.state}
      title={row.title}
      middle={row.middle}
      durationText={row.durationText}
      openable={row.hasDetails}
    />
  );

  if (!row.hasDetails) {
    return (
      <div data-testid="subagent-row" data-state={row.state} title={titleAttr} className={rowClass}>
        {content}
      </div>
    );
  }

  const callId = metadata?.tool_call_id ?? comment.id;
  const ariaLabel = `${t("task:agentOpen")}, ${row.title}, ${stateLabel}`;
  return (
    <button
      type="button"
      data-testid="subagent-row"
      data-state={row.state}
      title={titleAttr}
      aria-label={ariaLabel}
      className={rowClass}
      onClick={(event) =>
        openAgent(
          {
            sessionId: comment.session_id,
            callId,
            title: row.title,
          },
          event.currentTarget,
        )
      }
    >
      {content}
    </button>
  );
}, arePropsEqual);
