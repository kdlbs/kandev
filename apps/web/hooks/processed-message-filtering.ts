import {
  type ClarificationRequestMetadata,
  type Message,
  type MessageType,
} from "@/lib/types/http";
import type { RichMetadata, ToolCallMetadata, TodoSnapshot } from "@/components/task/chat/types";
import {
  findPendingClarification,
  isPendingClarificationMessage,
  type PendingClarificationScope,
} from "@/lib/utils/pending-clarification";
import { isDismissedGitPushErrorMessage } from "@/lib/utils/git-push-error-message";
import {
  isAutomaticPermissionPresentation,
  permissionPresentationFromMetadata,
} from "@/lib/permissions/presentation";
import visibleMessageTypes from "@kandev/types/unread-message-visible-types.json";

/** Transcript-visible message types. The backend unread predicate requires the
 *  same set, so both sides read the shared manifest. */
const VISIBLE_MESSAGE_TYPES: ReadonlySet<string> = new Set<string>(visibleMessageTypes);

/** A notice rendered after the transcript with its action buttons, such as a
 *  git-failure, stall, or transient-retry notice. Recovery cards stay inline. */
export function isFooterActionMessage(message: Message): boolean {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  return Array.isArray(metadata?.actions) && !metadata?.recovery_actions;
}

function isVisibleMessageType(type: MessageType | undefined): boolean {
  return !type || VISIBLE_MESSAGE_TYPES.has(type);
}

function isPermissionVisible(message: Message, toolCallIds: Set<string>): boolean {
  const metadata = message.metadata as
    | { tool_call_id?: string; status?: string; permission_presentation?: unknown }
    | undefined;
  if (isAutomaticPermissionPresentation(permissionPresentationFromMetadata(metadata))) return false;
  const toolCallId = metadata?.tool_call_id;
  if (toolCallId && toolCallIds.has(toolCallId)) return false;
  const status = metadata?.status;
  if (status === "approved" || status === "denied" || status === "cancelled") return false;
  return true;
}

export function buildToolCallIds(messages: Message[]): Set<string> {
  const set = new Set<string>();
  for (const message of messages) {
    if (message.type === "tool_call") {
      const toolCallId = (message.metadata as { tool_call_id?: string } | undefined)?.tool_call_id;
      if (toolCallId) set.add(toolCallId);
    }
  }
  return set;
}

export function buildPermissionsByToolCallId(messages: Message[]): Map<string, Message> {
  const map = new Map<string, Message>();
  for (const message of messages) {
    if (message.type === "permission_request") {
      const toolCallId = (message.metadata as { tool_call_id?: string } | undefined)?.tool_call_id;
      if (toolCallId) map.set(toolCallId, message);
    }
  }
  return map;
}

export function buildChildrenByParentToolCallId(messages: Message[]): Map<string, Message[]> {
  const map = new Map<string, Message[]>();
  for (const message of messages) {
    const metadata = message.metadata as ToolCallMetadata | undefined;
    const parentId = metadata?.parent_tool_call_id;
    if (parentId) {
      const children = map.get(parentId) || [];
      children.push(message);
      map.set(parentId, children);
    }
  }
  return map;
}

/** Messages that an agent's own view shows instead of a standalone chat row. */
export function buildSubagentChildIds(
  childrenByParentToolCallId: Map<string, Message[]>,
  toolCallIds: ReadonlySet<string>,
): Set<string> {
  const children = [...childrenByParentToolCallId.values()].flat();
  const nestedCallIds = new Set(children.map((child) => child.metadata?.tool_call_id));
  const set = new Set<string>();
  for (const [parentId, messages] of childrenByParentToolCallId) {
    // A chat row shows its own agent's request. A nested agent has no chat row.
    const hasChatRow = toolCallIds.has(parentId) && !nestedCallIds.has(parentId);
    for (const message of messages) {
      if (message.type !== "permission_request" || hasChatRow) set.add(message.id);
    }
  }
  return set;
}

function isRecoveryMessage(message: Message): boolean {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  return metadata?.recovery_actions === true;
}

function recoveryMessageStamp(message: Message): string | null {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  for (const key of ["recovery_stamp", "error_stamp", "failure_stamp"]) {
    const value = metadata?.[key];
    if (typeof value === "string" && value !== "") return value;
  }
  return null;
}

function deduplicateRecoveryMessages(messages: Message[]): Message[] {
  const seenStamps = new Set<string>();
  return messages.filter((message) => {
    if (!isRecoveryMessage(message)) return true;
    const stamp = recoveryMessageStamp(message);
    if (!stamp || seenStamps.has(stamp)) return !stamp;
    seenStamps.add(stamp);
    return true;
  });
}

function agentPlanCorrelationKey(message: Message): string | null {
  if (message.type !== "agent_plan") return null;
  const metadata = message.metadata as { tool_call_id?: unknown } | undefined;
  const toolCallId = metadata?.tool_call_id;
  return typeof toolCallId === "string" && toolCallId.startsWith("agent-plan:") ? toolCallId : null;
}

function collapseCorrelatedAgentPlans(messages: Message[]): Message[] {
  const latestIndexByCorrelation = new Map<string, number>();
  for (const [index, message] of messages.entries()) {
    const correlation = agentPlanCorrelationKey(message);
    if (correlation) latestIndexByCorrelation.set(correlation, index);
  }
  if (latestIndexByCorrelation.size === 0) return messages;
  return messages.filter((message, index) => {
    const correlation = agentPlanCorrelationKey(message);
    return !correlation || latestIndexByCorrelation.get(correlation) === index;
  });
}

function collapseLegacyAgentPlanPrefixes(messages: Message[]): Message[] {
  const collapsed: Message[] = [];
  for (const message of messages) {
    const previous = collapsed[collapsed.length - 1];
    const isLegacyPrefix =
      previous?.type === "agent_plan" &&
      message.type === "agent_plan" &&
      !agentPlanCorrelationKey(previous) &&
      !agentPlanCorrelationKey(message) &&
      Boolean(previous.turn_id) &&
      previous.turn_id === message.turn_id &&
      previous.content !== message.content &&
      message.content.startsWith(previous.content);
    if (isLegacyPrefix) {
      collapsed[collapsed.length - 1] = message;
    } else {
      collapsed.push(message);
    }
  }
  return collapsed;
}

function collapseAgentPlanSnapshots(messages: Message[]): Message[] {
  return collapseLegacyAgentPlanPrefixes(collapseCorrelatedAgentPlans(messages));
}

export function isAgentBootResumeMessage(message: Message): boolean {
  if (message.type !== "script_execution") return false;
  const metadata = message.metadata as { script_type?: string; is_resuming?: boolean } | undefined;
  return metadata?.script_type === "agent_boot" && metadata?.is_resuming === true;
}

type AgentBootMetadata = {
  script_type?: string;
  is_resuming?: boolean;
  status?: string;
  exit_code?: number;
};

export type ScriptExecutionOutcomeMetadata = Pick<AgentBootMetadata, "status" | "exit_code">;

/** True when a script execution row reports a zero or absent exit code. */
export function isSuccessfulScriptExecutionMetadata(
  metadata: ScriptExecutionOutcomeMetadata | undefined,
): boolean {
  return (
    metadata?.status === "exited" && (metadata.exit_code === 0 || metadata.exit_code === undefined)
  );
}

const SELECTION_FAILURE_CODES = new Set([
  "model_unavailable",
  "model_selection_failed",
  "permission_mode_failed",
  "permission_mode_unconfirmed",
  "permission_mode_mismatch",
  "thinking_level_unavailable",
  "thinking_level_failed",
  "thinking_level_mismatch",
  "thinking_level_unconfirmed",
]);

export function isSelectionFailureRecoveryMetadata(value: unknown): boolean {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const metadata = value as Record<string, unknown>;
  const causes = Array.isArray(metadata.causes) ? metadata.causes : [];
  return [metadata.failure_code, metadata.code, ...causes.map(selectionCauseCode)].some(
    (code) => typeof code === "string" && SELECTION_FAILURE_CODES.has(code),
  );
}

function selectionCauseCode(value: unknown): unknown {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  return (value as Record<string, unknown>).code;
}

/** True when a script_execution row reports an agent that finished booting
 *  successfully, whether resumed or freshly started. Mirrors the success rule
 *  the boot header renders with (script-execution-message.tsx): an "exited"
 *  status carrying a zero or absent exit code. */
export function isSuccessfulAgentBootMessage(message: Message): boolean {
  if (!isAgentBootMessage(message)) return false;
  const metadata = message.metadata as AgentBootMetadata | undefined;
  return isSuccessfulScriptExecutionMetadata(metadata);
}

/** True when a resolved usage-limit row is still the last action in its resumed conversation. */
export function canContinueAfterRecovery(
  messages: readonly Message[] | undefined,
  comment: Message,
): boolean {
  if (!messages) return false;
  const failureIndex = messages.findIndex((message) => message.id === comment.id);
  if (failureIndex === -1) return false;
  const laterMessages = messages.slice(failureIndex + 1);
  if (
    laterMessages.some(
      (message) =>
        message.author_type === "user" || isRealAgentOutput(message) || isRecoveryMessage(message),
    )
  ) {
    return false;
  }
  const laterBoots = laterMessages.filter(isAgentBootMessage);
  const latestBoot = laterBoots[laterBoots.length - 1];
  return (
    latestBoot !== undefined &&
    laterBoots.every(isAgentBootResumeMessage) &&
    isSuccessfulAgentBootMessage(latestBoot) &&
    isAgentBootResumeMessage(latestBoot)
  );
}

/** True when a message is an agent boot row, whatever its outcome. */
function isAgentBootMessage(message: Message): boolean {
  if (message.type !== "script_execution") return false;
  const metadata = message.metadata as AgentBootMetadata | undefined;
  return metadata?.script_type === "agent_boot";
}

/** True when an agent boot after `afterCreatedAt` reported a failure — the signal that a
 *  requested recovery did not take, so its card must come back. */
export function hasFailedAgentBootAfter(
  messages: Message[] | undefined,
  afterCreatedAt: string | undefined,
): boolean {
  const failedAt = Date.parse(afterCreatedAt ?? "");
  if (Number.isNaN(failedAt) || !messages?.length) return false;
  return messages.some((message) => {
    if (!isAgentBootMessage(message) || isSuccessfulAgentBootMessage(message)) return false;
    const metadata = message.metadata as AgentBootMetadata | undefined;
    if (metadata?.status !== "failed" && metadata?.status !== "exited") return false;
    const bootedAt = Date.parse(message.created_at ?? "");
    return !Number.isNaN(bootedAt) && bootedAt > failedAt;
  });
}

/** True when the agent was successfully (re)established after `afterCreatedAt`.
 *  A recovery card is persisted against the failure that produced it, so this is
 *  the durable signal that the card is stale. Unlike an in-memory acknowledgment
 *  of the Resume click it survives a reload or task switch, and it also covers
 *  the auto-resume-on-open path where no button was ever pressed. */
export function hasSuccessfulAgentBootAfter(
  messages: Message[] | undefined,
  afterCreatedAt: string | undefined,
  errorStamp?: string,
  requireExactStamp = false,
  sessionMetadata?: Record<string, unknown> | null,
): boolean {
  if (errorStamp) {
    return hasSessionRecoveryResolutionAfter(sessionMetadata, afterCreatedAt, errorStamp);
  }
  if (requireExactStamp) return false;
  const failedAt = Date.parse(afterCreatedAt ?? "");
  if (Number.isNaN(failedAt) || !messages?.length) return false;
  return messages.some((message) => {
    if (!isSuccessfulAgentBootMessage(message)) return false;
    const bootedAt = Date.parse(message.created_at ?? "");
    return !Number.isNaN(bootedAt) && bootedAt > failedAt;
  });
}

/** True when session metadata records a successful boot after a recovery card. */
export function hasSessionRecoveryResolutionAfter(
  metadata: Record<string, unknown> | null | undefined,
  afterCreatedAt: string | undefined,
  errorStamp?: string,
  messages?: readonly {
    type?: string;
    metadata?: Record<string, unknown> | null;
  }[],
  requireExactStamp = false,
): boolean {
  const failedAt = Date.parse(afterCreatedAt ?? "");
  if (Number.isNaN(failedAt)) return false;
  if (errorStamp) {
    const entries = Array.isArray(metadata?.recovery_resolutions)
      ? metadata.recovery_resolutions.slice(-16)
      : [];
    return entries.some((entry) => {
      if (!entry || typeof entry !== "object" || Array.isArray(entry)) return false;
      const resolution = entry as Record<string, unknown>;
      const resolvedStamp = resolution.error_stamp;
      const resolvedAt = Date.parse(
        typeof resolution.resolved_at === "string" ? resolution.resolved_at : "",
      );
      return (
        isSafeRecoveryStamp(resolvedStamp) &&
        resolvedStamp === errorStamp &&
        isHostResumeAttemptID(resolution.attempt_id) &&
        !Number.isNaN(resolvedAt) &&
        resolvedAt > failedAt
      );
    });
  }
  if (requireExactStamp) return false;
  const resolvedAt = Date.parse(
    typeof metadata?.recovery_resolved_at === "string" ? metadata.recovery_resolved_at : "",
  );
  return !Number.isNaN(resolvedAt) && !Number.isNaN(failedAt) && resolvedAt > failedAt;
}

function isSafeRecoveryStamp(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    value.length <= 256 &&
    value.trim() === value &&
    !/[\u0000-\u001f\u007f]/u.test(value)
  );
}

function isHostResumeAttemptID(value: unknown): value is string {
  const match = typeof value === "string" ? /^resume-(0|[1-9][0-9]{0,19})$/u.exec(value) : null;
  if (!match) return false;
  const sequence = match[1];
  return sequence.length < 20 || sequence <= "18446744073709551615";
}

export function isSetupScriptMessage(message: Message): boolean {
  if (message.type !== "script_execution") return false;
  const metadata = message.metadata as { script_type?: string } | undefined;
  return metadata?.script_type === "setup";
}

export function deduplicateAgentBootResumes(messages: Message[]): Message[] {
  let lastResumeIndex = -1;
  for (let index = messages.length - 1; index >= 0; index--) {
    if (isAgentBootResumeMessage(messages[index])) {
      lastResumeIndex = index;
      break;
    }
  }
  if (lastResumeIndex === -1) return messages;
  return messages.filter(
    (message, index) => !isAgentBootResumeMessage(message) || index === lastResumeIndex,
  );
}

function findLatestTodoIdsByTurn(messages: Message[]): Map<string, string> {
  const latest = new Map<string, string>();
  for (const message of messages) {
    if (message.type === "todo" && message.turn_id) {
      latest.set(message.turn_id, message.id);
    }
  }
  return latest;
}

function collectPriorSnapshotsByLatestId(
  messages: Message[],
  latestTodoIdByTurn: Map<string, string>,
): Map<string, TodoSnapshot[]> {
  const previousByLatestId = new Map<string, TodoSnapshot[]>();
  for (const message of messages) {
    if (message.type !== "todo" || !message.turn_id) continue;
    const latestId = latestTodoIdByTurn.get(message.turn_id);
    if (!latestId || latestId === message.id) continue;
    const snapshot: TodoSnapshot = {
      todos: (message.metadata as RichMetadata | undefined)?.todos ?? [],
      created_at: message.created_at,
    };
    if (!previousByLatestId.has(latestId)) previousByLatestId.set(latestId, []);
    previousByLatestId.get(latestId)!.push(snapshot);
  }
  return previousByLatestId;
}

export function collapseTodoSnapshotsPerTurn(messages: Message[]): Message[] {
  const latestTodoIdByTurn = findLatestTodoIdsByTurn(messages);
  if (latestTodoIdByTurn.size === 0) return messages;
  const previousByLatestId = collectPriorSnapshotsByLatestId(messages, latestTodoIdByTurn);
  return messages.flatMap((message) => {
    if (message.type !== "todo" || !message.turn_id) return [message];
    if (latestTodoIdByTurn.get(message.turn_id) !== message.id) return [];
    const previous = previousByLatestId.get(message.id);
    if (!previous || previous.length === 0) return [message];
    return [{ ...message, metadata: { ...message.metadata, previous_todo_snapshots: previous } }];
  });
}

const EMPTY_TURN_SUPERSEDING_TYPES: Set<MessageType> = new Set([
  "tool_call",
  "tool_edit",
  "tool_read",
  "tool_search",
  "tool_execute",
  "agent_plan",
  "todo",
  "permission_request",
  "clarification_request",
]);

/** Mirrors the backend's turnHadAgentOutput allowlist (service_turns.go): agent-authored
 *  output that counts as real, user-visible turn content. Lifecycle "status" /
 *  "script_execution" / "thinking" rows never count. */
function isRealAgentOutput(message: Message): boolean {
  if (message.author_type !== "agent") return false;
  if (!message.type || message.type === "message" || message.type === "content") {
    return message.content.trim() !== "";
  }
  return EMPTY_TURN_SUPERSEDING_TYPES.has(message.type);
}

function isEmptyTurnNotice(message: Message): boolean {
  return (message.metadata as { empty_turn?: boolean } | undefined)?.empty_turn === true;
}

/** Drops an empty-turn notice once its turn has since received real agent output —
 *  the notice is emitted once at turn-completion time and nothing else retracts it,
 *  so a late-arriving reply (e.g. a subagent race) would otherwise render alongside
 *  its own "no output" contradiction. `outputSourceMessages` defaults to `messages`
 *  for standalone use, but the visibility pipeline passes the pre-filter array: a
 *  superseding permission_request or clarification_request can already be hidden by
 *  `filterVisibleMessages` (approved/denied/cancelled, or not the active one) by the
 *  time it would otherwise reach this step. */
export function dropSupersededEmptyTurnNotices(
  messages: Message[],
  outputSourceMessages: Message[] = messages,
): Message[] {
  const turnsWithOutput = new Set<string>();
  for (const message of outputSourceMessages) {
    if (message.turn_id && isRealAgentOutput(message)) {
      turnsWithOutput.add(message.turn_id);
    }
  }
  if (turnsWithOutput.size === 0) return messages;
  return messages.filter((message) => {
    if (!isEmptyTurnNotice(message)) return true;
    return !(message.turn_id && turnsWithOutput.has(message.turn_id));
  });
}

function findActiveClarification(
  messages: Message[],
  scope?: PendingClarificationScope,
): Message | undefined {
  const pending = findPendingClarification(messages, scope);
  const metadata = pending?.metadata as ClarificationRequestMetadata | undefined;
  return metadata?.agent_disconnected === true ? undefined : (pending ?? undefined);
}

function isClarificationVisible(
  message: Message,
  activeClarification: Message | undefined,
): boolean {
  const metadata = message.metadata as ClarificationRequestMetadata | undefined;
  if (!isPendingClarificationMessage(message)) return true;
  if (activeClarification) {
    const activeMetadata = activeClarification.metadata as ClarificationRequestMetadata | undefined;
    return activeMetadata?.pending_id
      ? metadata?.pending_id !== activeMetadata.pending_id
      : message.id !== activeClarification.id;
  }
  return true;
}

/** A failed launch of a startup retry round. The retry bar or the recovery card
 *  reports the round's outcome, so the attempt adds no row of its own. */
function isFailedStartupRoundBoot(message: Message): boolean {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  return metadata?.startup_round_attempt === true && metadata.status === "failed";
}

export function filterVisibleMessages(
  messages: Message[],
  toolCallIds: Set<string>,
  subagentChildIds: Set<string>,
  scope?: PendingClarificationScope,
  isPassthrough = false,
): Message[] {
  const activeClarification = findActiveClarification(messages, scope);
  const filtered = messages.filter((message) => {
    if (isPassthrough && isEmptyTurnNotice(message)) return false;
    if (isDismissedGitPushErrorMessage(message)) return false;
    if (subagentChildIds.has(message.id) || isSetupScriptMessage(message)) return false;
    if (isFailedStartupRoundBoot(message)) return false;
    if (message.type === "clarification_request") {
      return isClarificationVisible(message, activeClarification);
    }
    if (
      message.type === "status" &&
      (message.content === "New session started" || message.content === "Session resumed")
    ) {
      return false;
    }
    if (isVisibleMessageType(message.type)) return true;
    if (message.type === "permission_request") return isPermissionVisible(message, toolCallIds);
    return false;
  });
  return collapseAgentPlanSnapshots(
    collapseTodoSnapshotsPerTurn(
      dropSupersededEmptyTurnNotices(
        deduplicateAgentBootResumes(deduplicateRecoveryMessages(filtered)),
        messages,
      ),
    ),
  );
}
