"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  getChatDraftAttachments,
  getChatDraftText,
  removeSessionStorage,
  setChatDraftAttachments,
  setChatDraftContent,
  setChatDraftText,
  restoreAttachmentPreview,
} from "@/lib/local-storage";
import { deleteAttachment } from "@/lib/api/domains/attachment-api";
import { t } from "@/lib/i18n";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import type { TaskRepoRow } from "@/components/task-create-dialog-types";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import type { QuickChatOpeningPayload } from "@/lib/state/slices/ui/types";
import type { QuickChatRepositoryInput } from "@/lib/api/domains/workspace-api";
import type { WorkspaceSourceRequest } from "@/lib/types/http-workspace-sources";
import {
  QUICK_CHAT_RUNTIME_ID,
  type PendingQuickChatCreation,
  type QuickChatDestination,
  toQuickChatAttachmentDescriptors,
} from "./quick-chat-creation";
import { generateUUID } from "@/lib/utils";

export type QuickChatSetupDraft = {
  destination?: QuickChatDestination;
  message: string;
  attachments: FileAttachment[];
  agentProfileId: string;
  agentProfileExplicit: boolean;
  repositoriesExplicit: boolean;
  destinationExplicit: boolean;
  environmentNotice?: "repository-worktree" | "folder-local";
  repositories: TaskRepoRow[];
  workspaceSources: TaskWorkspaceSelection[];
};

const EMPTY_DRAFT: QuickChatSetupDraft = {
  message: "",
  attachments: [],
  agentProfileId: "",
  agentProfileExplicit: false,
  repositoriesExplicit: false,
  destinationExplicit: false,
  repositories: [],
  workspaceSources: [],
};

const QUICK_CHAT_SETUP_PREFERENCES = "kandev.quickChatSetup.preferences";

type QuickChatSetupSurface = "modal" | "home";

function quickChatSetupStorageScope(
  workspaceId: string,
  userId: string,
  surface: QuickChatSetupSurface,
) {
  const identity = `${userId}:${workspaceId}`;
  return surface === "home" ? `home:${identity}` : identity;
}

function quickChatSetupDraftId(scope: string): string {
  return `quick-chat-setup-draft:${scope}`;
}

function creationStorageKey(scope: string): string {
  return `quick-chat-creation:${scope}`;
}

function readPendingCreation(scope: string): PendingQuickChatCreation | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = window.sessionStorage.getItem(creationStorageKey(scope));
    if (!raw) return null;
    const value = JSON.parse(raw) as Partial<PendingQuickChatCreation>;
    if (
      typeof value.creationId !== "string" ||
      typeof value.clientMessageId !== "string" ||
      typeof value.message !== "string" ||
      typeof value.agentProfileId !== "string" ||
      !Array.isArray(value.repositories) ||
      (value.workspaceSources !== undefined && !Array.isArray(value.workspaceSources)) ||
      !Array.isArray(value.attachments)
    )
      return null;
    return {
      ...value,
      state: value.state === "submitting" ? "unknown" : value.state,
    } as PendingQuickChatCreation;
  } catch {
    return null;
  }
}

export function ownsHomeCreation(workspaceId: string, userId: string, creationId: string) {
  return (
    readPendingCreation(quickChatSetupStorageScope(workspaceId, userId, "home"))?.creationId ===
    creationId
  );
}

function abandonedCreationKey(workspaceId: string, userId: string): string {
  return `quick-chat-creation-abandoned:${quickChatSetupStorageScope(workspaceId, userId, "home")}`;
}

export function abandonHomeCreation(workspaceId: string, userId: string): void {
  if (typeof window === "undefined") return;
  try {
    const receipt = readPendingCreation(quickChatSetupStorageScope(workspaceId, userId, "home"));
    if (!receipt) return;
    window.sessionStorage.setItem(abandonedCreationKey(workspaceId, userId), receipt.creationId);
  } catch {
    // Keep browser storage failure from blocking Quick Chat creation.
  }
}

export function attendHomeCreation(workspaceId: string, userId: string): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.removeItem(abandonedCreationKey(workspaceId, userId));
  } catch {
    // Keep browser storage failure from blocking Quick Chat creation.
  }
}

export function isHomeCreationAbandoned(
  workspaceId: string,
  userId: string,
  creationId: string,
): boolean {
  if (typeof window === "undefined") return false;
  try {
    return window.sessionStorage.getItem(abandonedCreationKey(workspaceId, userId)) === creationId;
  } catch {
    return false;
  }
}

function pendingCreationForScope(
  pendingByScope: Record<string, PendingQuickChatCreation | null>,
  scope: string,
): PendingQuickChatCreation | null {
  return Object.prototype.hasOwnProperty.call(pendingByScope, scope)
    ? (pendingByScope[scope] ?? null)
    : readPendingCreation(scope);
}

function writePendingCreation(scope: string, pending: PendingQuickChatCreation | null): void {
  if (typeof window === "undefined") return;
  try {
    const key = creationStorageKey(scope);
    if (!pending) window.sessionStorage.removeItem(key);
    else window.sessionStorage.setItem(key, JSON.stringify(pending));
  } catch {
    // Keep browser storage failure from blocking Quick Chat creation.
  }
}

function restoreSetupAttachments(draftId: string): FileAttachment[] {
  return getChatDraftAttachments(draftId).map((stored) => {
    const restored = restoreAttachmentPreview(stored);
    const expiresAt = restored.expiresAt ? Date.parse(restored.expiresAt) : Number.NaN;
    const isExpired = Number.isFinite(expiresAt) && expiresAt <= Date.now();
    const hasRecoverableData = Boolean(restored.data || (restored.attachmentId && !isExpired));
    return {
      ...restored,
      uploadStatus: hasRecoverableData ? "ready" : "failed",
      ...(!hasRecoverableData ? { uploadError: t("task:attachmentUploadFailed") } : {}),
    };
  });
}

function readQuickChatSetupDraft(scope: string): QuickChatSetupDraft {
  const draftId = quickChatSetupDraftId(scope);
  return {
    message: getChatDraftText(draftId),
    attachments: restoreSetupAttachments(draftId),
    agentProfileId: "",
    agentProfileExplicit: false,
    repositoriesExplicit: false,
    destinationExplicit: false,
    repositories: [],
    workspaceSources: [],
  };
}

function persistQuickChatSetupDraft(scope: string, draft: QuickChatSetupDraft): void {
  const draftId = quickChatSetupDraftId(scope);
  setChatDraftText(draftId, draft.message);
  setChatDraftAttachments(draftId, draft.attachments);
}

const uploadReceivers = new Map<string, (added: FileAttachment[]) => void>();

export function receiveHomeUploads(
  workspaceId: string,
  userId: string,
  receive: (added: FileAttachment[]) => void,
) {
  const scope = quickChatSetupStorageScope(workspaceId, userId, "home");
  uploadReceivers.set(scope, receive);
  return () => {
    if (uploadReceivers.get(scope) === receive) uploadReceivers.delete(scope);
  };
}

// Only the completed uploads belong to the old mount. A later visit may have edited the draft.
export function finishHomeUploads(
  workspaceId: string,
  userId: string,
  previous: FileAttachment[],
  next: FileAttachment[],
) {
  const scope = quickChatSetupStorageScope(workspaceId, userId, "home");
  const added = next.filter(
    (file) => file.attachmentId && !previous.some((old) => old.attachmentId === file.attachmentId),
  );
  if (!added.length) return;
  const receive = uploadReceivers.get(scope);
  if (receive) return receive(added);
  const draftId = quickChatSetupDraftId(scope);
  setChatDraftAttachments(draftId, [...getChatDraftAttachments(draftId), ...added]);
}

function clearStoredQuickChatSetupDraft(scope: string): void {
  const draftId = quickChatSetupDraftId(scope);
  setChatDraftText(draftId, "");
  setChatDraftContent(draftId, null);
  setChatDraftAttachments(draftId, []);
}

function useQuickChatDraftState(scope: string) {
  const [draftsByScope, setDraftsByScope] = useState(() => ({
    [scope]: readQuickChatSetupDraft(scope),
  }));
  const latestDrafts = useRef(draftsByScope);
  const generations = useRef<Record<string, number>>({});
  const generation = generations.current[scope] ?? 0;
  const fallbackDraft = useMemo(() => readQuickChatSetupDraft(scope), [scope]);
  const draft = draftsByScope[scope] ?? fallbackDraft;

  const update = useCallback(
    (patch: Partial<QuickChatSetupDraft>): boolean => {
      if ((generations.current[scope] ?? 0) !== generation) return false;
      const current = latestDrafts.current[scope] ?? fallbackDraft;
      const next = { ...current, ...patch };
      const updated = { ...latestDrafts.current, [scope]: next };
      latestDrafts.current = updated;
      setDraftsByScope(updated);
      persistQuickChatSetupDraft(scope, next);
      return true;
    },
    [fallbackDraft, generation, scope],
  );

  const clear = useCallback(
    (discardAttachments: boolean) => {
      const current = latestDrafts.current[scope] ?? fallbackDraft;
      generations.current[scope] = (generations.current[scope] ?? 0) + 1;
      clearStoredQuickChatSetupDraft(scope);
      latestDrafts.current = { ...latestDrafts.current, [scope]: EMPTY_DRAFT };
      setDraftsByScope(latestDrafts.current);
      if (discardAttachments) {
        current.attachments.forEach((attachment) => {
          if (attachment.attachmentId)
            void deleteAttachment(attachment.attachmentId).catch(() => undefined);
        });
      }
    },
    [fallbackDraft, scope],
  );

  const clearCapturedDraft = useCallback(
    (
      message: string,
      attachments: Array<Pick<FileAttachment, "id" | "attachmentId" | "fileName" | "mimeType">>,
    ) => {
      const current = latestDrafts.current[scope] ?? fallbackDraft;
      const sameAttachments =
        current.attachments.length === attachments.length &&
        current.attachments.every((item, index) => {
          const captured = attachments[index];
          const sameUpload =
            item.attachmentId && captured?.attachmentId
              ? item.attachmentId === captured.attachmentId
              : item.id === captured?.id;
          return (
            sameUpload &&
            item.fileName === captured?.fileName &&
            item.mimeType === captured?.mimeType
          );
        });
      if (current.message !== message || !sameAttachments) return false;
      const next = { ...current, message: "", attachments: [] };
      const updated = { ...latestDrafts.current, [scope]: next };
      latestDrafts.current = updated;
      setDraftsByScope(updated);
      setChatDraftText(quickChatSetupDraftId(scope), "");
      setChatDraftContent(quickChatSetupDraftId(scope), null);
      setChatDraftAttachments(quickChatSetupDraftId(scope), []);
      return true;
    },
    [fallbackDraft, scope],
  );

  return {
    draft,
    update,
    clear,
    clearCapturedDraft,
  };
}

function usePendingQuickChatCreation(scope: string) {
  const [pendingByScope, setPendingByScope] = useState(() => ({
    [scope]: readPendingCreation(scope),
  }));
  const latestPending = useRef(pendingByScope);
  const pendingCreation = pendingCreationForScope(pendingByScope, scope);

  useEffect(() => {
    if (!Object.prototype.hasOwnProperty.call(pendingByScope, scope)) {
      const hydrated = { ...pendingByScope, [scope]: readPendingCreation(scope) };
      latestPending.current = hydrated;
      setPendingByScope(hydrated);
      return;
    }
    latestPending.current = pendingByScope;
    writePendingCreation(scope, pendingByScope[scope] ?? null);
  }, [pendingByScope, scope]);

  const beginPendingCreation = useCallback(
    (
      payload: QuickChatOpeningPayload,
      agentProfileId: string,
      repositories: QuickChatRepositoryInput[],
      destination?: QuickChatDestination,
      workspaceSources?: WorkspaceSourceRequest[],
    ): PendingQuickChatCreation | null => {
      if (pendingCreationForScope(latestPending.current, scope)) return null;
      const pending: PendingQuickChatCreation = {
        creationId: generateUUID(),
        clientMessageId: payload.clientMessageId ?? generateUUID(),
        message: payload.message,
        attachments: toQuickChatAttachmentDescriptors(payload.attachments),
        agentProfileId,
        destination,
        repositories: repositories.map((row) => ({ ...row })),
        ...(workspaceSources !== undefined
          ? { workspaceSources: workspaceSources.map((source) => ({ ...source })) }
          : {}),
        runtimeId: QUICK_CHAT_RUNTIME_ID,
        state: "submitting",
        messageAttempted: false,
      };
      const updated = { ...latestPending.current, [scope]: pending };
      latestPending.current = updated;
      setPendingByScope(updated);
      writePendingCreation(scope, pending);
      return pending;
    },
    [scope],
  );

  const updatePendingCreation = useCallback(
    (creationId: string, patch: Partial<PendingQuickChatCreation>) => {
      const current = pendingCreationForScope(latestPending.current, scope);
      if (!current || current.creationId !== creationId) return false;
      const next = { ...current, ...patch };
      const updated = { ...latestPending.current, [scope]: next };
      latestPending.current = updated;
      setPendingByScope(updated);
      writePendingCreation(scope, next);
      return true;
    },
    [scope],
  );

  const clearPendingCreation = useCallback(
    (creationId?: string) => {
      const current = pendingCreationForScope(latestPending.current, scope);
      if (!current || (creationId && current.creationId !== creationId)) return false;
      const updated = { ...latestPending.current, [scope]: null };
      latestPending.current = updated;
      setPendingByScope(updated);
      writePendingCreation(scope, null);
      return true;
    },
    [scope],
  );

  return { pendingCreation, beginPendingCreation, updatePendingCreation, clearPendingCreation };
}

export function useQuickChatSetupDraft(
  workspaceId: string,
  userId = "local",
  surface: QuickChatSetupSurface = "modal",
) {
  const scope = quickChatSetupStorageScope(workspaceId, userId, surface);
  useEffect(() => {
    if (surface === "modal") {
      removeSessionStorage(`${QUICK_CHAT_SETUP_PREFERENCES}.${userId}.${workspaceId}`);
    }
  }, [surface, userId, workspaceId]);
  const draft = useQuickChatDraftState(scope);
  const creation = usePendingQuickChatCreation(scope);
  return { ...draft, ...creation };
}
