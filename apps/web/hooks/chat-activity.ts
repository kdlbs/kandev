import type { Message, MessageType } from "@/lib/types/http";
import {
  readMonitorView,
  isSubagentMessage,
  isContextCompactionMessage,
  isRichOutputMessage,
  type ToolCallMetadata,
} from "@/components/task/chat/types";
import { normalizeToolCallStatus } from "@/lib/utils/tool-call-status";
import type { RenderItem } from "./use-processed-messages";

const ACTIVITY_MESSAGE_TYPES: Set<MessageType> = new Set([
  "thinking",
  "tool_call",
  "tool_edit",
  "tool_read",
  "tool_execute",
  "tool_search",
]);

export function isBackgroundTool(message: Message) {
  return (
    (message.metadata as ToolCallMetadata | undefined)?.normalized?.shell_exec?.background === true
  );
}

function isActivity(message: Message) {
  const generic = (message.metadata as ToolCallMetadata | undefined)?.normalized?.generic;
  if (readMonitorView(generic)) return false;
  return (
    message.type &&
    ACTIVITY_MESSAGE_TYPES.has(message.type) &&
    !isSubagentMessage(message) &&
    !isContextCompactionMessage(message) &&
    !isRichOutputMessage(message)
  );
}

export function groupActivityMessages(messages: Message[], compact = false): RenderItem[] {
  const items: RenderItem[] = [];
  let run: Message[] = [];
  function flush() {
    const first = run[0];
    if (!first) return;
    if (compact || run.length > 1)
      items.push({
        type: "turn_group",
        id: `turn-group-${first.id}`,
        turnId: first.turn_id ?? null,
        messages: run,
      });
    else items.push({ type: "message", message: first });
    run = [];
  }
  for (const message of messages) {
    const separate = compact && isBackgroundTool(message);
    if (separate || !message.turn_id || run[0]?.turn_id !== message.turn_id) flush();
    if (
      !isActivity(message) ||
      (!compact && !message.turn_id) ||
      (compact && message.type === "thinking" && !run.length)
    ) {
      flush();
      items.push({ type: "message", message });
      continue;
    }
    run.push(message);
    if (separate) flush();
  }
  flush();
  return items;
}

export function activityStatus(message: Message) {
  const meta = message.metadata as ToolCallMetadata | undefined;
  const code = meta?.normalized?.shell_exec?.output?.exit_code;
  const status = normalizeToolCallStatus(meta?.status);
  if (status === "complete" && typeof code === "number" && code !== 0) return "error";
  return status;
}

export type ActivityOperation = {
  id: string;
  messages: Message[];
  action: Message;
  outputOwner: Message;
};

type StoredExecutionIdentity = {
  sessionPrefix: string;
  executionId: string;
  kind: "execution" | "terminal";
};

function parseStoredSessionPrefix(toolCallId: string) {
  const match = /^("(?:[^"\\]|\\.)*"):(.+)$/.exec(toolCallId);
  if (!match) return null;
  try {
    const session = JSON.parse(match[1]);
    return typeof session === "string" && session
      ? { sessionPrefix: match[1], nativeId: match[2] }
      : null;
  } catch {
    return null;
  }
}

function parseNativeExecutionIdentity(
  sessionPrefix: string,
  nativeId: string,
): StoredExecutionIdentity | null {
  const terminalPrefix = "terminal:exec-";
  if (nativeId.startsWith(terminalPrefix) && nativeId.length > terminalPrefix.length) {
    return {
      sessionPrefix,
      executionId: nativeId.slice("terminal:".length),
      kind: "terminal",
    };
  }
  const executionPrefix = "exec-";
  if (nativeId.startsWith(executionPrefix) && nativeId.length > executionPrefix.length) {
    return { sessionPrefix, executionId: nativeId, kind: "execution" };
  }
  return null;
}

function parseStoredExecutionIdentity(message: Message): StoredExecutionIdentity | null {
  if (message.type !== "tool_execute" || isBackgroundTool(message)) return null;
  const toolCallId = (message.metadata as ToolCallMetadata | undefined)?.tool_call_id;
  if (typeof toolCallId !== "string") return null;
  const parsed = parseStoredSessionPrefix(toolCallId);
  return parsed ? parseNativeExecutionIdentity(parsed.sessionPrefix, parsed.nativeId) : null;
}

function hasSameForegroundTurn(execution: Message, terminal: Message) {
  return (
    Boolean(execution.turn_id) &&
    execution.session_id === terminal.session_id &&
    execution.turn_id === terminal.turn_id
  );
}

function hasSameParent(execution: Message, terminal: Message) {
  const executionMeta = execution.metadata as ToolCallMetadata | undefined;
  const terminalMeta = terminal.metadata as ToolCallMetadata | undefined;
  return (executionMeta?.parent_tool_call_id ?? "") === (terminalMeta?.parent_tool_call_id ?? "");
}

function hasSameShellCommand(execution: Message, terminal: Message) {
  const executionMeta = execution.metadata as ToolCallMetadata | undefined;
  const terminalMeta = terminal.metadata as ToolCallMetadata | undefined;
  const executionCommand = executionMeta?.normalized?.shell_exec?.command;
  const terminalCommand = terminalMeta?.normalized?.shell_exec?.command;
  return (
    typeof executionCommand === "string" &&
    executionCommand.length > 0 &&
    executionCommand === terminalCommand
  );
}

function messagesCanPair(execution: Message, terminal: Message): boolean {
  return (
    hasSameForegroundTurn(execution, terminal) &&
    hasSameParent(execution, terminal) &&
    hasSameShellCommand(execution, terminal)
  );
}

function reconcileMessageIds(messages: Message[]): Message[] {
  const reconciled: Message[] = [];
  const indexes = new Map<string, number>();
  for (const message of messages) {
    const index = indexes.get(message.id);
    if (index === undefined) {
      indexes.set(message.id, reconciled.length);
      reconciled.push(message);
    } else {
      reconciled[index] = message;
    }
  }
  return reconciled;
}

type ExecutionCandidate = {
  execution: Array<{ index: number; message: Message }>;
  terminal: Array<{ index: number; message: Message }>;
};

function collectExecutionCandidates(messages: Message[]) {
  const candidates = new Map<string, ExecutionCandidate>();
  for (const [index, message] of messages.entries()) {
    if (message.type === "thinking") continue;
    const identity = parseStoredExecutionIdentity(message);
    if (!identity) continue;
    const key = JSON.stringify([identity.sessionPrefix, identity.executionId]);
    let pair = candidates.get(key);
    if (!pair) {
      pair = { execution: [], terminal: [] };
      candidates.set(key, pair);
    }
    pair[identity.kind].push({ index, message });
  }
  return candidates;
}

function operationFromCandidate(pair: ExecutionCandidate): ActivityOperation | null {
  if (pair.execution.length !== 1 || pair.terminal.length !== 1) return null;
  const execution = pair.execution[0];
  const terminal = pair.terminal[0];
  if (!messagesCanPair(execution.message, terminal.message)) return null;
  const members = [execution, terminal]
    .sort((a, b) => a.index - b.index)
    .map(({ message }) => message);
  return {
    id: members[0].id,
    messages: members,
    action: execution.message,
    outputOwner: terminal.message,
  };
}

function indexVerifiedOperations(candidates: Map<string, ExecutionCandidate>) {
  const pairedByMessageId = new Map<string, ActivityOperation>();
  for (const pair of candidates.values()) {
    const operation = operationFromCandidate(pair);
    if (!operation) continue;
    for (const member of operation.messages) {
      pairedByMessageId.set(member.id, operation);
    }
  }
  return pairedByMessageId;
}

function projectOrderedOperations(
  messages: Message[],
  pairedByMessageId: Map<string, ActivityOperation>,
) {
  const operations: ActivityOperation[] = [];
  const seen = new Set<string>();
  for (const message of messages) {
    if (message.type === "thinking") continue;
    const paired = pairedByMessageId.get(message.id);
    if (paired) {
      if (!seen.has(paired.id)) {
        operations.push(paired);
        seen.add(paired.id);
      }
      continue;
    }
    operations.push({ id: message.id, messages: [message], action: message, outputOwner: message });
  }
  return operations;
}

export function projectActivityOperations(messages: Message[]): ActivityOperation[] {
  const reconciled = reconcileMessageIds(messages);
  const candidates = collectExecutionCandidates(reconciled);
  const pairedByMessageId = indexVerifiedOperations(candidates);
  return projectOrderedOperations(reconciled, pairedByMessageId);
}

export function activityOperationStatus(operation: ActivityOperation) {
  const statuses = operation.messages.map(activityStatus);
  if (statuses.includes("cancelled")) return "cancelled";
  if (statuses.includes("error")) return "error";
  return (
    statuses.findLast((status) => status === "running" || status === "pending") ??
    statuses.findLast(Boolean) ??
    ""
  );
}

export function describeActivity(messages: Message[]) {
  const operations = projectActivityOperations(messages);
  const running = operations.findLast((operation) => {
    const state = activityOperationStatus(operation);
    return state === "running" || state === "pending";
  });
  const latest = running ?? operations.at(-1);
  return {
    count: operations.length,
    operations,
    latest: latest?.action,
    running: !!running,
    failed: operations.some((operation) => activityOperationStatus(operation) === "error"),
    cancelled: operations.some((operation) => activityOperationStatus(operation) === "cancelled"),
  };
}

export function hasVisibleCurrentActivity(messages: Message[]): boolean {
  const items = groupActivityMessages(messages, true);
  const hasRunningActivity = items.some((item) => {
    if (item.type === "turn_group") return describeActivity(item.messages).running;
    if (item.type !== "message") return false;
    return (
      item.message.type !== "thinking" &&
      isActivity(item.message) &&
      describeActivity([item.message]).running
    );
  });
  if (hasRunningActivity) return true;

  const latest = items.at(-1);
  if (latest?.type === "turn_group") return latest.messages.at(-1)?.type === "thinking";
  return latest?.type === "message" && latest.message.type === "thinking";
}
