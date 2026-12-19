"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { RefObject } from "react";
import type {
  ChatInputContainerHandle,
  ChatSubmitPayload,
  ChatSubmitResult,
  MessageAttachment,
} from "@/components/task/chat/chat-input-container";
import type { QueuedMessage } from "@/lib/state/slices/session/types";
import type { Message } from "@/lib/types/http";
import {
  matchesOpeningMessage,
  matchesOpeningQueueEntry,
  openingMessageHandoffKey,
  readOpeningMessageHandoff,
  removeOpeningMessageHandoff,
  toOpeningMessageSubmitPayload,
  writeOpeningMessageHandoff,
  type OpeningMessageHandoff,
  type OpeningMessageHandoffIdentity,
} from "./opening-message-handoff";

type UseQuickChatOpeningMessageArgs = {
  enabled: boolean;
  identity: OpeningMessageHandoffIdentity;
  taskId: string | null;
  sessionState?: string | null;
  inputMode: "direct" | "queue" | "unavailable";
  queueReady: boolean;
  queueLoading: boolean;
  queueOperationActive: () => boolean;
  messagesLoading: boolean;
  messages: Message[];
  queueEntries: QueuedMessage[];
  submit: (payload: ChatSubmitPayload) => ChatSubmitResult;
  inputRef: RefObject<ChatInputContainerHandle | null>;
  removeQueueEntry: (entryId: string) => Promise<unknown>;
  onAttempted?: () => void;
};

function isTerminalSessionState(sessionState: string | null | undefined) {
  return sessionState === "FAILED" || sessionState === "COMPLETED" || sessionState === "CANCELLED";
}

function canAdmitOpeningMessage(args: UseQuickChatOpeningMessageArgs) {
  if (!args.enabled || !args.taskId || !args.sessionState || args.messagesLoading) return false;
  if (args.sessionState === "CREATED") return false;
  if (args.sessionState === "STARTING") {
    return (
      args.inputMode === "queue" &&
      args.queueReady &&
      !args.queueLoading &&
      !args.queueOperationActive()
    );
  }
  return args.inputMode === "direct" || (args.inputMode === "queue" && args.queueReady);
}

function composerIsEmpty(inputRef: RefObject<ChatInputContainerHandle | null>) {
  const input = inputRef.current;
  return Boolean(input && !input.getValue().trim() && input.getAttachments().length === 0);
}

type HandoffAction = "reconcile-message" | "reconcile-queue" | "fail" | "wait" | "admit";
type PendingOpeningEdit = { handoff: OpeningMessageHandoff; storageKey: string };

function resolveHandoffAction(
  args: UseQuickChatOpeningMessageArgs,
  handoff: OpeningMessageHandoff,
): HandoffAction {
  if (args.messages.some((message) => matchesOpeningMessage(message, handoff))) {
    return "reconcile-message";
  }
  if (args.queueEntries.some((entry) => matchesOpeningQueueEntry(entry, handoff))) {
    return "reconcile-queue";
  }
  if (isTerminalSessionState(args.sessionState)) {
    if (args.messagesLoading || args.queueLoading) return "wait";
    return handoff.attempted || !canAdmitOpeningMessage(args) ? "fail" : "admit";
  }
  if (handoff.attempted || !canAdmitOpeningMessage(args)) return "wait";
  return "admit";
}

function admitOpeningMessage(args: {
  handoff: OpeningMessageHandoff;
  storageKey: string;
  latestArgs: { current: UseQuickChatOpeningMessageArgs };
  inFlight: Set<string>;
  setHandoff: (next: OpeningMessageHandoff | null) => void;
}) {
  const { handoff, storageKey, latestArgs, inFlight, setHandoff } = args;
  const attemptKey = `${storageKey}:${handoff.clientMessageId}`;
  if (inFlight.has(attemptKey)) return;
  inFlight.add(attemptKey);
  const attempted = { ...handoff, attempted: true, status: "pending" as const };
  setHandoff(attempted);
  latestArgs.current.onAttempted?.();
  let submitResult: ChatSubmitResult;
  try {
    submitResult = latestArgs.current.submit(toOpeningMessageSubmitPayload(attempted));
  } catch {
    const current = readOpeningMessageHandoff(latestArgs.current.identity);
    if (current?.clientMessageId === attempted.clientMessageId) {
      setHandoff({ ...current, status: "failed" });
    }
    inFlight.delete(attemptKey);
    return;
  }
  void Promise.resolve(submitResult)
    .then((result) => {
      if (result !== false) return;
      const current = readOpeningMessageHandoff(latestArgs.current.identity);
      if (!current || current.clientMessageId !== attempted.clientMessageId) return;
      const accepted =
        latestArgs.current.messages.some((message) => matchesOpeningMessage(message, current)) ||
        latestArgs.current.queueEntries.some((entry) => matchesOpeningQueueEntry(entry, current));
      if (!accepted) setHandoff({ ...current, status: "failed" });
    })
    .catch(() => {
      const current = readOpeningMessageHandoff(latestArgs.current.identity);
      if (current?.clientMessageId === attempted.clientMessageId) {
        setHandoff({ ...current, status: "failed" });
      }
    })
    .finally(() => inFlight.delete(attemptKey));
}

function useFailedOpeningMessageEdit(args: {
  enabled: boolean;
  handoff: OpeningMessageHandoff | null;
  latestArgs: { current: UseQuickChatOpeningMessageArgs };
  storageKey: string;
  setHandoff: (next: OpeningMessageHandoff | null) => void;
}) {
  const { enabled, handoff, latestArgs, storageKey, setHandoff } = args;
  const [pendingEdit, setPendingEdit] = useState<PendingOpeningEdit | null>(null);
  const [restoredDraftStorageKey, setRestoredDraftStorageKey] = useState<string | null>(null);
  const editedRef = useRef<string | null>(null);

  useEffect(() => {
    editedRef.current = null;
    setPendingEdit(null);
    setRestoredDraftStorageKey(null);
  }, [enabled, storageKey]);

  const onComposerMounted = useCallback(() => {
    if (!pendingEdit || pendingEdit.storageKey !== storageKey) return;
    const inputRef = latestArgs.current.inputRef;
    const input = inputRef.current;
    if (!input?.getTextareaElement()) return;
    if (!composerIsEmpty(inputRef)) {
      setPendingEdit(null);
      editedRef.current = null;
      return;
    }
    if (pendingEdit.handoff.text) input.insertText(pendingEdit.handoff.text, 0, 0);
    if (pendingEdit.handoff.attachments.length) {
      input.restoreStagedAttachments?.(pendingEdit.handoff.attachments as MessageAttachment[]);
    }
    setHandoff(null);
    setPendingEdit(null);
    setRestoredDraftStorageKey(storageKey);
  }, [latestArgs, pendingEdit, setHandoff, storageKey]);

  const edit = useCallback(async () => {
    const current = handoff;
    const currentArgs = latestArgs.current;
    if (!current || current.status !== "failed" || !composerIsEmpty(currentArgs.inputRef)) return;
    if (editedRef.current === current.clientMessageId) return;
    editedRef.current = current.clientMessageId;
    const queued = currentArgs.queueEntries.find((entry) =>
      matchesOpeningQueueEntry(entry, current),
    );
    try {
      if (queued) await currentArgs.removeQueueEntry(queued.id);
    } catch {
      editedRef.current = null;
      return;
    }
    const input = currentArgs.inputRef.current;
    if (!input || !composerIsEmpty(currentArgs.inputRef)) {
      editedRef.current = null;
      return;
    }
    if (!input.getTextareaElement()) {
      setRestoredDraftStorageKey(storageKey);
      setPendingEdit({ handoff: current, storageKey });
      return;
    }
    if (current.text) input.insertText(current.text, 0, 0);
    if (current.attachments.length) {
      input.restoreStagedAttachments?.(current.attachments as MessageAttachment[]);
    }
    setHandoff(null);
    setRestoredDraftStorageKey(storageKey);
  }, [handoff, latestArgs, setHandoff, storageKey]);

  const showComposerForStoppedSession =
    pendingEdit?.storageKey === storageKey ||
    (restoredDraftStorageKey === storageKey &&
      isTerminalSessionState(latestArgs.current.sessionState));
  const editDisabled =
    pendingEdit?.storageKey === storageKey || !composerIsEmpty(latestArgs.current.inputRef);
  return { edit, editDisabled, onComposerMounted, showComposerForStoppedSession };
}

export function useQuickChatOpeningMessage(args: UseQuickChatOpeningMessageArgs) {
  const { userId, workspaceId, sessionId } = args.identity;
  const storageKey = openingMessageHandoffKey(args.identity);
  const [stored, setStored] = useState(() => ({
    storageKey,
    handoff: args.enabled ? readOpeningMessageHandoff(args.identity) : null,
  }));
  const handoff = stored.storageKey === storageKey ? stored.handoff : null;
  const latestArgs = useRef(args);
  latestArgs.current = args;
  const inFlightRef = useRef(new Set<string>());

  const setHandoff = useCallback(
    (next: OpeningMessageHandoff | null) => {
      const identity = { userId, workspaceId, sessionId };
      if (next) writeOpeningMessageHandoff(identity, next);
      else removeOpeningMessageHandoff(identity);
      setStored({ storageKey, handoff: next });
    },
    [sessionId, storageKey, userId, workspaceId],
  );

  const failedEdit = useFailedOpeningMessageEdit({
    enabled: args.enabled,
    handoff,
    latestArgs,
    storageKey,
    setHandoff,
  });

  useEffect(() => {
    setStored({
      storageKey,
      handoff: args.enabled ? readOpeningMessageHandoff(args.identity) : null,
    });
    inFlightRef.current.clear();
  }, [args.enabled, sessionId, storageKey, userId, workspaceId]);

  useEffect(() => {
    if (!args.enabled || stored.storageKey !== storageKey || !handoff) return;
    const action = resolveHandoffAction(args, handoff);
    if (action === "reconcile-message") {
      args.inputRef.current?.clearAcceptedPayload?.({
        message: handoff.text,
        attachments: handoff.attachments as MessageAttachment[],
      });
      setHandoff(null);
      return;
    }
    if (action === "reconcile-queue") {
      if (!handoff.attempted) setHandoff({ ...handoff, attempted: true });
      return;
    }
    if (action === "fail") {
      if (handoff.status !== "failed") setHandoff({ ...handoff, status: "failed" });
      return;
    }
    if (action !== "admit") return;
    admitOpeningMessage({
      handoff,
      storageKey,
      latestArgs,
      inFlight: inFlightRef.current,
      setHandoff,
    });
  }, [args, handoff, setHandoff, storageKey, stored.storageKey]);
  return {
    handoff,
    blocksSubmit: Boolean(handoff),
    ...failedEdit,
  };
}
