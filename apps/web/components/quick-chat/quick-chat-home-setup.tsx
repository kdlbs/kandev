import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useAppStoreApi } from "@/components/state-provider";
import { QuickChatSetup } from "./quick-chat-setup";
import { useQuickChatCreation } from "./use-quick-chat-creation";
import {
  finishHomeUploads,
  ownsHomeCreation,
  receiveHomeUploads,
  useQuickChatSetupDraft,
  type QuickChatSetupDraft,
} from "./use-quick-chat-setup-draft";
import type { useQuickChatModal } from "./use-quick-chat-modal";

const noConfigurationChat = async () => false;
const noop = () => {};
const registerDiscard = () => noop;

export function QuickChatHomeSetup({
  workspaceId,
  userId,
  target,
  quickChat,
}: {
  workspaceId: string;
  userId: string;
  target: HTMLElement;
  quickChat: ReturnType<typeof useQuickChatModal>;
}) {
  const store = useAppStoreApi();
  const mounted = useRef(false);
  const ownsInlineSetup = useCallback(() => {
    const state = store.getState();
    return (
      mounted.current &&
      target.isConnected &&
      !state.quickChat.isOpen &&
      state.workspaces.activeId === workspaceId &&
      (state.auth.user?.id ?? "local") === userId
    );
  }, [store, target, userId, workspaceId]);
  const inlineDelivery = useCallback(
    (creationId: string) => {
      const state = store.getState();
      if ((state.auth.user?.id ?? "local") !== userId) return "ignore";
      if (!ownsInlineSetup() && !ownsHomeCreation(workspaceId, userId, creationId)) return "ignore";
      return state.workspaces.activeId === workspaceId ? "activate" : "retain";
    },
    [ownsInlineSetup, store, userId, workspaceId],
  );
  const draft = useQuickChatSetupDraft(workspaceId, userId, "home");
  const creation = useQuickChatCreation({
    workspaceId,
    userId,
    setupDraft: draft,
    quickChat,
    ownsInlineSetup,
    inlineDelivery,
  });
  const uploads = useRef(draft.draft.attachments);
  const [uploadRevision, setUploadRevision] = useState(0);
  useLayoutEffect(
    () =>
      receiveHomeUploads(workspaceId, userId, (added) => {
        uploads.current = [...uploads.current, ...added];
        draft.update({ attachments: uploads.current });
        // The form reads initial attachments once, including uploads from a previous visit.
        setUploadRevision((revision) => revision + 1);
      }),
    [workspaceId, userId, draft.update],
  );
  const updateDraft = useCallback(
    (patch: Partial<QuickChatSetupDraft>) => {
      const previous = uploads.current;
      if (patch.attachments) uploads.current = patch.attachments;
      if (ownsInlineSetup()) return draft.update(patch);
      if (!patch.attachments || (store.getState().auth.user?.id ?? "local") !== userId)
        return false;
      finishHomeUploads(workspaceId, userId, previous, patch.attachments);
      return true;
    },
    [draft.update, ownsInlineSetup, store, userId, workspaceId],
  );
  const { resetAgentSelection } = quickChat;
  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      resetAgentSelection();
    };
  }, [resetAgentSelection]);
  return createPortal(
    <QuickChatSetup
      key={uploadRevision}
      workspaceId={workspaceId}
      surface="home"
      kind="chat"
      canCreateConfigurationChat={false}
      pendingAgentId={quickChat.pendingAgentId}
      configurationStarting={false}
      configurationError={null}
      quickChatError={quickChat.setupError}
      pendingCreation={creation.pending}
      checkingCreation={creation.checking}
      onCheckCreation={creation.check}
      onRetryCreation={creation.retry}
      onDeleteCreation={creation.remove}
      draft={draft.draft}
      onDraftChange={updateDraft}
      onStartQuickChat={creation.start}
      onStartConfigChat={noConfigurationChat}
      onKindChange={noop}
      onDiscardDraft={noop}
      onRegisterDiscard={registerDiscard}
    />,
    target,
  );
}
