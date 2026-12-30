"use client";

import { ActivityEntryId, CompactHistory, useActivityDisclosure } from "./activity-disclosure";
import { summaryAction, useActivityLabel } from "./activity-label";
import { TimelineMembers, useInspectedOwner } from "../timeline-inspection";
import { memo } from "react";
import {
  IconCheck,
  IconChevronDown,
  IconChevronRight,
  IconQuestionMark,
  IconX,
} from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { cn } from "@/lib/utils";
import type { Message } from "@/lib/types/http";
import type { SubagentTaskPayload, ToolCallMetadata } from "@/components/task/chat/types";
import { SubagentMetaRow } from "@/components/task/chat/messages/subagent-meta-row";
import { isTerminalToolCallStatus } from "@/lib/utils/tool-call-status";
import { normalizeToolCallStatus } from "./tool-status";
import { useTranslation } from "react-i18next";

type ToolSubagentMessageProps = {
  comment: Message;
  childMessages: Message[];
  childrenByParentToolCallId?: Map<string, Message[]>;
  isContainingTurnActive?: boolean;
  worktreePath?: string;
  onOpenFile?: (path: string) => void;
  renderChild: (message: Message) => React.ReactNode;
};

// Custom comparison function that ignores renderChild (it's always recreated but referentially stable in behavior)
function arePropsEqual(
  prevProps: ToolSubagentMessageProps,
  nextProps: ToolSubagentMessageProps,
): boolean {
  return (
    prevProps.comment === nextProps.comment &&
    prevProps.childMessages === nextProps.childMessages &&
    prevProps.childrenByParentToolCallId === nextProps.childrenByParentToolCallId &&
    prevProps.isContainingTurnActive === nextProps.isContainingTurnActive &&
    prevProps.worktreePath === nextProps.worktreePath &&
    prevProps.onOpenFile === nextProps.onOpenFile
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

type SubagentTerminalStatus = "complete" | "error" | "cancelled" | "unknown";

function normalizeSubagentTerminalStatus(
  status: string | undefined,
): SubagentTerminalStatus | undefined {
  if (status === "errored" || status === "notFound") return "error";
  if (status === "interrupted" || status === "shutdown") return "cancelled";

  const normalized = normalizeToolCallStatus(status);
  if (normalized === "complete" || normalized === "error" || normalized === "cancelled") {
    return normalized;
  }
  return undefined;
}

function resolveSubagentTerminalStatus(
  metadataStatus: ToolCallMetadata["status"] | undefined,
  payloadStatus: string | undefined,
): SubagentTerminalStatus {
  const payloadTerminal = normalizeSubagentTerminalStatus(payloadStatus);
  const metadataTerminal = normalizeSubagentTerminalStatus(metadataStatus);
  if (payloadTerminal && payloadTerminal !== "complete") return payloadTerminal;
  if (metadataTerminal && metadataTerminal !== "complete") return metadataTerminal;
  return payloadTerminal ?? metadataTerminal ?? "unknown";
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

function deriveSubagentBody(
  hasChildren: boolean,
  subagentTask: SubagentTaskPayload | undefined,
): {
  resultText?: string;
  prompt?: string;
} {
  const resultText = subagentTask?.result_text;
  if (subagentTask?.provider === "copilot") {
    return { resultText, prompt: subagentTask.prompt };
  }
  if (resultText) return { resultText };
  if (hasChildren) return {};
  return { prompt: subagentTask?.prompt };
}

/** The collapsed card carries one line of the result — the first non-empty one,
 *  which is where agents put the verdict. Everything else waits for expand. */
export function firstResultLine(resultText: string | undefined): string {
  if (!resultText) return "";
  for (const line of resultText.split("\n")) {
    const trimmed = line.trim();
    if (trimmed) return trimmed;
  }
  return "";
}

function deriveSubagentDisplay(
  metadata: ToolCallMetadata | undefined,
  hasChildren: boolean,
  isContainingTurnActive: boolean,
) {
  const subagentTask = metadata?.normalized?.subagent_task;
  const isActive = isSubagentEffectivelyActive(metadata, isContainingTurnActive);
  const { resultText, prompt } = deriveSubagentBody(hasChildren, subagentTask);
  return {
    subagentTask,
    isActive,
    resultText,
    prompt,
    hasExpandableContent: hasChildren || Boolean(resultText) || Boolean(prompt),
  };
}

/** The type chip already names the subagent, so a description that opens by
 *  restating it ("test-supervisor" + "Test-supervisor review of new invariant
 *  tests") spends the line it truncates in on a word already on screen. The
 *  match ignores case and the separators agents vary on, and only strips at a
 *  word boundary — "code-reviewer" must not eat the "code-review" in
 *  "code-review of the closure diff". Returns "" when the description is
 *  nothing but the type. */
export function stripSubagentTypePrefix(description: string, subagentType: string): string {
  const normalize = (value: string) => value.toLowerCase().replace(/[\s\-_]+/g, "");
  const target = normalize(subagentType);
  if (!target) return description;
  let consumed = "";
  for (let i = 0; i < description.length; i++) {
    consumed += normalize(description[i]);
    if (consumed.length < target.length) continue;
    if (consumed !== target) return description;
    // Only whitespace or a colon separates a type from its description. `.`
    // and `,` are not boundaries: type "test" would otherwise eat the filename
    // in "test.ts regression suite" and leave "ts regression suite".
    const rest = description.slice(i + 1);
    if (rest !== "" && !/^[\s:]/.test(rest)) return description;
    return rest.replace(/^[\s:]+/, "");
  }
  return description;
}

type SubagentHeaderProps = {
  isExpanded: boolean;
  subagentType: string;
  name?: string;
  description: string;
  isActive: boolean;
  status?: ToolCallMetadata["status"];
  payloadStatus?: string;
  toolCount: number;
  hasExpandableContent: boolean;
  onToggle: (event: React.MouseEvent<HTMLButtonElement>) => void;
};

function SubagentStatusIcon({
  isActive,
  status,
  payloadStatus,
}: {
  isActive: boolean;
  status?: ToolCallMetadata["status"];
  payloadStatus?: string;
}) {
  const { t } = useTranslation();
  if (isActive) {
    const workingLabel = t("task:statusWorking");
    return (
      <span className="inline-flex items-center gap-1.5 shrink-0" title={workingLabel}>
        <span className="text-xs text-muted-foreground italic">{t("task:working")}</span>
        <GridSpinner className="text-muted-foreground shrink-0" />
      </span>
    );
  }
  if (status === "unknown" || payloadStatus === "unknown") {
    const unknownLabel = t("common:unknown");
    return (
      <span className="shrink-0" title={unknownLabel} aria-label={unknownLabel}>
        <IconQuestionMark aria-hidden className="h-3.5 w-3.5 text-muted-foreground" />
      </span>
    );
  }
  const normalized = resolveSubagentTerminalStatus(status, payloadStatus);
  if (normalized === "error" || normalized === "cancelled") {
    const label = normalized === "cancelled" ? t("task:statusCancelled") : t("task:failed");
    return (
      <span className="shrink-0" title={label} aria-label={label}>
        <IconX aria-hidden className="h-3.5 w-3.5 text-red-500" />
      </span>
    );
  }
  if (normalized === "unknown") {
    const unknownLabel = t("common:unknown");
    return (
      <span className="shrink-0" title={unknownLabel} aria-label={unknownLabel}>
        <IconQuestionMark aria-hidden className="h-3.5 w-3.5 text-muted-foreground" />
      </span>
    );
  }
  const completedLabel = t("task:statusCompleted");
  return (
    <span className="shrink-0" title={completedLabel} aria-label={completedLabel}>
      <IconCheck aria-hidden className="h-3.5 w-3.5 text-muted-foreground" />
    </span>
  );
}

function SubagentHeader({
  isExpanded,
  subagentType,
  name,
  description,
  isActive,
  status,
  payloadStatus,
  toolCount,
  hasExpandableContent,
  onToggle,
}: SubagentHeaderProps) {
  const { t } = useTranslation();
  const shownDescription = stripSubagentTypePrefix(description, subagentType);
  const showDescription = shownDescription !== "";
  const content = (
    <>
      {hasExpandableContent &&
        (isExpanded ? (
          <IconChevronDown
            data-testid="subagent-chevron"
            className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0"
          />
        ) : (
          <IconChevronRight
            data-testid="subagent-chevron"
            className="h-3.5 w-3.5 text-muted-foreground/60 flex-shrink-0"
          />
        ))}
      <span
        data-testid="subagent-type"
        className="bg-muted text-muted-foreground text-[10px] px-1.5 rounded font-medium uppercase tracking-wide truncate max-w-[35%] shrink-0"
      >
        {subagentType}
      </span>
      {name && (
        <span
          data-testid="subagent-name"
          title={name}
          className="font-medium text-xs truncate text-foreground min-w-0"
        >
          {name}
        </span>
      )}
      {showDescription && (
        <span
          data-testid="subagent-description"
          title={description}
          className="font-mono text-xs whitespace-normal break-words text-left text-muted-foreground min-w-0"
        >
          {shownDescription}
        </span>
      )}
      <SubagentStatusIcon isActive={isActive} status={status} payloadStatus={payloadStatus} />
      {toolCount > 0 && (
        <span
          data-testid="subagent-child-count"
          className="text-muted-foreground/60 text-xs px-1.5 rounded min-w-[20px] text-center font-mono whitespace-nowrap"
        >
          {t("task:toolCallCount", { count: toolCount })}
        </span>
      )}
    </>
  );
  if (!hasExpandableContent) {
    return (
      <div
        data-testid="subagent-header"
        className="flex flex-wrap items-center gap-2 w-full text-left px-2 py-1.5 -mx-2 rounded"
      >
        {content}
      </div>
    );
  }
  return (
    <button
      type="button"
      aria-expanded={isExpanded}
      onClick={onToggle}
      className={cn(
        "flex min-h-11 flex-wrap items-center gap-2 w-full text-left px-2 py-1.5 -mx-2 rounded md:min-h-7 [@media(pointer:coarse)]:min-h-11",
        "hover:bg-muted/30 transition-colors cursor-pointer",
      )}
    >
      {content}
    </button>
  );
}

const NESTED_BORDER = "ml-2 pl-4 border-l-2 border-border/30 mt-1";

type SubagentContentProps = {
  isExpanded: boolean;
  childMessages: Message[];
  prompt?: string;
  resultText?: string;
  renderChild: (message: Message) => React.ReactNode;
};

function SubagentContent({
  isExpanded,
  childMessages,
  prompt,
  resultText,
  renderChild,
}: SubagentContentProps) {
  if (!isExpanded) return null;
  return (
    <div className={cn(NESTED_BORDER, "space-y-2")}>
      {resultText && (
        <p
          data-testid="subagent-result-text"
          className="text-xs text-foreground/80 whitespace-pre-wrap break-words"
        >
          {resultText}
        </p>
      )}
      {childMessages.map((child) => (
        <div key={child.id} data-activity-entry={child.id}>
          <ActivityEntryId.Provider value={child.id}>{renderChild(child)}</ActivityEntryId.Provider>
        </div>
      ))}
      {prompt && (
        <p
          data-testid="subagent-prompt"
          className="text-xs text-muted-foreground whitespace-pre-wrap break-words"
        >
          {prompt}
        </p>
      )}
    </div>
  );
}

function SubagentCardFooter({
  isActive,
  isExpanded,
  resultSummary,
  subagentTask,
  toolCount,
}: {
  isActive: boolean;
  isExpanded: boolean;
  resultSummary: string;
  subagentTask: SubagentTaskPayload | undefined;
  toolCount: number;
}) {
  const showResultSummary = !isActive && !isExpanded && resultSummary.length > 0;
  const showMetadata = !isActive || (subagentTask?.resume_count ?? 0) > 0;
  return (
    <>
      {showResultSummary && (
        <p
          data-testid="subagent-result-summary"
          title={resultSummary}
          className="ml-2 pl-4 text-xs text-foreground/80 truncate"
        >
          {resultSummary}
        </p>
      )}
      {showMetadata && <SubagentMetaRow subagentTask={subagentTask} childCount={toolCount} />}
    </>
  );
}

const isToolMessage = (message: Message) => message.type?.startsWith("tool_") ?? false;

function useChildAction(messages: Message[], latest?: string) {
  const { t } = useTranslation();
  const child = messages.findLast(isToolMessage);
  const action = useActivityLabel(child);
  if (latest) return summaryAction(t, latest);
  return child ? action : null;
}

function ChildHistory({
  owner,
  summary,
  ...props
}: SubagentContentProps & {
  owner: string;
  summary?: import("@/lib/types/session-timeline").ActivitySummary;
}) {
  if (!summary || !props.isExpanded) return <SubagentContent {...props} />;
  return (
    <TimelineMembers kind="children" owner={owner} summary={summary}>
      {(members) => <SubagentContent {...props} childMessages={members} />}
    </TimelineMembers>
  );
}

function useChildSummary(id: string, children: Message[]) {
  const [open, handleToggle] = useActivityDisclosure("agent", id);
  const summary = useInspectedOwner(id, open, handleToggle);
  const action = useChildAction(children, summary?.latest_action);
  const childCount = summary?.count ?? children.length;
  const toolCount = summary?.tool_count ?? children.filter(isToolMessage).length;
  const hasChildren = summary !== undefined || childCount > 0;
  return { open, handleToggle, summary, action, toolCount, hasChildren };
}

export const ToolSubagentMessage = memo(function ToolSubagentMessage({
  comment,
  childMessages,
  isContainingTurnActive = false,
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  worktreePath,
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  onOpenFile,
  renderChild,
}: ToolSubagentMessageProps) {
  const { t } = useTranslation();
  const metadata = comment.metadata as ToolCallMetadata | undefined;
  const { open, handleToggle, summary, action, toolCount, hasChildren } = useChildSummary(
    comment.id,
    childMessages,
  );
  const { subagentTask, isActive, resultText, prompt, hasExpandableContent } =
    deriveSubagentDisplay(metadata, hasChildren, isContainingTurnActive);
  const isCopilotSubagent = subagentTask?.provider === "copilot";
  const resultSummary = firstResultLine(resultText);
  const description = subagentTask?.description || comment.content || t("task:subagent");
  const subagentType = subagentTask?.subagent_type || t("common:task");

  const isExpanded = hasExpandableContent && open;
  return (
    <div className="w-full" data-testid="subagent-card">
      <SubagentHeader
        isExpanded={isExpanded}
        subagentType={subagentType}
        name={isCopilotSubagent ? subagentTask?.name : undefined}
        description={isActive && action ? description + " · " + action : description}
        isActive={isActive}
        status={metadata?.status}
        payloadStatus={subagentTask?.status}
        toolCount={toolCount}
        hasExpandableContent={hasExpandableContent}
        onToggle={handleToggle}
      />
      <SubagentCardFooter
        isActive={isActive}
        isExpanded={isExpanded}
        resultSummary={resultSummary}
        subagentTask={subagentTask}
        toolCount={toolCount}
      />
      <CompactHistory.Provider value={true}>
        <ChildHistory
          owner={comment.id}
          summary={summary}
          isExpanded={isExpanded}
          childMessages={childMessages}
          prompt={prompt}
          resultText={resultText}
          renderChild={renderChild}
        />
      </CompactHistory.Provider>
    </div>
  );
}, arePropsEqual);
