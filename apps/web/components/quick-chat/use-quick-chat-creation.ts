"use client";

import type { InlineDelivery } from "./use-quick-chat-agent-selection";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import { ApiError } from "@/lib/api/client";
import { deleteTask, type DeleteTaskParams } from "@/lib/api/domains/kanban-api";
import {
  getQuickChatCreation,
  type QuickChatCreationStatusResponse,
  type QuickChatRepositoryInput,
} from "@/lib/api/domains/workspace-api";
import type { QuickChatOpeningPayload } from "@/lib/state/slices/ui/types";
import { isQuickChatSetupSessionId } from "@/lib/state/slices/ui/quick-chat-session";
import { isQuickChatStartupPending } from "./quick-chat-startup-state";
import { toQuickChatDraftAttachments } from "@/lib/state/slices/ui/quick-chat-opening-draft";
import { createOpeningMessageHandoff, writeOpeningMessageHandoff } from "./opening-message-handoff";
import {
  HOME_REPLY_TIMEOUT_MS,
  QuickChatReplyTimeout,
  isCreationStatusResponse,
  pendingCreationPayload,
  withReplyTimeout,
  type PendingQuickChatCreation,
  type QuickChatDestination,
} from "./quick-chat-creation";
import type { useQuickChatModal } from "./use-quick-chat-modal";
import type { useQuickChatSetupDraft } from "./use-quick-chat-setup-draft";

type SetupDraft = ReturnType<typeof useQuickChatSetupDraft>;
type QuickChatState = ReturnType<typeof useQuickChatModal>;
type QuickChatOwner = {
  isOpen: boolean;
  activeSessionId: string | null;
  workspaceId: string;
  userId: string;
  setupKey: number;
  generation: number;
};

export type QuickChatCreationActions = {
  pending: PendingQuickChatCreation | null;
  checking: boolean;
  start: (
    agentId: string,
    repositories: QuickChatRepositoryInput[],
    payload: QuickChatOpeningPayload,
    capturedDraft: {
      destination?: QuickChatDestination;
      workspaceSources?: import("@/lib/types/http-workspace-sources").WorkspaceSourceRequest[];
      message: string;
      attachments: FileAttachment[];
    },
  ) => Promise<boolean>;
  check: (pending?: PendingQuickChatCreation) => Promise<void>;
  retry: () => Promise<boolean>;
  remove: (options?: DeleteTaskParams) => Promise<void>;
};

type QuickChatCreationArgs = {
  workspaceId: string;
  userId: string;
  quickChat: Pick<
    QuickChatState,
    | "isOpen"
    | "activeSessionId"
    | "setupKey"
    | "sessions"
    | "handleSelectAgent"
    | "reportSetupError"
  >;
  setupDraft: SetupDraft;
  ownsInlineSetup?: () => boolean;
  inlineDelivery?: (creationId: string) => InlineDelivery;
};

function isDefiniteCreationRejection(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.errorCode === "quick_chat_creation_rejected" &&
    error.status >= 400 &&
    error.status < 500 &&
    error.status !== 408 &&
    error.status !== 429
  );
}

function ownsQuickChatSetup(owner: QuickChatOwner, current: QuickChatOwner): boolean {
  return (
    owner.isOpen &&
    owner.activeSessionId !== null &&
    isQuickChatSetupSessionId(owner.activeSessionId) &&
    current.isOpen &&
    current.activeSessionId === owner.activeSessionId &&
    current.workspaceId === owner.workspaceId &&
    current.userId === owner.userId &&
    current.generation === owner.generation
  );
}

function useQuickChatSetupOwner(args: {
  quickChat: Pick<QuickChatState, "isOpen" | "activeSessionId" | "setupKey">;
  workspaceId: string;
  userId: string;
}): React.MutableRefObject<QuickChatOwner> {
  const { quickChat, workspaceId, userId } = args;
  const activationRef = useRef<QuickChatOwner>({
    isOpen: quickChat.isOpen,
    activeSessionId: quickChat.activeSessionId,
    workspaceId,
    userId,
    setupKey: quickChat.setupKey,
    generation: 0,
  });
  useLayoutEffect(() => {
    const previous = activationRef.current;
    const changed =
      previous.isOpen !== quickChat.isOpen ||
      previous.activeSessionId !== quickChat.activeSessionId ||
      previous.workspaceId !== workspaceId ||
      previous.userId !== userId ||
      previous.setupKey !== quickChat.setupKey;
    activationRef.current = {
      isOpen: quickChat.isOpen,
      activeSessionId: quickChat.activeSessionId,
      workspaceId,
      userId,
      setupKey: quickChat.setupKey,
      generation: previous.generation + (changed ? 1 : 0),
    };
  }, [quickChat.activeSessionId, quickChat.isOpen, quickChat.setupKey, userId, workspaceId]);
  useLayoutEffect(
    () => () => {
      const previous = activationRef.current;
      activationRef.current = {
        ...previous,
        isOpen: false,
        generation: previous.generation + 1,
      };
    },
    [],
  );
  return activationRef;
}

function useQuickChatCreationStatus(args: QuickChatCreationArgs) {
  const { workspaceId, userId, quickChat, setupDraft } = args;
  const [checking, setChecking] = useState(false);
  const autoCheckedCreationRef = useRef<string | null>(null);
  const activeLookupsRef = useRef(new Set<string>());
  const activationRef = useQuickChatSetupOwner({ quickChat, workspaceId, userId });
  const openQuickChat = useAppStore((state) => state.openQuickChat);
  const upsertQuickChatSessionFromEvent = useAppStore(
    (state) => state.upsertQuickChatSessionFromEvent,
  );
  const agentProfiles = useAppStore((state) => state.agentProfiles?.items ?? []);
  const setQuickChatInitialPrompt = useAppStore((state) => state.setQuickChatInitialPrompt);
  const pendingCreation = setupDraft.pendingCreation;

  const check = useCallback(
    async (candidate?: PendingQuickChatCreation) => {
      const pending = candidate ?? pendingCreation;
      if (!pending || activeLookupsRef.current.has(pending.creationId)) return;
      autoCheckedCreationRef.current = pending.creationId;
      activeLookupsRef.current.add(pending.creationId);
      try {
        await lookupQuickChatCreation({
          workspaceId,
          userId,
          candidate: pending,
          pendingCreation,
          activationRef,
          setupDraft,
          agentProfiles,
          openQuickChat,
          upsertQuickChatSessionFromEvent,
          setQuickChatInitialPrompt,
          setChecking,
          ownsInlineSetup: args.ownsInlineSetup,
          inlineDelivery: args.inlineDelivery,
        });
      } finally {
        activeLookupsRef.current.delete(pending.creationId);
      }
    },
    [
      agentProfiles,
      args.ownsInlineSetup,
      args.inlineDelivery,
      openQuickChat,
      pendingCreation,
      setQuickChatInitialPrompt,
      setupDraft,
      upsertQuickChatSessionFromEvent,
      userId,
      workspaceId,
    ],
  );
  const pendingCreationSession = quickChat.sessions.find(
    (session) => session.creationId === pendingCreation?.creationId,
  );
  useEffect(() => {
    if (!pendingCreation) {
      autoCheckedCreationRef.current = null;
      return;
    }
    const restoredReceipt =
      pendingCreation.state !== "submitting" && !pendingCreation.replyTimedOut;
    const receivedSession = pendingCreation.state === "submitting" && pendingCreationSession;
    if (
      (!restoredReceipt && !receivedSession) ||
      autoCheckedCreationRef.current === pendingCreation.creationId
    )
      return;
    autoCheckedCreationRef.current = pendingCreation.creationId;
    void check(pendingCreation);
  }, [check, pendingCreation, pendingCreationSession]);

  return { checking, check };
}

async function lookupQuickChatCreation(args: {
  workspaceId: string;
  userId: string;
  candidate?: PendingQuickChatCreation;
  pendingCreation: PendingQuickChatCreation | null;
  activationRef: React.MutableRefObject<QuickChatOwner>;
  setupDraft: SetupDraft;
  agentProfiles: Array<{ id: string; cli_passthrough?: boolean }>;
  openQuickChat: (...args: [string, string, string, "chat", string]) => void;
  upsertQuickChatSessionFromEvent: (args: {
    kind: "chat";
    sessionId: string;
    taskId: string;
    workspaceId: string;
    agentProfileId: string;
    creationId: string;
    startupPending: boolean;
  }) => void;
  setQuickChatInitialPrompt: (sessionId: string, payload: QuickChatOpeningPayload) => void;
  setChecking: (checking: boolean) => void;
  ownsInlineSetup?: () => boolean;
  inlineDelivery?: QuickChatCreationArgs["inlineDelivery"];
}): Promise<void> {
  const pending = args.candidate ?? args.pendingCreation;
  if (!pending) return;
  const owner = args.activationRef.current;
  args.setChecking(true);
  try {
    const lookup = getQuickChatCreation(args.workspaceId, pending.creationId);
    const response: unknown = await (args.ownsInlineSetup
      ? withReplyTimeout(lookup, HOME_REPLY_TIMEOUT_MS)
      : lookup);
    if (args.ownsInlineSetup?.() === false) return;
    applyQuickChatCreationStatus(args, pending, owner, response);
  } catch {
    if (args.ownsInlineSetup?.() !== false) {
      args.setupDraft.updatePendingCreation(pending.creationId, { state: "unknown" });
    }
  } finally {
    args.setChecking(false);
  }
}

function applyQuickChatCreationStatus(
  args: Parameters<typeof lookupQuickChatCreation>[0],
  pending: PendingQuickChatCreation,
  owner: QuickChatOwner,
  response: unknown,
) {
  if (!isCreationStatusResponse(response, pending.creationId)) {
    args.setupDraft.updatePendingCreation(pending.creationId, { state: "unknown" });
    return;
  }
  const resolved = response as QuickChatCreationStatusResponse;
  const complete = resolved.creation_complete && Boolean(resolved.session_id) && !resolved.archived;
  const accepted = args.setupDraft.updatePendingCreation(pending.creationId, {
    state: complete ? "accepted" : "incomplete",
    taskId: resolved.task_id,
    sessionId: resolved.session_id,
    sessionState: resolved.session_state,
    archived: resolved.archived,
  });
  if (!accepted || !complete || !resolved.session_id) return;
  if (!args.ownsInlineSetup && !ownsQuickChatSetup(owner, args.activationRef.current)) return;
  handOffAcceptedQuickChat(args, pending, resolved);
}

function handOffAcceptedQuickChat(
  args: Parameters<typeof lookupQuickChatCreation>[0],
  pending: PendingQuickChatCreation,
  accepted: QuickChatCreationStatusResponse,
) {
  const profileId = accepted.agent_profile_id ?? pending.agentProfileId;
  args.upsertQuickChatSessionFromEvent({
    kind: "chat",
    sessionId: accepted.session_id!,
    taskId: accepted.task_id,
    workspaceId: args.workspaceId,
    agentProfileId: profileId,
    creationId: pending.creationId,
    startupPending: isQuickChatStartupPending({ sessionState: accepted.session_state }),
  });
  const isPassthrough = args.agentProfiles.find(
    (profile) => profile.id === profileId,
  )?.cli_passthrough;
  if (!args.ownsInlineSetup && !isPassthrough) {
    persistAcceptedOpeningHandoff(
      args.userId,
      args.workspaceId,
      accepted.session_id!,
      pendingCreationPayload(pending),
      pending.messageAttempted,
    );
  }
  if (!args.inlineDelivery || args.inlineDelivery(pending.creationId) === "activate") {
    args.openQuickChat(accepted.session_id!, args.workspaceId, profileId, "chat", accepted.task_id);
  }
  args.setupDraft.clearCapturedDraft(
    pending.message,
    toQuickChatDraftAttachments(pending.attachments),
  );
  args.setupDraft.clearPendingCreation(pending.creationId);
}

function persistAcceptedOpeningHandoff(
  userId: string,
  workspaceId: string,
  sessionId: string,
  payload: QuickChatOpeningPayload,
  attempted: boolean,
) {
  writeOpeningMessageHandoff(
    { userId, workspaceId, sessionId },
    createOpeningMessageHandoff(payload, attempted),
  );
}

function useRemovePendingCreation({ setupDraft, quickChat }: QuickChatCreationArgs) {
  const { pendingCreation, clearPendingCreation } = setupDraft;
  return useCallback(
    async (options: DeleteTaskParams = {}) => {
      const pending = pendingCreation;
      if (!pending?.taskId) return;
      try {
        await deleteTask(pending.taskId, options);
        clearPendingCreation(pending.creationId);
      } catch (error) {
        quickChat.reportSetupError(error);
      }
    },
    [clearPendingCreation, pendingCreation, quickChat],
  );
}

function useCreationFailure({
  clearPendingCreation,
  updatePendingCreation,
}: QuickChatCreationArgs["setupDraft"]) {
  return useCallback(
    (pending: PendingQuickChatCreation, error: unknown) => {
      if (isDefiniteCreationRejection(error)) {
        clearPendingCreation(pending.creationId);
        return true;
      }
      updatePendingCreation(pending.creationId, { state: "unknown" });
      return false;
    },
    [clearPendingCreation, updatePendingCreation],
  );
}

type SubmitPendingCreationOptions = {
  pending: PendingQuickChatCreation;
  payload: QuickChatOpeningPayload;
  capturedAttachments?: FileAttachment[];
  check: (pending?: PendingQuickChatCreation) => Promise<void>;
  quickChat: QuickChatCreationArgs["quickChat"];
  setupDraft: QuickChatCreationArgs["setupDraft"];
  handleFailure: (pending: PendingQuickChatCreation, error: unknown) => boolean;
  ownsInlineSetup?: () => boolean;
  inlineDelivery?: QuickChatCreationArgs["inlineDelivery"];
};

async function submitPendingCreation(options: SubmitPendingCreationOptions): Promise<boolean> {
  const { pending, payload, capturedAttachments, check, quickChat, setupDraft } = options;
  const { ownsInlineSetup, inlineDelivery, handleFailure } = options;
  const { clearCapturedDraft, clearPendingCreation, updatePendingCreation } = setupDraft;
  let definiteFailure = false;
  let timedOut = false;
  const started = await quickChat.handleSelectAgent(
    pending.agentProfileId,
    pending.repositories,
    payload,
    pending.creationId,
    {
      destination: pending.destination,
      workspaceSources: pending.workspaceSources,
      ownsInlineSetup,
      inlineDelivery: inlineDelivery ? () => inlineDelivery(pending.creationId) : undefined,
      onFailure: (error) => {
        if (error instanceof QuickChatReplyTimeout) {
          timedOut = true;
          updatePendingCreation(pending.creationId, { state: "unknown", replyTimedOut: true });
          return;
        }
        if (ownsInlineSetup?.() !== false) definiteFailure = handleFailure(pending, error);
      },
    },
  );
  if (started) {
    clearCapturedDraft(
      pending.message,
      capturedAttachments ?? toQuickChatDraftAttachments(pending.attachments),
    );
    clearPendingCreation(pending.creationId);
    return true;
  }
  if (timedOut) return false;
  if (!definiteFailure && ownsInlineSetup?.() !== false) {
    updatePendingCreation(pending.creationId, { state: "unknown" });
    await check(pending);
  }
  return false;
}

function useQuickChatCreationSubmission(
  args: QuickChatCreationArgs,
  check: (pending?: PendingQuickChatCreation) => Promise<void>,
) {
  const { setupDraft, quickChat, ownsInlineSetup, inlineDelivery } = args;
  const retrying = useRef(false);
  const { pendingCreation, beginPendingCreation, updatePendingCreation } = setupDraft;
  const handleFailure = useCreationFailure(setupDraft);
  const submit = useCallback(
    (
      pending: PendingQuickChatCreation,
      payload: QuickChatOpeningPayload,
      capturedAttachments?: FileAttachment[],
    ) =>
      submitPendingCreation({
        pending,
        payload,
        capturedAttachments,
        check,
        quickChat,
        setupDraft,
        handleFailure,
        ownsInlineSetup,
        inlineDelivery,
      }),
    [check, handleFailure, inlineDelivery, ownsInlineSetup, quickChat, setupDraft],
  );
  const start = useCallback<QuickChatCreationActions["start"]>(
    async (agentId, repositories, payload, capturedDraft) => {
      if (ownsInlineSetup?.() === false) return false;
      const pending = beginPendingCreation(
        payload,
        agentId,
        repositories,
        capturedDraft.destination,
        capturedDraft.workspaceSources,
      );
      if (!pending) return false;
      return submit(pending, payload, capturedDraft.attachments);
    },
    [beginPendingCreation, ownsInlineSetup, submit],
  );
  const retry = useCallback(async () => {
    if (!pendingCreation || retrying.current || ownsInlineSetup?.() === false) return false;
    retrying.current = true;
    try {
      if (ownsInlineSetup) await check(pendingCreation);
      if (ownsInlineSetup?.() === false) return false;
      if (
        !updatePendingCreation(pendingCreation.creationId, {
          state: "submitting",
          replyTimedOut: false,
        })
      )
        return false;
      return await submit(pendingCreation, pendingCreationPayload(pendingCreation));
    } finally {
      retrying.current = false;
    }
  }, [check, ownsInlineSetup, pendingCreation, submit, updatePendingCreation]);
  const remove = useRemovePendingCreation(args);
  return { start, retry, remove };
}

export function useQuickChatCreation(args: QuickChatCreationArgs): QuickChatCreationActions {
  const status = useQuickChatCreationStatus(args);
  const submission = useQuickChatCreationSubmission(args, status.check);
  return useMemo(
    () => ({
      pending: args.setupDraft.pendingCreation,
      checking: status.checking,
      check: status.check,
      ...submission,
    }),
    [args.setupDraft.pendingCreation, status.check, status.checking, submission],
  );
}
