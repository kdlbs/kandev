"use client";

import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import type { TFunction } from "i18next";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useCardAgent } from "@/hooks/domains/session/use-card-agent";
import { useSubagents } from "@/hooks/domains/session/use-subagents";
import { useSubagentMessages } from "@/hooks/domains/session/use-subagent-messages";
import { useBackgroundWork } from "@/hooks/domains/session/use-background-work";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { formatNumber } from "@/lib/i18n/formats";
import { setPanelTitle } from "@/lib/layout/panel-portal-manager";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import type { Message } from "@/lib/types/http";
import type { SubagentTaskPayload } from "@/components/task/chat/types";
import { MessageRenderer } from "@/components/task/chat/message-renderer";
import { ChatPrMarkdown } from "@/components/task/chat/messages/chat-pr-cards";
import { runWorkloadAction } from "@/components/task/chat/background-work/workload-action";
import {
  buildChildrenByParentToolCallId,
  buildPermissionsByToolCallId,
  buildToolCallIds,
  filterVisibleMessages,
} from "@/hooks/processed-message-filtering";
import { useFileEditors } from "@/hooks/use-file-editors";
import { TaskMarkdownFileLinkProvider } from "@/components/shared/task-markdown-file-link-provider";
import { cn } from "@/lib/utils";
import type { AgentView } from "@/lib/subagents/subagent-views";
import {
  agentStateLabelKey,
  computeAgentDurationMs,
  formatAgentDuration,
  isAgentLive,
  useAgentClock,
} from "./agent-row-status";
import {
  AgentDetailHeader,
  AgentDetailState,
  DetailLoadError,
  PromptDisclosure,
  detailActionButtonClass,
  emptyMessageForState,
} from "./agent-detail-header";

export type AgentDetailPanelProps = {
  sessionId: string;
  callId: string;
  panelId?: string;
  fallbackTitle?: string;
  variant?: "tab" | "drawer";
  onBack?: () => void;
  onClose?: () => void;
  onOpenFile?: (path: string) => void;
  /** Replaces the Dockview transcript jump when the chat is not a Dockview panel. */
  onShowInChat?: (messageId: string) => void;
};

const NO_NESTED_MESSAGES = new Set<string>();

type DetailThread = ReturnType<typeof useSubagentMessages>;
type DetailRoster = ReturnType<typeof useSubagents>;

// A nested launch row renders no approval, so its request stays a row of its own.
function visibleThreadMessages(messages: Message[]): Message[] {
  const absorbing = messages.filter((message) => taskFromCard(message) === undefined);
  return filterVisibleMessages(messages, buildToolCallIds(absorbing), NO_NESTED_MESSAGES);
}

function nonEmpty(value: string | null | undefined): string | undefined {
  return value && value.trim() ? value : undefined;
}

function taskFromCard(card: Message | null): SubagentTaskPayload | undefined {
  const metadata = card?.metadata as
    | { normalized?: { subagent_task?: SubagentTaskPayload } }
    | undefined;
  return metadata?.normalized?.subagent_task;
}

function detailTitle(
  agent: AgentView | null,
  card: Message | null,
  fallbackTitle: string | undefined,
  translate: TFunction,
): string {
  const task = taskFromCard(card);
  return (
    nonEmpty(agent?.title) ??
    nonEmpty(task?.description) ??
    nonEmpty(card?.content) ??
    nonEmpty(fallbackTitle) ??
    translate("task:subagent")
  );
}

function useAgentDetail(sessionId: string, callId: string) {
  const roster = useSubagents(sessionId || null);
  const listed = roster.agents.find((candidate) => candidate.id === callId) ?? null;
  const thread = useSubagentMessages(sessionId || null, listed?.workloadOnly ? null : callId);
  const unlisted = useCardAgent(sessionId, listed ? null : thread.card);
  const agent = listed ?? unlisted;
  const background = useBackgroundWork(sessionId || null);
  return { roster, agent, thread, background };
}

function metadataLine(
  agent: AgentView,
  durationText: string | undefined,
  resumeCount: number | undefined,
  t: TFunction,
) {
  const parts = [t(agentStateLabelKey(agent.state))];
  if (durationText) parts.push(durationText);
  if (agent.subagentType) parts.push(agent.subagentType);
  if (agent.model) parts.push(agent.model);
  if (agent.tokens !== undefined) {
    parts.push(
      t("task:tokenCount", {
        count: agent.tokens,
        formatted: formatNumber(agent.tokens),
      }),
    );
  }
  if (agent.toolUses !== undefined) {
    parts.push(t("task:toolCount", { count: agent.toolUses }));
  }
  if (resumeCount) {
    parts.push(t("task:subagentResumed", { resumeCount: formatNumber(resumeCount) }));
  }
  return parts.join(" · ");
}

function useDetailAutoScroll(
  scrollRef: RefObject<HTMLDivElement | null>,
  messages: Message[],
  resultText: string,
  workloadOutput: string | undefined,
) {
  const atBottomRef = useRef(true);
  const previousRef = useRef<{
    firstId?: string;
    lastId?: string;
    scrollHeight: number;
  }>({ scrollHeight: 0 });

  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const handleScroll = () => {
      const distance = element.scrollHeight - element.scrollTop - element.clientHeight;
      atBottomRef.current = distance <= 8;
    };
    element.addEventListener("scroll", handleScroll, { passive: true });
    handleScroll();
    return () => element.removeEventListener("scroll", handleScroll);
  }, [scrollRef]);

  useLayoutEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const previous = previousRef.current;
    const firstId = messages[0]?.id;
    const lastId = messages[messages.length - 1]?.id;
    const olderLoaded = Boolean(
      previous.firstId && firstId && firstId !== previous.firstId && lastId === previous.lastId,
    );
    if (olderLoaded) {
      element.scrollTop += Math.max(0, element.scrollHeight - previous.scrollHeight);
    } else if (atBottomRef.current) {
      element.scrollTop = element.scrollHeight;
    }
    previousRef.current = {
      firstId,
      lastId,
      scrollHeight: element.scrollHeight,
    };
  }, [messages, resultText, scrollRef, workloadOutput]);
}

function DetailMessages({
  sessionId,
  agent,
  messages,
  resultText,
  workloadOutput,
  card,
  permissionsByToolCallId,
  onOpenFile,
}: {
  sessionId: string;
  agent: AgentView;
  messages: Message[];
  permissionsByToolCallId: Map<string, Message>;
  resultText: string;
  workloadOutput: string | undefined;
  card: Message | null;
  onOpenFile?: (path: string) => void;
}) {
  const { t } = useTranslation();
  const childrenByParentToolCallId = useMemo(
    () => buildChildrenByParentToolCallId(messages),
    [messages],
  );
  const worktreePath = useAppStore((state) =>
    getSessionWorkspacePath(state.taskSessions.items[sessionId]),
  );
  const lastContent = messages[messages.length - 1]?.content ?? "";
  const result = resultText.trim();
  const showResult = Boolean(result) && !lastContent.includes(result);
  const taskId = card?.task_id;
  return (
    <>
      {messages.map((message) => (
        <div key={message.id} data-testid={`agent-detail-message-${message.id}`} className="pb-2">
          <MessageRenderer
            comment={message}
            isTaskDescription={false}
            taskId={message.task_id}
            sessionId={sessionId}
            worktreePath={worktreePath}
            childrenByParentToolCallId={childrenByParentToolCallId}
            permissionsByToolCallId={permissionsByToolCallId}
            onOpenFile={onOpenFile}
            isContainingTurnActive={isAgentLive(agent.state)}
          />
        </div>
      ))}
      {showResult && (
        <div data-testid="agent-detail-result" className="markdown-body max-w-none pb-2 text-xs">
          <ChatPrMarkdown content={result} taskId={taskId} worktreePath={worktreePath} />
        </div>
      )}
      {workloadOutput && (
        <div data-testid="agent-detail-output" className="markdown-body max-w-none pb-2 text-xs">
          <ChatPrMarkdown content={workloadOutput} taskId={taskId} worktreePath={worktreePath} />
        </div>
      )}
      {!messages.length && !result && !workloadOutput && (
        <div className="py-4 text-xs text-muted-foreground" role="status">
          {emptyMessageForState(agent.state, t)}
        </div>
      )}
    </>
  );
}

function AgentDetailBody({
  sessionId,
  agent,
  thread,
  card,
  prompt,
  resultText,
  workloadOutput,
  touchTargets,
  onOpenFile,
}: {
  sessionId: string;
  agent: AgentView;
  thread: DetailThread;
  card: Message | null;
  prompt: string | undefined;
  resultText: string;
  workloadOutput: string | undefined;
  touchTargets: boolean;
  onOpenFile?: (path: string) => void;
}) {
  const { t } = useTranslation();
  const scrollRef = useRef<HTMLDivElement>(null);
  const messages = useMemo(() => visibleThreadMessages(thread.messages), [thread.messages]);
  // Built before filtering: a tool call renders the approval that its row absorbed.
  const permissionsByToolCallId = useMemo(
    () => buildPermissionsByToolCallId(thread.messages),
    [thread.messages],
  );
  const initialLoading =
    thread.isLoading && !messages.length && !resultText && !workloadOutput && !thread.loadError;
  useDetailAutoScroll(scrollRef, messages, resultText, workloadOutput);

  return (
    <div
      ref={scrollRef}
      data-testid="agent-detail-body"
      className="min-h-0 min-w-0 flex-1 overflow-y-auto overflow-x-hidden overscroll-contain px-3 pt-2 pb-2"
    >
      {prompt && <PromptDisclosure prompt={prompt} touchTargets={touchTargets} />}
      {thread.loadError && (
        <DetailLoadError touchTargets={touchTargets} onRetry={() => void thread.retry()} />
      )}
      {thread.hasMore && (
        <div className="mb-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={thread.isLoadingOlder}
            onClick={() => void thread.loadOlder()}
            className={cn(
              "cursor-pointer px-2 text-xs text-muted-foreground",
              touchTargets && "min-h-11",
            )}
          >
            {t("task:agentLoadEarlier")}
          </Button>
        </div>
      )}
      {initialLoading ? (
        <div className="py-4 text-xs text-muted-foreground" role="status">
          {t("task:loading")}
        </div>
      ) : (
        <DetailMessages
          sessionId={sessionId}
          agent={agent}
          messages={messages}
          resultText={resultText}
          workloadOutput={workloadOutput}
          card={card}
          permissionsByToolCallId={permissionsByToolCallId}
          onOpenFile={onOpenFile}
        />
      )}
    </div>
  );
}

function resolveDetailContent(
  agent: AgentView,
  card: Message | null,
  active: boolean,
  now: number,
  t: TFunction,
) {
  const durationMs = computeAgentDurationMs({
    durationMs: agent.durationMs,
    startedAt: agent.startedAt,
    finishedAt: agent.finishedAt,
    now,
    live: active,
  });
  const task = taskFromCard(card);
  return {
    line: metadataLine(agent, formatAgentDuration(durationMs, t), task?.resume_count, t),
    prompt: nonEmpty(task?.prompt),
    resultText: nonEmpty(task?.result_text) ?? nonEmpty(agent.resultPreview) ?? "",
    workloadOutput: nonEmpty(agent.workload?.output),
  };
}

function useDetailActions(args: {
  agent: AgentView | null;
  background: ReturnType<typeof useBackgroundWork>;
  drawer: boolean;
  sessionId: string;
  onClose?: () => void;
  onShowInChat?: (messageId: string) => void;
  t: TFunction;
}) {
  const { agent, background, drawer, sessionId, onClose, onShowInChat, t } = args;
  const sessionName = useAppStore((state) => state.taskSessions.items[sessionId]?.name);
  const [stopError, setStopError] = useState<string | null>(null);
  const handleStop = useCallback(async () => {
    const workload = agent?.workload;
    if (!workload) return;
    setStopError(null);
    const failure = await runWorkloadAction(
      background.executeAction,
      { action: "stop", work_id: workload.work_id },
      t("task:actionFailed"),
    );
    if (!failure) return;
    setStopError(
      failure.uncertain ? t("task:backgroundWorkActionUncertain") : t("task:actionFailed"),
    );
  }, [agent?.workload, background.executeAction, t]);
  const handleShowInChat = useCallback(() => {
    const sourceMessageId = agent?.sourceMessageId;
    if (!sourceMessageId) return;
    if (drawer) onClose?.();
    if (onShowInChat) {
      onShowInChat(sourceMessageId);
      return;
    }
    useDockviewStore
      .getState()
      .scrollTranscriptToMessage?.(sessionId, sourceMessageId, sessionName || t("task:chat"));
  }, [agent?.sourceMessageId, drawer, onClose, onShowInChat, sessionId, sessionName, t]);
  return { stopError, handleStop, handleShowInChat };
}

function AgentMissingState({
  title,
  roster,
  thread,
  touchTargets,
}: {
  title: string;
  roster: DetailRoster;
  thread: DetailThread;
  touchTargets: boolean;
}) {
  const { t } = useTranslation();
  if (roster.isInitialLoading || thread.isLoading) {
    return (
      <AgentDetailState title={title}>
        <div role="status">{t("task:loading")}</div>
      </AgentDetailState>
    );
  }
  if (roster.loadError || (thread.loadError && !thread.notFound)) {
    return (
      <AgentDetailState title={title}>
        <div className="flex flex-wrap items-center gap-2">
          <span>{t("task:agentLoadFailed")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              void roster.reload();
              void thread.retry();
            }}
            className={detailActionButtonClass(touchTargets)}
          >
            {t("task:retry")}
          </Button>
        </div>
      </AgentDetailState>
    );
  }
  return (
    <AgentDetailState title={title}>
      <span>{t("task:agentNoLongerAvailable")}</span>
    </AgentDetailState>
  );
}

export function AgentDetailPanel({
  sessionId,
  callId,
  panelId,
  fallbackTitle,
  variant = "tab",
  onBack,
  onClose,
  onOpenFile,
  onShowInChat,
}: AgentDetailPanelProps) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const drawer = variant === "drawer";
  const touchTargets = drawer || isMobile || !isFinePointer;
  const { roster, agent, thread, background } = useAgentDetail(sessionId, callId);
  const card = thread.card;
  const title = detailTitle(agent, card, fallbackTitle, t);
  const active = isAgentLive(agent?.state);
  const now = useAgentClock(active);
  const actions = useDetailActions({
    agent,
    background,
    drawer,
    sessionId,
    onClose,
    onShowInChat,
    t,
  });

  useEffect(() => {
    if (panelId) setPanelTitle(panelId, title);
  }, [panelId, title]);

  if (!agent) {
    return (
      <AgentMissingState
        title={title}
        roster={roster}
        thread={thread}
        touchTargets={touchTargets}
      />
    );
  }

  const content = resolveDetailContent(agent, card, active, active ? now : Date.now(), t);

  return (
    <div
      data-testid="agent-detail-panel"
      className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden bg-card text-card-foreground"
    >
      <AgentDetailHeader
        agent={agent}
        title={title}
        line={content.line}
        drawer={drawer}
        touchTargets={touchTargets}
        onBack={onBack}
        onClose={onClose}
        onShowInChat={actions.handleShowInChat}
        onStop={() => void actions.handleStop()}
      />
      {actions.stopError && (
        <div
          data-testid="agent-detail-error"
          className="shrink-0 bg-destructive/10 px-3 py-1 text-[11px] text-destructive"
        >
          {actions.stopError}
        </div>
      )}
      <TaskMarkdownFileLinkProvider
        taskId={card?.task_id}
        sessionId={sessionId}
        onOpenFile={onOpenFile}
      >
        <AgentDetailBody
          sessionId={sessionId}
          agent={agent}
          thread={thread}
          card={card}
          prompt={content.prompt}
          resultText={content.resultText}
          workloadOutput={content.workloadOutput}
          touchTargets={touchTargets}
          onOpenFile={onOpenFile}
        />
      </TaskMarkdownFileLinkProvider>
    </div>
  );
}

export function SubagentDetailPanel({
  panelId,
  params,
}: {
  panelId: string;
  params?: Record<string, unknown>;
}) {
  const sessionId = typeof params?.sessionId === "string" ? params.sessionId : "";
  const callId = typeof params?.callId === "string" ? params.callId : "";
  const { openFile } = useFileEditors();
  const fallbackTitle = typeof params?.title === "string" ? params.title : undefined;
  return (
    <AgentDetailPanel
      panelId={panelId}
      sessionId={sessionId}
      callId={callId}
      fallbackTitle={fallbackTitle}
      onOpenFile={openFile}
    />
  );
}
