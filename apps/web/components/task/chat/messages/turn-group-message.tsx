"use client";

import { memo, useContext } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight, IconTerminal } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { cn, transformPathsInText } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import type { TurnGroup } from "@/hooks/use-processed-messages";
import { hasProjectedShellOutput, type ToolCallMetadata } from "@/components/task/chat/types";
import { MessageRenderer } from "@/components/task/chat/message-renderer";
import { isSubagentEffectivelyActive } from "@/components/task/chat/messages/tool-subagent-message";
import { describeActivity, isBackgroundTool } from "@/hooks/chat-activity";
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
  /** Whether this is the last turn group in the current turn */
  isLastGroup?: boolean;
  /** Whether the turn is still active (agent is running) */
  isTurnActive?: boolean;
  streamingMessageId?: string | null;
  onScrollToMessage?: (messageId: string) => void;
};

type TurnGroupHeaderProps = {
  isExpanded: boolean;
  count: number;
  showAction: boolean;
  background: boolean;
  outcome: string;
  description: string;
  isGroupRunning: boolean;
  onToggle: () => void;
};

function TurnGroupHeader({
  isExpanded,
  count,
  showAction,
  background,
  outcome,
  description,
  isGroupRunning,
  onToggle,
}: TurnGroupHeaderProps) {
  return (
    <button
      type="button"
      data-testid="activity-toggle"
      aria-expanded={isExpanded}
      onClick={onToggle}
      className={cn(
        "flex items-center gap-2 w-full min-w-0 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 text-left px-2 py-1.5 -mx-2 rounded",
        "hover:bg-muted/30 transition-colors cursor-pointer",
      )}
    >
      {isExpanded ? (
        <IconChevronDown className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0" />
      ) : (
        <IconChevronRight className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0" />
      )}
      {background && <IconTerminal aria-hidden className="size-4 shrink-0 text-muted-foreground" />}
      {!background && showAction && (
        <span
          aria-hidden
          className="bg-muted text-muted-foreground text-xs px-1.5 rounded min-w-[20px] text-center font-mono"
        >
          {count}
        </span>
      )}
      <span
        className="min-w-0 truncate font-mono text-xs text-muted-foreground"
        title={description}
      >
        {description}
      </span>
      {isGroupRunning && <GridSpinner className="text-muted-foreground shrink-0" />}
      {outcome && (
        <span className="text-xs shrink-0 text-amber-600 dark:text-amber-400">{outcome}</span>
      )}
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

type TurnGroupContentEntry =
  | { kind: "message"; message: Message }
  | { kind: "repeated_tool_summary"; id: string; messages: Message[] };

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

function compactRepeatRun(entries: TurnGroupContentEntry[], run: Message[]) {
  if (run.length >= MIN_REPEAT_TOOL_RUN) {
    entries.push({ kind: "message", message: run[0] });
    entries.push({
      kind: "repeated_tool_summary",
      id: `repeated-tools-${run[1].id}`,
      messages: run.slice(1, -1),
    });
    entries.push({ kind: "message", message: run[run.length - 1] });
    return;
  }
  for (const message of run) entries.push({ kind: "message", message });
}

export function compactTurnGroupMessages(messages: Message[]): TurnGroupContentEntry[] {
  const entries: TurnGroupContentEntry[] = [];
  let repeatRun: Message[] = [];
  let currentFingerprint: string | null = null;

  const flushRun = () => {
    if (repeatRun.length === 0) return;
    compactRepeatRun(entries, repeatRun);
    repeatRun = [];
    currentFingerprint = null;
  };

  for (const message of messages) {
    const fingerprint = repeatFingerprint(message);
    if (!fingerprint) {
      flushRun();
      entries.push({ kind: "message", message });
      continue;
    }
    if (currentFingerprint === fingerprint) {
      repeatRun.push(message);
      continue;
    }
    flushRun();
    currentFingerprint = fingerprint;
    repeatRun = [message];
  }
  flushRun();
  return entries;
}

type MessageRenderProps = Omit<TurnGroupContentProps, "group"> & {
  compact: boolean;
  single: boolean;
};

function renderMessageEntry(message: Message, props: MessageRenderProps) {
  const content = (
    <MessageRenderer
      key={message.id}
      comment={message}
      isTaskDescription={false}
      taskId={props.taskId}
      permissionsByToolCallId={props.permissionsByToolCallId}
      childrenByParentToolCallId={props.childrenByParentToolCallId}
      worktreePath={props.worktreePath}
      sessionId={props.sessionId ?? undefined}
      isTurnActive={props.isTurnActive && message.id === props.streamingMessageId}
      isContainingTurnActive={props.isTurnActive}
      onOpenFile={props.onOpenFile}
      onScrollToMessage={props.onScrollToMessage}
    />
  );
  return props.compact && message.type === "tool_execute" ? (
    <CommandEntry key={message.id} message={message} content={content} single={props.single} />
  ) : (
    <div key={message.id} data-activity-entry={message.id}>
      <ActivityEntryId.Provider value={message.id}>{content}</ActivityEntryId.Provider>
    </div>
  );
}

function CommandEntry({
  message,
  content,
  single,
}: {
  message: Message;
  content: React.ReactNode;
  single: boolean;
}) {
  const [expanded, toggle] = useActivityDisclosure("command", message.id, undefined, single);
  const { t } = useTranslation();
  const payload = (message.metadata as ToolCallMetadata | undefined)?.normalized?.shell_exec;
  const title = payload?.description || payload?.command || message.content || t("task:command");
  const Chevron = expanded ? IconChevronDown : IconChevronRight;
  return (
    <div data-activity-entry={message.id}>
      {!single && (
        <button
          type="button"
          className="flex items-center w-full min-w-0 gap-2 rounded cursor-pointer hover:bg-muted/30 text-muted-foreground text-xs font-mono h-7 max-md:h-11 [@media(pointer:coarse)]:h-11"
          aria-expanded={expanded}
          onClick={toggle}
          data-testid="activity-command"
        >
          <Chevron className="size-3.5 shrink-0" />
          <IconTerminal className="size-4 shrink-0" />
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
  const [expanded, toggle] = useActivityDisclosure("repeat", entry.messages[0].id);
  const count = entry.messages.length;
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
          {entry.messages.map((msg) => renderMessageEntry(msg, renderProps))}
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
    single: group.messages.length === 1,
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
      {compacted.map((entry) =>
        entry.kind === "message" ? (
          renderMessageEntry(entry.message, renderProps)
        ) : (
          <RepeatedToolSummary key={entry.id} entry={entry} renderProps={renderProps} />
        ),
      )}
    </div>
  );
}

export const TurnGroupMessage = memo(function TurnGroupMessage({
  group,
  sessionId,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  worktreePath,
  onOpenFile,
  isLastGroup = false,
  isTurnActive = false,
  streamingMessageId,
  onScrollToMessage,
}: TurnGroupMessageProps) {
  const { t } = useTranslation();
  const { count, latest, running, failed, cancelled } = describeActivity(group.messages);
  const [isExpanded, handleToggle] = useActivityDisclosure("group", group.id, group.messages);
  const background = !!latest && isBackgroundTool(latest);
  const activeSubagent = hasActiveSubagent(latest, isTurnActive);
  const isGroupRunning = isTurnActive && (running || !!activeSubagent);
  const action = useActivityLabel(latest);
  const showAction = isGroupRunning || background || (isLastGroup && isTurnActive);
  let description = showAction ? action : t("chat:turnGroupToolCalls", { count });
  if (activeSubagent) description = t("task:working");
  if (!showAction) description += durationSuffix(group.messages, t("task:durationUnitSeconds"));
  let outcome = "";
  if (cancelled) outcome = t("task:statusCancelled");
  if (failed) outcome = t("task:backgroundStateFailed");
  return (
    <div className="w-full">
      <TurnGroupHeader
        isExpanded={isExpanded}
        count={count}
        showAction={showAction}
        background={background}
        outcome={outcome}
        description={transformPathsInText(description, worktreePath)}
        isGroupRunning={isGroupRunning}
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
