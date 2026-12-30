import { useCallback, useLayoutEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { useAppStoreApi } from "@/components/state-provider";
import { QuickChatSetup } from "./quick-chat-setup";
import { useQuickChatCreation } from "./use-quick-chat-creation";
import { useQuickChatSetupDraft, type QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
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
  const draft = useQuickChatSetupDraft(workspaceId, userId, "home");
  const creation = useQuickChatCreation({
    workspaceId,
    userId,
    setupDraft: draft,
    quickChat,
    ownsInlineSetup,
  });
  const updateDraft = useCallback(
    (patch: Partial<QuickChatSetupDraft>) => ownsInlineSetup() && draft.update(patch),
    [draft.update, ownsInlineSetup],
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
