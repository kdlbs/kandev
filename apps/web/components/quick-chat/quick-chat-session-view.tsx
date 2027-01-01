"use client";

import { useAppStore } from "@/components/state-provider";
import { useEnsureTaskSession } from "@/hooks/use-ensure-task-session";
import { useTask } from "@/hooks/use-task";
import {
  useSessionResumption,
  type TaskArchiveState,
} from "@/hooks/domains/session/use-session-resumption";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { useQuickChatTaskSummary } from "@/hooks/domains/task/use-quick-chat-task-summary";
import { PassthroughTerminal } from "@/components/task/passthrough-terminal";
import { SessionRecoveryFeedback } from "@/components/task/ensure-session-error";
import { TaskLaunchErrorProvider } from "@/components/task/task-launch-error-context";
import { TaskSharedError } from "@/components/task/task-shared-error";
import type { TaskSession } from "@/lib/types/http";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import type { QuickChatSession } from "@/lib/state/slices/ui/types";
import { QuickChatContent } from "./quick-chat-content";
import type { ChatInputToolbarVariant } from "@/components/task/chat/chat-input-toolbar";
import { readLastAgentError } from "@/lib/session-last-agent-error";
import { useTranslation } from "react-i18next";
import { ConfigChatRestartStatus } from "@/components/config-chat/config-chat-restart-status";
import { isQuickChatStartupPending } from "./quick-chat-startup-state";

function useIsQuickChatPassthrough(sessionId: string) {
  return useAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    if (typeof session?.is_passthrough === "boolean") return session.is_passthrough;
    const profileId =
      session?.agent_profile_id ??
      state.quickChat.sessions.find((item) => item.sessionId === sessionId)?.agentProfileId;
    if (!profileId) return false;
    return state.agentProfiles.items.find((profile) => profile.id === profileId)?.cli_passthrough;
  });
}

type QuickChatSessionViewProps = {
  session: QuickChatSession;
  /** Skip proactive settings/capability discovery for an existing-session read surface. */
  loadSettings?: boolean;
  onInitialPromptAttempted?: () => void;
  /** Default `true`. `false` maps to `useSessionResumption`'s
   *  `skipAutomaticRecovery`, so the check-and-resume and remote-status
   *  retry effects do nothing; resume/retry/restore stay manual actions. */
  automaticRecovery?: boolean;
  /** Renders `QuickChatContent` with the `minimal` toolbar (Submit and Stop,
   *  no mode, model, or attach control) instead of the standard or kind
   *  `config` `attachments` toolbar. */
  hideSessionSelectors?: boolean;
  /** Any value other than `undefined`, `null` included, overrides
   *  `resolveTaskArchiveState`. */
  taskArchiveState?: TaskArchiveState;
  /** Inserted once through the composer's `chatInputRef.insertText`, not
   *  sent. See {@link useQuickChatInitialDraft}. */
  initialDraft?: string;
  /** Applied to the composer message once per submit, before
   *  `buildSubmitMessage`. See {@link useSubmitHandler}. */
  transformOutgoing?: (message: string) => string;
  /** Hides the "Environment prepared" and "Started agent" rows once the agent
   *  booted. See {@link hideSuccessfulStartupRows}. */
  hideStartupRows?: boolean;
  /** Coordinator copilot: status line while running, one chip of tool calls
   *  after. See {@link QuickChatContent}. */
  activityDisplay?: boolean;
};

function resolveTaskArchiveState(
  taskId: string | null,
  task: { isArchived?: boolean } | null,
  quickChatTaskId: string | null,
): boolean | null {
  if (!taskId) return null;
  if (task) return task.isArchived === true;
  // Ephemeral Quick Chat tasks are intentionally absent from the kanban task
  // cache. Their hydrated tab is the authoritative live-task source.
  return quickChatTaskId === taskId ? false : null;
}

/** `hideSessionSelectors` reduces every kind to submit/stop; kind `config`
 *  keeps the attach control beside submit. */
function resolveToolbarVariant(
  hideSessionSelectors: boolean | undefined,
  kind: QuickChatSession["kind"],
): ChatInputToolbarVariant {
  if (hideSessionSelectors) return "minimal";
  if (kind === "config") return "attachments";
  return "standard";
}

/** Any value other than `undefined`, `null` included, overrides
 *  {@link resolveTaskArchiveState}. */
function resolveEffectiveTaskArchiveState(
  explicit: TaskArchiveState | undefined,
  taskId: string | null,
  task: { isArchived?: boolean } | null,
  quickChatTaskId: string | null,
): TaskArchiveState {
  if (explicit !== undefined) return explicit;
  return resolveTaskArchiveState(taskId, task, quickChatTaskId);
}

function preventQuickChatAutoResume(
  sessionId: string,
  taskId: string | null,
  taskSession: TaskSession | null,
  summary: TaskStatusSummary | null | undefined,
  acceptedStartupPending: boolean,
): boolean {
  return Boolean(
    acceptedStartupPending ||
    (taskId && !taskSession) ||
    (summary?.active_error &&
      (summary.active_error.scope === "task" || summary.active_error.session_id === sessionId)) ||
    summary?.task_error ||
    readLastAgentError(taskSession?.metadata),
  );
}

export function QuickChatSessionView(props: QuickChatSessionViewProps) {
  const { session } = props;
  const restart = useAppStore((state) => state.quickChat.configChatRestarts?.[session.workspaceId]);
  if (session.kind === "config" && restart) {
    return <ConfigChatRestartStatus workspaceId={session.workspaceId} />;
  }
  return <ActiveQuickChatSessionView {...props} />;
}

// eslint-disable-next-line max-lines-per-function -- composes session, recovery, and inline-chat state for one tab
function ActiveQuickChatSessionView({
  session,
  onInitialPromptAttempted,
  automaticRecovery = true,
  loadSettings,
  hideSessionSelectors,
  taskArchiveState: taskArchiveStateProp,
  initialDraft,
  transformOutgoing,
  hideStartupRows,
  activityDisplay,
}: QuickChatSessionViewProps) {
  const { t } = useTranslation();
  // A tab can arrive from a task event, which carries no session payload.
  // Fetch the row on open so such a tab is usable, not just visible.
  useEnsureTaskSession(session.sessionId);
  const taskSession = useAppStore((state) => state.taskSessions.items[session.sessionId] ?? null);
  const quickChatTaskId = useAppStore(
    (state) =>
      state.quickChat.sessions.find((item) => item.sessionId === session.sessionId)?.taskId ?? null,
  );
  const taskId = taskSession ? (session.taskId ?? taskSession.task_id ?? null) : quickChatTaskId;
  const task = useTask(taskId);
  const statusSummary = useTaskStatusSummary(taskId, task?.statusSummary);
  useQuickChatTaskSummary(taskId, Boolean(task), session.workspaceId);
  const taskArchiveState = resolveEffectiveTaskArchiveState(
    taskArchiveStateProp,
    taskId,
    task,
    quickChatTaskId,
  );
  const acceptedStartupPending =
    session.kind === "chat" &&
    isQuickChatStartupPending({
      startupPending: session.startupPending,
      sessionState: taskSession?.state,
    });
  const resumption = useSessionResumption(taskId, session.sessionId, taskArchiveState, {
    skipAutomaticRecovery: !automaticRecovery,
    preventAutoResume: preventQuickChatAutoResume(
      session.sessionId,
      taskId,
      taskSession,
      statusSummary,
      acceptedStartupPending,
    ),
  });
  const isPassthrough = useIsQuickChatPassthrough(session.sessionId);
  const recoveryFeedback = (
    <SessionRecoveryFeedback
      error={resumption.error}
      notice={resumption.notice}
      recoveryFailure={resumption.recoveryFailure}
      onRetry={() => void resumption.resumeSession()}
      retryDisabled={
        resumption.resumptionState === "checking" || resumption.resumptionState === "resuming"
      }
    />
  );
  const sessionContent = isPassthrough ? (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      {recoveryFeedback}
      <div className="min-h-0 flex-1">
        <PassthroughTerminal key={session.sessionId} sessionId={session.sessionId} mode="agent" />
      </div>
    </div>
  ) : (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex min-h-0 flex-1 flex-col">
        <QuickChatContent
          loadSettings={loadSettings}
          sessionId={session.sessionId}
          workspaceId={session.workspaceId}
          taskId={taskId}
          openingMessageEnabled={session.kind === "chat"}
          toolbarVariant={resolveToolbarVariant(hideSessionSelectors, session.kind)}
          placeholderOverride={
            session.kind === "config" ? t("chat:configChatPlaceholder") : undefined
          }
          initialPrompt={session.initialPrompt}
          onInitialPromptAttempted={onInitialPromptAttempted}
          startupPending={acceptedStartupPending}
          initialDraft={initialDraft}
          transformOutgoing={transformOutgoing}
          hideStartupRows={hideStartupRows}
          activityDisplay={activityDisplay}
        />
      </div>
    </div>
  );

  if (!taskId) return sessionContent;
  const launchErrorValue = {
    taskId,
    workspaceId: task?.workspaceId ?? "",
    statusSummary,
    automaticRecovery: resumption,
  };
  return (
    <TaskLaunchErrorProvider value={launchErrorValue}>
      <div className="flex min-h-0 flex-1 flex-col">
        <TaskSharedError />
        {sessionContent}
      </div>
    </TaskLaunchErrorProvider>
  );
}
