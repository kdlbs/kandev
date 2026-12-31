import { useCallback, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useAppStoreApi } from "@/components/state-provider";
import { QuickChatSetup } from "./quick-chat-setup";
import { useQuickChatCreation } from "./use-quick-chat-creation";
import { pendingCreationMatchesDraft } from "./quick-chat-creation";
import type { InlineDelivery } from "./use-quick-chat-agent-selection";
import {
  abandonHomeCreation,
  attendHomeCreation,
  finishHomeUploads,
  isHomeCreationAbandoned,
  ownsHomeCreation,
  receiveHomeUploads,
  useQuickChatSetupDraft,
  type QuickChatSetupDraft,
} from "./use-quick-chat-setup-draft";
import type { useQuickChatModal } from "./use-quick-chat-modal";

const noConfigurationChat = async () => false;
const noop = () => {};
const registerDiscard = () => noop;

function useHomeDelivery(
  workspaceId: string,
  userId: string,
  pendingId: string | undefined,
  ownsInlineSetup: () => boolean,
  resetForm: React.Dispatch<React.SetStateAction<number>>,
) {
  const store = useAppStoreApi();
  const dismissed = useRef<string | null>(null);
  useLayoutEffect(() => {
    if (!pendingId) {
      if (dismissed.current) resetForm((revision) => revision + 1);
      dismissed.current = null;
      return;
    }
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape" && ownsInlineSetup()) dismissed.current = pendingId;
    };
    document.addEventListener("keydown", dismiss);
    return () => document.removeEventListener("keydown", dismiss);
  }, [pendingId, ownsInlineSetup, resetForm]);
  const deliver = useCallback(
    (creationId: string): InlineDelivery => {
      if ((store.getState().auth.user?.id ?? "local") !== userId) return "ignore";
      if (ownsInlineSetup()) {
        if (
          dismissed.current === creationId ||
          isHomeCreationAbandoned(workspaceId, userId, creationId)
        ) {
          dismissed.current = creationId;
          return "retain";
        }
        return "activate";
      }
      return ownsHomeCreation(workspaceId, userId, creationId) ? "retain" : "ignore";
    },
    [ownsInlineSetup, store, userId, workspaceId],
  );
  const attend = useCallback(() => {
    dismissed.current = null;
    attendHomeCreation(workspaceId, userId);
  }, [userId, workspaceId]);
  return { deliver, attend };
}

function useHomeCreationHandlers(
  scope: string,
  attend: () => void,
  retry: () => Promise<boolean>,
  check: () => Promise<void>,
) {
  const retryCreation = useCallback(() => {
    attend();
    return trackSubmission(scope, retry);
  }, [attend, retry, scope]);
  const checkCreation = useCallback(async () => {
    attend();
    await trackSubmission(scope, async () => {
      await check();
      return false;
    });
  }, [attend, check, scope]);
  return { retryCreation, checkCreation };
}

type HomeStartCreation = ReturnType<typeof useQuickChatCreation>["start"];

function useHomeStartCreation(
  scope: string,
  creation: ReturnType<typeof useQuickChatCreation>,
  retryCreation: () => Promise<boolean>,
) {
  const { pending, start } = creation;
  return useCallback(
    (...args: Parameters<HomeStartCreation>) => {
      const [agentProfileId, repositories, payload, capturedDraft] = args;
      const matchesPending =
        pending?.state === "unknown" &&
        pendingCreationMatchesDraft(pending, {
          agentProfileId,
          repositories,
          workspaceSources: capturedDraft.workspaceSources,
          destination: capturedDraft.destination,
          message: payload.message,
          attachments: capturedDraft.attachments,
        });
      if (matchesPending) return retryCreation();
      return trackSubmission(scope, () => start(...args));
    },
    [pending, retryCreation, scope, start],
  );
}

type HomeSetupProps = {
  workspaceId: string;
  userId: string;
  target: HTMLElement;
  quickChat: ReturnType<typeof useQuickChatModal>;
};

// A live request owns its receipt until it has updated the scoped draft.
// A full reload loses this map and recovers from session storage as usual.
const homeSubmissions = new Map<string, Promise<boolean>>();

async function trackSubmission(scope: string, submit: () => Promise<boolean>) {
  if (homeSubmissions.has(scope)) return false;
  const request = submit();
  homeSubmissions.set(scope, request);
  try {
    return await request;
  } finally {
    if (homeSubmissions.get(scope) === request) homeSubmissions.delete(scope);
  }
}

export function QuickChatHomeSetup(props: HomeSetupProps) {
  const scope = JSON.stringify([props.workspaceId, props.userId]);
  const { workspaceId, userId } = props;
  const [previous, setPrevious] = useState(() => homeSubmissions.get(scope));
  useLayoutEffect(
    () => () => {
      if (homeSubmissions.has(scope)) abandonHomeCreation(workspaceId, userId);
    },
    [scope, userId, workspaceId],
  );
  useLayoutEffect(() => {
    if (!previous) return;
    const settled = () => setPrevious(undefined);
    void previous.then(settled, settled);
  }, [previous]);
  // Read the settled draft afresh instead of checking status while the POST is live.
  return (
    <HomeForm key={previous ? "waiting" : "ready"} {...props} scope={scope} waiting={!!previous} />
  );
}

function useHomeInlineSetup(
  store: ReturnType<typeof useAppStoreApi>,
  target: HTMLElement,
  workspaceId: string,
  userId: string,
) {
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
  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  return ownsInlineSetup;
}

function HomeForm({
  workspaceId,
  userId,
  target,
  quickChat,
  scope,
  waiting,
}: HomeSetupProps & { scope: string; waiting: boolean }) {
  const store = useAppStoreApi();
  const ownsInlineSetup = useHomeInlineSetup(store, target, workspaceId, userId);
  const draft = useQuickChatSetupDraft(workspaceId, userId, "home");
  const [formRevision, setFormRevision] = useState(0);
  const delivery = useHomeDelivery(
    workspaceId,
    userId,
    draft.pendingCreation?.creationId,
    ownsInlineSetup,
    setFormRevision,
  );
  const creation = useQuickChatCreation({
    workspaceId,
    userId,
    setupDraft: waiting ? { ...draft, pendingCreation: null } : draft,
    quickChat,
    ownsInlineSetup,
    inlineDelivery: delivery.deliver,
  });
  const { retryCreation, checkCreation } = useHomeCreationHandlers(
    scope,
    delivery.attend,
    creation.retry,
    creation.check,
  );
  const startCreation = useHomeStartCreation(scope, creation, retryCreation);
  const uploads = useRef(draft.draft.attachments);
  useLayoutEffect(
    () =>
      receiveHomeUploads(workspaceId, userId, (added) => {
        uploads.current = [...uploads.current, ...added];
        draft.update({ attachments: uploads.current });
        // The form reads initial attachments once, including uploads from a previous visit.
        setFormRevision((revision) => revision + 1);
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
  useLayoutEffect(() => resetAgentSelection, [resetAgentSelection]);
  return createPortal(
    <QuickChatSetup
      key={formRevision}
      workspaceId={workspaceId}
      surface="home"
      kind="chat"
      canCreateConfigurationChat={false}
      pendingAgentId={quickChat.pendingAgentId}
      configurationStarting={false}
      configurationError={null}
      quickChatError={quickChat.setupError}
      pendingCreation={
        waiting && draft.pendingCreation
          ? { ...draft.pendingCreation, state: "submitting" }
          : creation.pending
      }
      checkingCreation={creation.checking}
      onCheckCreation={checkCreation}
      onRetryCreation={retryCreation}
      onDeleteCreation={creation.remove}
      draft={draft.draft}
      onDraftChange={updateDraft}
      onStartQuickChat={startCreation}
      onStartConfigChat={noConfigurationChat}
      onKindChange={noop}
      onDiscardDraft={noop}
      onRegisterDiscard={registerDiscard}
    />,
    target,
  );
}
