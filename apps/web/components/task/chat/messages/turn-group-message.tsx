"use client";

import { memo, useContext } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconTerminal2 } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { cn, transformPathsInText } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import type { TurnGroup } from "@/hooks/use-processed-messages";
import { hasProjectedShellOutput, type ToolCallMetadata } from "@/components/task/chat/types";
import { MessageRenderer } from "@/components/task/chat/message-renderer";
import { isSubagentEffectivelyActive } from "@/components/task/chat/messages/tool-subagent-message";
import {
  activityOperationStatus,
  describeActivity,
  isBackgroundTool,
  projectActivityOperations,
  type ActivityOperation,
} from "@/hooks/chat-activity";
import { useActivityLabel } from "./activity-label";
import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";
import {
  ActivityGroup,
  ActivityEntryId,
  CompactHistory,
  useActivityDisclosure,
} from "./activity-disclosure";

type TurnGroupMessageProps = {
  group: TurnGroup;
  sessionId: string | null;
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId?: Map<string, Message[]>;
  taskId?: string;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  /** Whether this group is the last rendered transcript item */
  isTranscriptTailGroup?: boolean;
  /** Whether the turn is still active (agent is running) */
  isTurnActive?: boolean;
  streamingMessageId?: string | null;
  onScrollToMessage?: (messageId: string) => void;
};

type TurnGroupHeaderProps = {
  isExpanded: boolean;
  count: number;
  background: boolean;
  failedCount: number;
  cancelled: boolean;
  description: string;
  showIndicator: boolean;
  onToggle: (event: React.MouseEvent<HTMLButtonElement>) => void;
};

function TurnGroupHeader({
  isExpanded,
  count,
  background,
  failedCount,
  cancelled,
  description,
  showIndicator,
  onToggle,
}: TurnGroupHeaderProps) {
  const { t } = useTranslation();
  const outcome = failedCount > 0 ? t("task:activityFailureCount", { count: failedCount }) : "";
  return (
    <button
      type="button"
      data-testid="activity-toggle"
      aria-expanded={isExpanded}
      onClick={onToggle}
      className={cn(
        "grid w-full min-w-0 grid-cols-[auto_auto_auto_minmax(0,1fr)_auto] items-center gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 text-left px-2 py-1.5 -mx-2 rounded",
        "hover:bg-muted/30 transition-colors cursor-pointer",
      )}
    >
      {isExpanded ? (
        <IconChevronDown className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0" />
      ) : (
        <IconChevronRight className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0" />
      )}
      {background && (
        <IconTerminal2 aria-hidden className="size-4 shrink-0 text-muted-foreground" />
      )}
      {!background && (
        <span
          data-testid="activity-operation-count"
          aria-hidden
          className="bg-muted text-muted-foreground text-xs px-1.5 rounded min-w-[20px] text-center font-mono"
        >
          {count}
        </span>
      )}
      <span
        data-testid={showIndicator ? "activity-active-indicator" : undefined}
        className="flex size-4 shrink-0 items-center justify-center"
      >
        {showIndicator && <GridSpinner className="text-muted-foreground" />}
      </span>
      <span
        data-testid="activity-description"
        className="min-w-0 truncate font-mono text-xs text-muted-foreground"
        title={description}
      >
        {description}
      </span>
      <span className="flex shrink-0 items-center gap-2 whitespace-nowrap">
        {outcome && (
          <span
            className="shrink-0 text-xs text-destructive"
            aria-label={outcome}
            data-testid="activity-failure-count"
          >
            {outcome}
          </span>
        )}
        {cancelled && (
          <span className="shrink-0 text-xs text-muted-foreground">
            {t("task:statusCancelled")}
          </span>
        )}
      </span>
    </button>
  );
}

export type TurnGroupContentProps = {
  group: TurnGroup;
  sessionId: string | null;
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId?: Map<string, Message[]>;
  taskId?: string;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  isTurnActive?: boolean;
  streamingMessageId?: string | null;
  onScrollToMessage?: (messageId: string) => void;
};

const MIN_REPEAT_TOOL_RUN = 4;

function countFailedOperations(operations: ActivityOperation[]) {
  return operations.filter((operation) => activityOperationStatus(operation) === "error").length;
}

function latestOperationIndex(messages: Message[], operations: ActivityOperation[]) {
  return messages.findLastIndex((message) =>
    operations.some((operation) => operation.messages.some((member) => member.id === message.id)),
  );
}

type TurnGroupContentEntry =
  | { kind: "message"; message: Message }
  | { kind: "operation"; operation: ActivityOperation }
  | { kind: "repeated_tool_summary"; id: string; operations: ActivityOperation[] };

type ShellExecSummary = {
  command: string;
  workDir: string;
  exitCode: number;
  hasOutput: boolean;
  stdoutBytes: number;
  stderrBytes: number;
  truncated: boolean;
};

type ShellExecPayload = NonNullable<NonNullable<ToolCallMetadata["normalized"]>["shell_exec"]>;

function getCompleteShellExec(message: Message): ShellExecPayload | null {
  if (message.type !== "tool_execute") return null;
  const metadata = message.metadata as ToolCallMetadata | undefined;
  if (metadata?.status !== "complete") return null;
  return metadata.normalized?.shell_exec ?? null;
}

function isZeroExitCode(shellExec: ShellExecPayload): boolean {
  const exitCode = shellExec?.output?.exit_code;
  return exitCode === 0;
}

function createShellExecSummary(message: Message, shellExec: ShellExecPayload): ShellExecSummary {
  const output = shellExec.output;
  return {
    command: shellExec.command ?? message.content,
    workDir: shellExec.work_dir ?? "",
    exitCode: 0,
    hasOutput: output?.has_output ?? false,
    stdoutBytes: output?.stdout_bytes ?? 0,
    stderrBytes: output?.stderr_bytes ?? 0,
    truncated: output?.truncated ?? false,
  };
}

function readShellExecSummary(message: Message): ShellExecSummary | null {
  const shellExec = getCompleteShellExec(message);
  if (!shellExec) return null;
  if (!isZeroExitCode(shellExec)) return null;
  if (hasProjectedShellOutput(shellExec.output)) return null;
  return createShellExecSummary(message, shellExec);
}

function repeatFingerprint(message: Message): string | null {
  const summary = readShellExecSummary(message);
  return summary ? JSON.stringify(summary) : null;
}

function compactRepeatRun(entries: TurnGroupContentEntry[], run: ActivityOperation[]) {
  if (run.length >= MIN_REPEAT_TOOL_RUN) {
    entries.push({ kind: "operation", operation: run[0] });
    entries.push({
      kind: "repeated_tool_summary",
      id: `repeated-tools-${run[1].id}`,
      operations: run.slice(1, -1),
    });
    entries.push({ kind: "operation", operation: run[run.length - 1] });
    return;
  }
  for (const operation of run) entries.push({ kind: "operation", operation });
}

export function compactTurnGroupMessages(messages: Message[]): TurnGroupContentEntry[] {
  const entries: TurnGroupContentEntry[] = [];
  const operations = projectActivityOperations(messages);
  const operationByMemberId = new Map<string, ActivityOperation>();
  for (const operation of operations) {
    for (const message of operation.messages) operationByMemberId.set(message.id, operation);
  }
  const projected: TurnGroupContentEntry[] = [];
  const seen = new Set<string>();
  for (const message of messages) {
    if (message.type === "thinking") {
      projected.push({ kind: "message", message });
      continue;
    }
    const operation = operationByMemberId.get(message.id);
    if (!operation || seen.has(operation.id)) continue;
    seen.add(operation.id);
    projected.push({ kind: "operation", operation });
  }

  let repeatRun: ActivityOperation[] = [];
  let currentFingerprint: string | null = null;

  const flushRun = () => {
    if (repeatRun.length === 0) return;
    compactRepeatRun(entries, repeatRun);
    repeatRun = [];
    currentFingerprint = null;
  };

  for (const entry of projected) {
    if (entry.kind !== "operation") {
      flushRun();
      entries.push(entry);
      continue;
    }
    const fingerprint = repeatFingerprint(entry.operation.outputOwner);
    if (!fingerprint) {
      flushRun();
      entries.push(entry);
      continue;
    }
    if (currentFingerprint === fingerprint) {
      repeatRun.push(entry.operation);
      continue;
    }
    flushRun();
    currentFingerprint = fingerprint;
    repeatRun = [entry.operation];
  }
  flushRun();
  return entries;
}

type MessageRenderProps = Omit<TurnGroupContentProps, "group"> & {
  compact: boolean;
  single: boolean;
};

function renderMessageEntry(
  message: Message,
  props: MessageRenderProps,
  operation?: ActivityOperation,
) {
  const renderedMessage = operation?.outputOwner ?? message;
  const operationId = operation?.id ?? message.id;
  const failed = operation ? activityOperationStatus(operation) === "error" : false;
  const content = (
    <MessageRenderer
      key={renderedMessage.id}
      comment={renderedMessage}
      isTaskDescription={false}
      taskId={props.taskId}
      permissionsByToolCallId={props.permissionsByToolCallId}
      childrenByParentToolCallId={props.childrenByParentToolCallId}
      worktreePath={props.worktreePath}
      sessionId={props.sessionId ?? undefined}
      isTurnActive={
        props.isTurnActive &&
        (renderedMessage.id === props.streamingMessageId ||
          operation?.action.id === props.streamingMessageId)
      }
      isContainingTurnActive={props.isTurnActive}
      activityOutcomeStatus={operation ? activityOperationStatus(operation) : undefined}
      pairedExecutionMessage={operation?.messages.length === 2 ? operation.action : undefined}
      onOpenFile={props.onOpenFile}
      onScrollToMessage={props.onScrollToMessage}
    />
  );
  return props.compact && renderedMessage.type === "tool_execute" ? (
    <CommandEntry
      key={operationId}
      id={operationId}
      message={renderedMessage}
      content={content}
      single={props.single}
      failed={failed}
    />
  ) : (
    <div key={operationId} data-activity-entry={operationId}>
      <ActivityEntryId.Provider value={operationId}>{content}</ActivityEntryId.Provider>
    </div>
  );
}

function CommandEntry({
  message,
  id,
  content,
  single,
  failed,
}: {
  message: Message;
  id: string;
  content: React.ReactNode;
  single: boolean;
  failed: boolean;
}) {
  const [expanded, toggle] = useActivityDisclosure("command", id, undefined, single || failed);
  const { t } = useTranslation();
  const payload = (message.metadata as ToolCallMetadata | undefined)?.normalized?.shell_exec;
  const title = payload?.description || payload?.command || message.content || t("task:command");
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <div data-activity-entry={id}>
      {!single && (
        <button
          type="button"
          className="flex items-center w-full min-w-0 gap-2 rounded cursor-pointer hover:bg-muted/30 text-muted-foreground text-xs font-mono h-7 max-md:h-11 [@media(pointer:coarse)]:h-11"
          aria-expanded={expanded}
          onClick={toggle}
          data-testid="activity-command"
        >
          <Chevron aria-hidden className="size-3.5 shrink-0" />
          <IconTerminal2 aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{title.split("\n")[0]}</span>
        </button>
      )}
      {(single || expanded) && content}
    </div>
  );
}

function RepeatedToolSummary({
  entry,
  renderProps,
}: {
  entry: Extract<TurnGroupContentEntry, { kind: "repeated_tool_summary" }>;
  renderProps: MessageRenderProps;
}) {
  const { t } = useTranslation();
  const [expanded, toggle] = useActivityDisclosure("repeat", entry.operations[0].id);
  const count = entry.operations.length;
  return (
    <div data-testid="repeated-tool-summary" className="text-xs text-muted-foreground">
      <button
        type="button"
        aria-expanded={expanded}
        onClick={toggle}
        className={cn(
          "flex w-full max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 items-center gap-2 rounded px-2 py-1 -mx-2 text-left cursor-pointer",
          "hover:bg-muted/40 transition-colors",
        )}
      >
        {expanded ? (
          <IconChevronDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground/60" />
        ) : (
          <IconChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/60" />
        )}
        <span className="min-w-0 break-words">
          {expanded
            ? t("task:repeatedTerminalCommandsShown", { count })
            : t("task:repeatedTerminalCommandsHidden", { count })}
        </span>
      </button>
      {expanded && (
        <div className="mt-1 space-y-2">
          {entry.operations.map((operation) =>
            renderMessageEntry(operation.outputOwner, renderProps, operation),
          )}
        </div>
      )}
    </div>
  );
}

export function TurnGroupContent({
  group,
  sessionId,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  worktreePath,
  onOpenFile,
  isTurnActive,
  streamingMessageId,
  onScrollToMessage,
}: TurnGroupContentProps) {
  const compact = useContext(CompactHistory);
  const renderProps: MessageRenderProps = {
    compact,
    single: projectActivityOperations(group.messages).length === 1,
    sessionId,
    permissionsByToolCallId,
    childrenByParentToolCallId,
    taskId,
    worktreePath,
    onOpenFile,
    isTurnActive,
    streamingMessageId,
    onScrollToMessage,
  };
  const compacted = compactTurnGroupMessages(group.messages);
  return (
    <div className="ml-2 pl-4 border-l-2 border-border/30 mt-1 space-y-2">
      {compacted.map((entry) => renderTurnGroupEntry(entry, renderProps))}
    </div>
  );
}

function renderTurnGroupEntry(entry: TurnGroupContentEntry, renderProps: MessageRenderProps) {
  switch (entry.kind) {
    case "message":
      return renderMessageEntry(entry.message, renderProps);
    case "operation":
      return renderMessageEntry(entry.operation.outputOwner, renderProps, entry.operation);
    case "repeated_tool_summary":
      return <RepeatedToolSummary key={entry.id} entry={entry} renderProps={renderProps} />;
  }
}

export const TurnGroupMessage = memo(function TurnGroupMessage({
  group,
  sessionId,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  worktreePath,
  onOpenFile,
  isTranscriptTailGroup = false,
  isTurnActive = false,
  streamingMessageId,
  onScrollToMessage,
}: TurnGroupMessageProps) {
  const { t } = useTranslation();
  const activity = describeActivity(group.messages);
  const { count, latest, running, cancelled } = activity;
  const failedCount = countFailedOperations(activity.operations);
  const latestThinkingIndex = group.messages.findLastIndex(
    (message) => message.type === "thinking",
  );
  const latestOperation = latestOperationIndex(group.messages, activity.operations);
  const hasLatestThinking = isTranscriptTailGroup && latestThinkingIndex > latestOperation;
  const displayedMessage =
    !running && hasLatestThinking ? group.messages[latestThinkingIndex] : latest;
  const [isExpanded, handleToggle] = useActivityDisclosure("group", group.id, group.messages);
  const background = !!displayedMessage && isBackgroundTool(displayedMessage);
  const activeSubagent = hasActiveSubagent(displayedMessage, isTurnActive);
  const isGroupRunning =
    isTurnActive && (running || !!activeSubagent || (hasLatestThinking && !!displayedMessage));
  const action = useActivityLabel(displayedMessage);
  let description: string;
  if (activeSubagent) description = t("task:working");
  else if (isGroupRunning || background) description = action;
  else {
    description = t("chat:turnGroupToolCalls", { count });
    description += durationSuffix(group.messages, t("task:durationUnitSeconds"));
  }
  return (
    <div className="w-full">
      <TurnGroupHeader
        isExpanded={isExpanded}
        count={count}
        background={background}
        failedCount={failedCount}
        cancelled={cancelled}
        description={transformPathsInText(description, worktreePath)}
        showIndicator={isGroupRunning}
        onToggle={handleToggle}
      />
      {isExpanded && (
        <ActivityGroup.Provider value={group.messages}>
          <CompactHistory.Provider value={true}>
            <TurnGroupContent
              group={group}
              sessionId={sessionId}
              permissionsByToolCallId={permissionsByToolCallId}
              childrenByParentToolCallId={childrenByParentToolCallId}
              taskId={taskId}
              worktreePath={worktreePath}
              onOpenFile={onOpenFile}
              isTurnActive={isTurnActive}
              streamingMessageId={streamingMessageId}
              onScrollToMessage={onScrollToMessage}
            />
          </CompactHistory.Provider>
        </ActivityGroup.Provider>
      )}
    </div>
  );
});

function hasActiveSubagent(latest: Message | undefined, isTurnActive: boolean) {
  const meta = latest?.metadata as ToolCallMetadata | undefined;
  return (
    meta?.normalized?.kind === "subagent_task" && isSubagentEffectivelyActive(meta, isTurnActive)
  );
}

function durationSuffix(messages: Message[], unit: string) {
  const first = parseTurnTimestamp(messages[0]?.created_at);
  const last = parseTurnTimestamp(messages.at(-1)?.updated_at);
  if (first === null || last === null) return "";
  const seconds = Math.round(Number(last - first) / 1_000_000_000);
  return seconds > 0 ? " · " + seconds + unit : "";
}
