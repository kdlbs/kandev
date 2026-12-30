"use client";

import { createOpeningMessageHandoff, writeOpeningMessageHandoff } from "./opening-message-handoff";
import {
  HOME_REPLY_TIMEOUT_MS,
  QuickChatReplyTimeout,
  withReplyTimeout,
  type QuickChatDestination,
} from "./quick-chat-creation";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  getQuickChatRetainedSessionFromError,
  startQuickChat,
  type QuickChatRepositoryInput,
  type StartQuickChatRequest,
} from "@/lib/api/domains/workspace-api";
import {
  isTaskDeleteDirtyWorktreeError,
  isTaskDeletePreviewOutdatedError,
} from "@/lib/api/task-delete-errors";
import { isQuickChatSetupSessionId } from "@/lib/state/slices/ui/quick-chat-session";
import { recordAgentProfileRecentUseBestEffort } from "@/lib/agent-profile-recent-use";
import type { QuickChatOpeningPayload } from "@/lib/state/slices/ui/types";
import type { WorkspaceSourceRequest } from "@/lib/types/http-workspace-sources";
import type { QuickChatStore } from "./use-quick-chat-modal";
import { isQuickChatStartupPending } from "./quick-chat-startup-state";
import { quickChatSetupErrorMessage } from "./quick-chat-setup-errors";

export type InlineDelivery = "activate" | "retain" | "ignore";

function homeReplyTimeoutMs(ownsInlineSetup: (() => boolean) | undefined) {
  return ownsInlineSetup ? HOME_REPLY_TIMEOUT_MS : undefined;
}

function shouldReportSelectionError(
  error: unknown,
  superseded: boolean,
  inlineSetupLost: boolean,
): boolean {
  if (error instanceof QuickChatReplyTimeout) return false;
  return !superseded && !inlineSetupLost;
}

type StartQuickChatForAgentOptions = {
  submitOpening?: boolean;
  destination?: QuickChatDestination;
  workspaceId: string;
  agentId: string;
  store: QuickChatStore;
  repositories: QuickChatRepositoryInput[];
  workspaceSources?: WorkspaceSourceRequest[];
  openingPayload?: QuickChatOpeningPayload;
  creationId?: string;
  replyTimeoutMs?: number;
};

function workspaceSourceFields(
  workspaceSources: WorkspaceSourceRequest[] | undefined,
  repositories: QuickChatRepositoryInput[],
):
  | { workspace_sources: WorkspaceSourceRequest[] }
  | { repositories: QuickChatRepositoryInput[] }
  | Record<string, never> {
  if (workspaceSources !== undefined) return { workspace_sources: workspaceSources };
  if (repositories.length > 0) return { repositories };
  return {};
}

function buildQuickChatStartInput({
  submitOpening,
  destination,
  workspaceId,
  agentId,
  store,
  repositories,
  workspaceSources,
  openingPayload,
  creationId,
}: StartQuickChatForAgentOptions) {
  const agent = store.agentProfiles.find((profile) => profile.id === agentId);
  const sessionCount =
    store.sessions.filter(
      (session) =>
        session.workspaceId === workspaceId &&
        (session.kind ?? "chat") === "chat" &&
        !isQuickChatSetupSessionId(session.sessionId),
    ).length + 1;
  // i18n-exempt: persisted as the quick-chat task title, same contract as use-config-chat.ts.
  const initialName = `${agent?.label || "Agent"} - Chat ${sessionCount}`;
  const request = {
    ...(destination
      ? {
          executor_id: destination.executorId,
          ...(destination.profileId ? { executor_profile_id: destination.profileId } : {}),
        }
      : {}),
    ...(creationId ? { creation_id: creationId } : {}),
    agent_profile_id: agentId,
    title: initialName,
    ...(store.agentGeneratedTaskTitles ? { auto_title: true } : {}),
    ...workspaceSourceFields(workspaceSources, repositories),
    ...(submitOpening && openingPayload
      ? {
          prompt: openingPayload.message,
          ...(openingPayload.attachments?.length
            ? { attachments: openingPayload.attachments }
            : {}),
        }
      : {}),
  } satisfies StartQuickChatRequest;
  return { initialName, request };
}

async function startQuickChatForAgent(options: StartQuickChatForAgentOptions) {
  const { workspaceId, agentId, creationId } = options;
  const { initialName, request } = buildQuickChatStartInput(options);
  try {
    const reply = startQuickChat(workspaceId, request);
    const response = await (options.replyTimeoutMs
      ? withReplyTimeout(reply, options.replyTimeoutMs)
      : reply);
    return {
      sessionId: response.session_id,
      name: initialName,
      taskId: response.task_id,
      agentProfileId: response.agent_profile_id ?? agentId,
      creationId: response.creation_id,
      creationComplete: creationId
        ? response.creation_complete === true
        : (response.creation_complete ?? true),
      sessionState: response.session_state,
      archived: response.archived === true,
    };
  } catch (error) {
    if (creationId) throw error;
    const retained = getQuickChatRetainedSessionFromError(error);
    if (!retained) throw error;
    return { ...retained, name: initialName, agentProfileId: agentId };
  }
}

type QuickChatStartResult = Awaited<ReturnType<typeof startQuickChatForAgent>>;

function recordRecentAgentUse(store: QuickChatStore, agentProfileId: string): void {
  recordAgentProfileRecentUseBestEffort("quick_chat", agentProfileId, (record) =>
    store.applyAgentProfileRecentUse("quick_chat", record),
  );
}

function upsertIncompleteCreation(
  store: QuickChatStore,
  workspaceId: string,
  creationId: string,
  result: QuickChatStartResult,
): void {
  if (!result.sessionId || !result.taskId) return;
  store.upsertQuickChatSessionFromEvent({
    sessionId: result.sessionId,
    workspaceId,
    agentProfileId: result.agentProfileId,
    kind: "chat",
    taskId: result.taskId,
    creationId,
    startupPending: isQuickChatStartupPending({ sessionState: result.sessionState }),
  });
}

function reconcileIncompleteStart(
  store: QuickChatStore,
  workspaceId: string,
  creationId: string | undefined,
  result: QuickChatStartResult,
): boolean {
  if (
    !creationId ||
    (result.creationId === creationId &&
      result.creationComplete &&
      result.sessionId &&
      !result.archived)
  ) {
    return false;
  }
  if (!result.archived) upsertIncompleteCreation(store, workspaceId, creationId, result);
  return true;
}

function reconcileSupersededStart(
  store: QuickChatStore,
  workspaceId: string,
  creationId: string | undefined,
  result: QuickChatStartResult,
): void {
  if (!result.sessionId || !result.taskId) return;
  store.upsertQuickChatSessionFromEvent({
    sessionId: result.sessionId,
    workspaceId,
    agentProfileId: result.agentProfileId,
    kind: "chat",
    taskId: result.taskId,
    name: result.name,
    creationId,
    startupPending: isQuickChatStartupPending({ sessionState: result.sessionState }),
  });
  recordRecentAgentUse(store, result.agentProfileId);
}

function activateQuickChatStart(
  options: StartQuickChatForAgentOptions & {
    retainOnly: boolean;
    setupSessionId: string | null;
    userId: string;
    result: QuickChatStartResult & { sessionId: string; taskId: string };
  },
): void {
  const { workspaceId, store, openingPayload, creationId, setupSessionId, userId, result } =
    options;
  recordRecentAgentUse(store, result.agentProfileId);
  if (setupSessionId && isQuickChatSetupSessionId(setupSessionId)) {
    store.closeQuickChatSession(setupSessionId);
  }
  if (creationId) {
    store.upsertQuickChatSessionFromEvent({
      sessionId: result.sessionId,
      workspaceId,
      agentProfileId: result.agentProfileId,
      kind: "chat",
      taskId: result.taskId,
      name: result.name,
      creationId,
    });
  }
  if (openingPayload && !options.submitOpening) {
    writeOpeningMessageHandoff(
      { userId, workspaceId, sessionId: result.sessionId },
      createOpeningMessageHandoff(openingPayload, false),
    );
  }
  if (options.retainOnly) return;
  store.openQuickChat(result.sessionId, workspaceId, result.agentProfileId, "chat", result.taskId);
  store.renameQuickChatSession(result.sessionId, result.name);
}

// A submitted Home message belongs to its session even after navigation.
function resolveStartDelivery(
  inlineDelivery: (() => InlineDelivery) | undefined,
  lost: boolean,
  superseded: boolean,
) {
  if (inlineDelivery) return inlineDelivery();
  if (lost) return "ignore";
  return superseded ? "superseded" : "activate";
}

function useQuickChatSelectionRequestState(workspaceId: string) {
  const [pendingAgentId, setPendingAgentId] = useState<string | null>(null);
  const [setupError, setSetupError] = useState<string | null>(null);
  const latestRequestId = useRef(0);
  const workspaceRef = useRef(workspaceId);

  useEffect(() => {
    if (workspaceRef.current === workspaceId) return;
    workspaceRef.current = workspaceId;
    latestRequestId.current += 1;
    setPendingAgentId(null);
    setSetupError(null);
  }, [workspaceId]);

  const reset = useCallback(() => {
    latestRequestId.current += 1;
    setPendingAgentId(null);
    setSetupError(null);
  }, []);
  return { pendingAgentId, setPendingAgentId, setupError, setSetupError, latestRequestId, reset };
}

export function useAgentSelection(workspaceId: string, store: QuickChatStore, userId: string) {
  const { t } = useTranslation();
  const requestState = useQuickChatSelectionRequestState(workspaceId);
  const { pendingAgentId, setPendingAgentId, setupError, setSetupError, latestRequestId, reset } =
    requestState;
  const reportSetupError = useCallback(
    (error: unknown) => {
      if (isTaskDeletePreviewOutdatedError(error))
        return setSetupError(t("task:deletePreflightError"));
      if (isTaskDeleteDirtyWorktreeError(error))
        return setSetupError(t("task:deleteDirtyWorktreeDescription"));
      setSetupError(quickChatSetupErrorMessage(error, t) ?? t("chat:unknownError"));
    },
    [setSetupError, t],
  );

  const handleSelectAgent = useCallback(
    async (
      agentId: string,
      repositories: QuickChatRepositoryInput[] = [],
      openingPayload?: QuickChatOpeningPayload,
      creationId?: string,
      options?: {
        onFailure: (error: unknown) => void;
        ownsInlineSetup?: () => boolean;
        inlineDelivery?: () => InlineDelivery;
        destination?: QuickChatDestination;
        workspaceSources?: WorkspaceSourceRequest[];
      },
    ): Promise<boolean> => {
      const requestId = ++latestRequestId.current;
      const { ownsInlineSetup, inlineDelivery } = options ?? {};
      const inlineSetupLost = () => ownsInlineSetup?.() === false;
      const superseded = () => latestRequestId.current !== requestId;
      const setupSessionId = ownsInlineSetup ? null : store.activeSessionId;
      setSetupError(null);
      setPendingAgentId(agentId);
      try {
        const start = {
          ...options,
          // Home may disappear before the response. Submit its opening with session creation.
          submitOpening: Boolean(
            ownsInlineSetup ||
            store.agentProfiles.some(
              (profile) => profile.id === agentId && profile.cli_passthrough,
            ),
          ),
          workspaceId,
          agentId,
          store,
          repositories,
          openingPayload,
          creationId,
          replyTimeoutMs: homeReplyTimeoutMs(ownsInlineSetup),
        };
        const result = await startQuickChatForAgent(start);
        const delivery = resolveStartDelivery(inlineDelivery, inlineSetupLost(), superseded());
        if (delivery === "ignore") return false;
        if (reconcileIncompleteStart(store, workspaceId, creationId, result)) return false;
        if (!result.sessionId || !result.taskId) throw new Error(t("chat:unknownError"));
        if (delivery === "superseded") {
          reconcileSupersededStart(store, workspaceId, creationId, result);
          return false;
        }
        activateQuickChatStart({
          ...start,
          retainOnly: delivery === "retain",
          setupSessionId,
          userId,
          result: { ...result, sessionId: result.sessionId, taskId: result.taskId },
        });
        return true;
      } catch (error) {
        options?.onFailure(error);
        if (!shouldReportSelectionError(error, superseded(), inlineSetupLost())) return false;
        setSetupError(quickChatSetupErrorMessage(error, t));
        return false;
      } finally {
        if (latestRequestId.current === requestId) setPendingAgentId(null);
      }
    },
    [latestRequestId, setPendingAgentId, setSetupError, store, t, userId, workspaceId],
  );

  return { pendingAgentId, setupError, reportSetupError, reset, handleSelectAgent };
}
