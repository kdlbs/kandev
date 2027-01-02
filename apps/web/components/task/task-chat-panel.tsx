"use client";

/* eslint-disable max-lines -- this component composes the complete transcript surface. */

import { visiblePrompt } from "@/lib/utils/system-tags";
import { findMessageRow } from "./chat/message-list-native-scroll";
import { SessionlessChatContentContext } from "./sessionless-chat-content";
import { SelectionActionSlotProvider } from "@/components/shared/selection-action-slot";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  memo,
  useContext,
  type MutableRefObject,
  type RefObject,
} from "react";
import { SessionRecoveryProvider } from "./chat/session-recovery-context";
import { OpenAgentProvider } from "./chat/subagents/open-agent";
import { PanelRoot, PanelBody } from "./panel-primitives";
import { ComposerFooterAllocation } from "./chat/composer-disclosure";
import { isNestedVerticalScrollInput } from "./chat/chat-scroll-motion";
import {
  getTranscriptResponseScrollDelta,
  type OversizedResponseAlignment,
} from "./chat/transcript-response-alignment";
import { useSettingsData } from "@/hooks/domains/settings/use-settings-data";
import {
  type ChatInputContainerHandle,
  type ChatSubmitPayload,
  type ChatSubmitResult,
} from "@/components/task/chat/chat-input-container";
import { MessageList } from "@/components/task/chat/message-list";
import type { HistoricalTurnDiffTarget } from "@/lib/state/diff-target-types";
import {
  type MessageListHandle,
  type LastPromptEdge,
  filterLaunchErrorItems,
  getFirstUserMessageId,
  resolveLastPromptControls,
  type TranscriptVisibilityUpdateSource,
} from "@/components/task/chat/message-list-shared";
import { AnchoredLastPromptBar } from "@/components/task/chat/anchored-last-prompt-bar";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  isVisualViewportKeyboardOpen,
  useVisualViewportOffset,
} from "@/hooks/use-visual-viewport-offset";
import { useIsTaskArchived } from "./task-archived-context";
import { useChatPanelState } from "./chat/use-chat-panel-state";
import { ChatInputArea, useSubmitHandler, useChatPanelHandlers } from "./chat/chat-input-area";
import { useDockviewStore, type TranscriptScrollTarget } from "@/lib/state/dockview-store";
import { ClarificationPanelSection } from "./chat/clarification-panel-section";
import { useStartedClarificationGroup } from "./chat/clarification-draft-context";
import { useComposerAgentStartHint } from "./chat/use-composer-agent-start-hint";
import { PanelSearchBar } from "@/components/search/panel-search-bar";
import { SessionSearchHits } from "@/components/task/chat/session-search-hits";
import { usePanelSearch } from "@/hooks/use-panel-search";
import { useSessionSearch } from "@/hooks/domains/session/use-session-search";
import { useSessionSubscriptionUsage } from "@/hooks/domains/session/use-session-subscription-usage";
import { useLazyLoadMessages } from "@/hooks/use-lazy-load-messages";
import {
  dividerCursorForRenderedItems,
  findUnreadDividerItemId,
  newestAcknowledgeableMessageId,
} from "@/lib/session-unread-divider";
import { useSessionReadTracking } from "./chat/use-session-read-tracking";
import { isSessionReadableInPanel } from "./chat/session-read-ownership";
import { useDrainOlderMessages } from "@/components/task/chat/use-drain-older-messages";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { useSessionPrompts } from "@/hooks/domains/session/use-session-prompts";
import { resolveLastPromptMessage } from "@/lib/session-last-prompt";
import type { Message } from "@/lib/types/http";

import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { getSessionWorkspacePath } from "@/lib/session-workspace-path";
import type { AppState } from "@/lib/state/store";
import type { StoreApi } from "zustand";
import { routePanelMouseDown } from "./chat/route-panel-mouse-down";
import { useTranslation } from "react-i18next";

import { loadMessageWindowAround } from "@/hooks/domains/session/load-message-window";
import { timelineWindowMessages } from "@/lib/state/slices/session/timeline";
import { LaunchWarning } from "./launch-warning";
import { useTaskLaunchErrorContext } from "./task-launch-error-context";
import { useTaskStatusSummary } from "@/hooks/domains/task/use-task-status-summary";
import { TaskMarkdownFileLinkProvider } from "@/components/shared/task-markdown-file-link-provider";
import { statusSummaryTaskError } from "@/lib/task-status-summary";
import { LaunchQueueStatus } from "./launch-queue-status";
import { WipQueueStatus } from "./wip-queue-status";
import { WorkflowCompletionStatus } from "./workflow-completion-status";
import { useLateClarificationMessage } from "@/hooks/use-late-clarification-message";
import { JumpToLatestButton } from "./chat/jump-to-latest-button";
import { ConversationUsageDisplay } from "./chat/conversation-usage-display";
import {
  DOCKED_CHAT_COMPOSER_GAP_PX,
  getDockedChatInputAllocation,
} from "./chat/chat-input-area-docked-layout";

const EMPTY_WINDOW_MESSAGES: Message[] = [];
const CHAT_MESSAGE_LIST_SELECTOR = ".chat-message-list";

type DockedComposerLayout = {
  maxHeight: number;
  bottomReservation: number;
  topReservation: number;
};

type DockedResponseAlignment = OversizedResponseAlignment | null;

// Keep a full touch target and the panel borders above the keyboard.
function dockedTranscriptReservation(available: number) {
  return Math.min(80, Math.max(0, available - 48));
}

function transcriptReservation(layout: DockedComposerLayout | undefined) {
  return layout ? dockedTranscriptReservation : 80;
}

function shouldDockTaskComposer(isMobile: boolean, keyboardOpen: boolean): boolean {
  return isMobile && keyboardOpen;
}

function isLatestResponseVisible(panel: HTMLElement | null): boolean {
  const transcript = panel?.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
  const responses = transcript?.querySelectorAll<HTMLElement>(
    "[data-agent-message-body][data-message-id]",
  );
  const latestResponse = responses?.[responses.length - 1];
  if (!transcript || !latestResponse) return false;
  const transcriptBounds = transcript.getBoundingClientRect();
  const responseBounds = latestResponse.getBoundingClientRect();
  return (
    responseBounds.top >= transcriptBounds.top - 1 &&
    responseBounds.bottom <= transcriptBounds.bottom + 1
  );
}

function useDockedComposerLayout(
  panelRef: RefObject<HTMLDivElement | null>,
  enabled: boolean,
): DockedComposerLayout | undefined {
  const [layout, setLayout] = useState<DockedComposerLayout>();
  const topReservationRef = useRef(0);

  useLayoutEffect(() => {
    if (!enabled) {
      topReservationRef.current = 0;
      return;
    }
    const panel = panelRef.current;
    const viewport = window.visualViewport;
    if (!panel || !viewport) {
      topReservationRef.current = 0;
      return;
    }

    let active = true;
    const update = () => {
      const transcript = panel.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
      if (!active || !transcript) return;
      const visibleBottom = viewport.offsetTop + viewport.height;
      const baseTranscriptTop = transcript.getBoundingClientRect().top - topReservationRef.current;
      const allocation = getDockedChatInputAllocation(
        visibleBottom,
        baseTranscriptTop,
        viewport.offsetTop,
      );
      topReservationRef.current = allocation.topReservation;
      const bottomReservation = Math.max(
        0,
        Math.ceil(
          panel.getBoundingClientRect().bottom - visibleBottom + DOCKED_CHAT_COMPOSER_GAP_PX,
        ),
      );
      setLayout((current) =>
        current?.maxHeight === allocation.maxHeight &&
        current?.bottomReservation === bottomReservation &&
        current?.topReservation === allocation.topReservation
          ? current
          : {
              maxHeight: allocation.maxHeight,
              bottomReservation,
              topReservation: allocation.topReservation,
            },
      );
    };

    const observer = new ResizeObserver(update);
    observer.observe(panel);
    const transcript = panel.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
    if (transcript) observer.observe(transcript);
    const frame = requestAnimationFrame(update);
    viewport.addEventListener("resize", update);
    viewport.addEventListener("scroll", update);
    window.addEventListener("resize", update);

    return () => {
      active = false;
      cancelAnimationFrame(frame);
      observer.disconnect();
      viewport.removeEventListener("resize", update);
      viewport.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
    };
  }, [enabled, panelRef]);

  return enabled ? layout : undefined;
}

/** Returns a `clarificationKey` that increments each time a pending
 * clarification is resolved, letting the composer reset its input state for
 * the next clarification round. */
function useClarificationKey(agentMessageCount: number) {
  const lastCountRef = useRef(agentMessageCount);
  const [clarificationKey, setClarificationKey] = useState(0);
  useEffect(() => {
    lastCountRef.current = agentMessageCount;
  }, [agentMessageCount]);
  const handleClarificationResolved = useCallback(() => setClarificationKey((k) => k + 1), []);
  return { clarificationKey, handleClarificationResolved };
}

/** Identity for a transcript scroll target owned by a non-Dockview host. */
export type PendingMessageScrollTarget = {
  sessionId: string;
  messageId: string;
  token: number;
  hostPanelId: string;
  generation?: number;
};

function hasHostScrollTarget(params: {
  pendingScrollToMessageId?: string | null;
  pendingScrollTarget?: PendingMessageScrollTarget | null;
  panelId: string | null;
  dockviewTarget: TranscriptScrollTarget | null;
  sessionId: string | null;
}) {
  const { pendingScrollToMessageId, pendingScrollTarget, panelId, dockviewTarget, sessionId } =
    params;
  return Boolean(
    pendingScrollToMessageId ||
    pendingScrollTarget ||
    (panelId && dockviewTarget?.sessionId === sessionId && dockviewTarget.hostPanelId === panelId),
  );
}

export function cancelOlderTranscriptNavigation(params: {
  sessionId: string | null;
  panelId: string | null;
  dockviewTarget: TranscriptScrollTarget | null;
  clearDockviewTarget: (token: number) => void;
  pendingScrollTarget?: PendingMessageScrollTarget | null;
  pendingScrollToMessageId?: string | null;
  consumePendingMessage: (messageId: string) => void;
  cancelPendingMessage: () => void;
  cancelPendingScrollToStart: () => void;
  clearPendingScrollToStart: () => void;
}): void {
  const {
    sessionId,
    panelId,
    dockviewTarget,
    clearDockviewTarget,
    pendingScrollTarget,
    pendingScrollToMessageId,
    consumePendingMessage,
    cancelPendingMessage,
    cancelPendingScrollToStart,
    clearPendingScrollToStart,
  } = params;
  if (
    sessionId &&
    panelId &&
    dockviewTarget?.sessionId === sessionId &&
    dockviewTarget.hostPanelId === panelId
  ) {
    clearDockviewTarget(dockviewTarget.token);
  }

  let pendingMessageId = pendingScrollToMessageId ?? null;
  if (pendingScrollTarget) {
    pendingMessageId =
      pendingScrollTarget.sessionId === sessionId ? pendingScrollTarget.messageId : null;
  }
  if (pendingMessageId) {
    cancelPendingMessage();
    consumePendingMessage(pendingMessageId);
  }
  cancelPendingScrollToStart();
  clearPendingScrollToStart();
}
/** Reports whether a target has a dedicated DOM row in the transcript. */
export function isMessageRowRendered(items: readonly RenderItem[], messageId: string): boolean {
  return items.some((item) => item.type === "message" && item.message.id === messageId);
}

/** Scrolls a non-Dockview host target after the message row becomes rendered. */
type PendingMessageScrollOptions = {
  messageListRef: RefObject<MessageListHandle | null>;
  sessionId: string | null;
  messageId: string | null | undefined;
  target?: PendingMessageScrollTarget | null;
  onConsumed: ((messageId: string) => void) | undefined;
  readinessKey: string;
  isInitialMessagesLoading: boolean;
  isVisible?: boolean;
  settlementMode?: "identity" | "visibility";
};

type MessageTargetLifecycle = {
  hostSessionId: string | null;
  sessionId: string | null;
  messageId: string | null | undefined;
  target?: PendingMessageScrollTarget | null;
  isVisible: boolean;
  generation: number;
};

type AroundWindowRequestOptions = {
  sessionId: string;
  messageId: string;
  targetKey: string;
  store: StoreApi<AppState>;
  requestKeysRef: MutableRefObject<Set<string>>;
  mountedRef: MutableRefObject<boolean>;
  isCurrentTarget: () => boolean;
  setLoading: (loading: boolean) => void;
  onMerged: () => void;
  onCancelled: () => void;
};

function requestMessageWindowAround({
  sessionId,
  messageId,
  targetKey,
  store,
  requestKeysRef,
  mountedRef,
  isCurrentTarget,
  setLoading,
  onMerged,
  onCancelled,
}: AroundWindowRequestOptions) {
  requestKeysRef.current.add(targetKey);
  setLoading(true);
  void loadMessageWindowAround(sessionId, messageId, isCurrentTarget, store)
    .then((result) => {
      if (!isCurrentTarget()) return;
      if (result.kind === "merged") onMerged();
      else if (result.kind === "deleted-target") onCancelled();
    })
    .catch(() => {
      if (isCurrentTarget()) onCancelled();
    })
    .finally(() => {
      requestKeysRef.current.delete(targetKey);
      if (mountedRef.current) setLoading(requestKeysRef.current.size > 0);
    });
}

type TargetReassertionOptions = {
  targetKey: string;
  timerRef: MutableRefObject<number | null>;
  attemptedRef: MutableRefObject<Set<string>>;
  completedAroundRef: MutableRefObject<Set<string>>;
  isCurrentTarget: () => boolean;
  scroll: () => void;
  consume: () => void;
};

function scheduleTargetReassertion({
  targetKey,
  timerRef,
  attemptedRef,
  completedAroundRef,
  isCurrentTarget,
  scroll,
  consume,
}: TargetReassertionOptions) {
  if (timerRef.current !== null || attemptedRef.current.has(targetKey) || !isCurrentTarget()) {
    return;
  }
  timerRef.current = window.setTimeout(() => {
    timerRef.current = null;
    if (!isCurrentTarget()) return;
    attemptedRef.current.add(targetKey);
    scroll();
    completedAroundRef.current.delete(targetKey);
    consume();
  }, 250);
}

function cancelTargetReassertion(timerRef: MutableRefObject<number | null>) {
  if (timerRef.current === null) return;
  window.clearTimeout(timerRef.current);
  timerRef.current = null;
}

type PendingMessageScrollEffectOptions = {
  messageListRef: RefObject<MessageListHandle | null>;
  target: PendingMessageScrollTarget | null | undefined;
  onConsumed: ((messageId: string) => void) | undefined;
  readinessKey: string;
  isInitialMessagesLoading: boolean;
  isVisible: boolean;
  hostSessionId: string | null;
  effectiveSessionId: string | null;
  effectiveMessageId: string | null | undefined;
  effectiveTargetKey: string | null;
  targetBelongsToHost: boolean;
  settlementMode: "identity" | "visibility";
  generation: number;
  store: StoreApi<AppState>;
  refs: {
    requestKeys: MutableRefObject<Set<string>>;
    completedAround: MutableRefObject<Set<string>>;
    targetIdentity: MutableRefObject<string | null>;
    cancelledTargetKey: MutableRefObject<string | null>;
    scrollSucceededTarget: MutableRefObject<string | null>;
    reassertionTimer: MutableRefObject<number | null>;
    reassertionAttempted: MutableRefObject<Set<string>>;
    mounted: MutableRefObject<boolean>;
    lifecycle: MutableRefObject<MessageTargetLifecycle>;
  };
  setIsLoading: (loading: boolean) => void;
};
type PendingMessageTargetAttemptOptions = {
  messageListRef: RefObject<MessageListHandle | null>;
  sessionId: string;
  messageId: string;
  targetKey: string;
  isInitialMessagesLoading: boolean;
  store: StoreApi<AppState>;
  refs: PendingMessageScrollEffectOptions["refs"];
  setIsLoading: (loading: boolean) => void;
  isCurrentTarget: () => boolean;
  settlementGuard: () => boolean;
  consume: () => void;
};

function attemptPendingMessageScroll({
  messageListRef,
  sessionId,
  messageId,
  targetKey,
  isInitialMessagesLoading,
  store,
  refs,
  setIsLoading,
  isCurrentTarget,
  settlementGuard,
  consume,
}: PendingMessageTargetAttemptOptions) {
  if (!isCurrentTarget()) return;
  if (
    refs.completedAround.current.has(targetKey) &&
    (refs.reassertionTimer.current !== null || refs.reassertionAttempted.current.has(targetKey))
  ) {
    return;
  }
  const scheduleReassertion = () =>
    scheduleTargetReassertion({
      targetKey,
      timerRef: refs.reassertionTimer,
      attemptedRef: refs.reassertionAttempted,
      completedAroundRef: refs.completedAround,
      isCurrentTarget,
      scroll: () => {
        messageListRef.current?.scrollToMessage(messageId, {
          align: "start",
          behavior: "auto",
        });
      },
      consume,
    });
  if (
    messageListRef.current?.scrollToMessage(messageId, {
      align: "start",
      behavior: "auto",
    })
  ) {
    refs.scrollSucceededTarget.current = targetKey;
    if (refs.completedAround.current.has(targetKey)) scheduleReassertion();
    else if (!refs.requestKeys.current.has(targetKey)) consume();
    return;
  }
  if (isInitialMessagesLoading) return;
  const loaded = timelineWindowMessages(store.getState().messages, sessionId)?.some(
    (message) => message.id === messageId,
  );
  if (
    loaded ||
    refs.requestKeys.current.has(targetKey) ||
    refs.completedAround.current.has(targetKey)
  ) {
    return;
  }
  requestMessageWindowAround({
    sessionId,
    messageId,
    targetKey,
    store,
    requestKeysRef: refs.requestKeys,
    mountedRef: refs.mounted,
    isCurrentTarget: settlementGuard,
    setLoading: setIsLoading,
    onMerged: () => {
      refs.completedAround.current.add(targetKey);
      if (refs.scrollSucceededTarget.current === targetKey) scheduleReassertion();
    },
    onCancelled: consume,
  });
}

function usePendingMessageScrollEffect(options: PendingMessageScrollEffectOptions) {
  const {
    messageListRef,
    target,
    onConsumed,
    readinessKey,
    isInitialMessagesLoading,
    isVisible,
    hostSessionId,
    effectiveSessionId,
    effectiveMessageId,
    effectiveTargetKey,
    targetBelongsToHost,
    settlementMode,
    generation,
    store,
    refs,
    setIsLoading,
  } = options;
  useEffect(() => {
    const cancelReassertion = () => cancelTargetReassertion(refs.reassertionTimer);
    if (!targetBelongsToHost) {
      refs.targetIdentity.current = null;
      refs.completedAround.current.clear();
      cancelReassertion();
      setIsLoading(false);
      if (target) onConsumed?.(target.messageId);
      return;
    }
    if (!effectiveSessionId || !effectiveMessageId || !effectiveTargetKey) {
      refs.targetIdentity.current = null;
      refs.cancelledTargetKey.current = null;
      refs.completedAround.current.clear();
      cancelReassertion();
      setIsLoading(false);
      return;
    }
    if (refs.cancelledTargetKey.current === effectiveTargetKey) return;
    if (refs.cancelledTargetKey.current !== effectiveTargetKey) {
      refs.cancelledTargetKey.current = null;
    }
    if (refs.targetIdentity.current !== effectiveTargetKey) {
      refs.targetIdentity.current = effectiveTargetKey;
      refs.scrollSucceededTarget.current = null;
      refs.completedAround.current.clear();
      cancelReassertion();
    }
    if (!isVisible) {
      cancelReassertion();
      if (settlementMode === "visibility") refs.completedAround.current.delete(effectiveTargetKey);
      return;
    }
    const isSameTarget = () =>
      refs.mounted.current &&
      refs.targetIdentity.current === effectiveTargetKey &&
      refs.lifecycle.current.hostSessionId === hostSessionId &&
      refs.lifecycle.current.sessionId === effectiveSessionId &&
      refs.lifecycle.current.messageId === effectiveMessageId &&
      refs.lifecycle.current.generation === generation &&
      refs.lifecycle.current.target?.token === target?.token;
    const isCurrentTarget = () => isSameTarget() && refs.lifecycle.current.isVisible;
    const consume = () => onConsumed?.(effectiveMessageId);
    const frame = requestAnimationFrame(() => {
      attemptPendingMessageScroll({
        messageListRef,
        sessionId: effectiveSessionId,
        messageId: effectiveMessageId,
        targetKey: effectiveTargetKey,
        isInitialMessagesLoading,
        store,
        refs,
        setIsLoading,
        isCurrentTarget,
        settlementGuard: settlementMode === "identity" ? isSameTarget : isCurrentTarget,
        consume,
      });
    });
    return () => cancelAnimationFrame(frame);
  }, [
    effectiveMessageId,
    effectiveSessionId,
    effectiveTargetKey,
    isInitialMessagesLoading,
    isVisible,
    messageListRef,
    onConsumed,
    readinessKey,
    refs,
    setIsLoading,
    store,
    target,
    targetBelongsToHost,
    generation,
    settlementMode,
  ]);
}

function scrollTargetKey(
  sessionId: string | null,
  messageId: string | null | undefined,
  target: PendingMessageScrollTarget | null | undefined,
): string | null {
  if (!sessionId || !messageId) return null;
  return `${sessionId}\u0000${messageId}\u0000${target?.token ?? 0}\u0000${target?.hostPanelId ?? "pending"}`;
}

function targetBelongsToSessionHost(
  target: PendingMessageScrollTarget | null | undefined,
  sessionId: string | null,
  generation: number,
): boolean {
  return (
    !target ||
    (target.sessionId === sessionId &&
      (target.generation === undefined || target.generation === generation))
  );
}

export function usePendingMessageScroll({
  messageListRef,
  sessionId,
  messageId,
  target,
  onConsumed,
  readinessKey,
  isInitialMessagesLoading,
  isVisible = true,
  settlementMode = "visibility",
}: PendingMessageScrollOptions) {
  const store = useAppStoreApi();
  const [isLoading, setIsLoading] = useState(false);
  const refs = useMemo(
    () => ({
      requestKeys: { current: new Set<string>() },
      completedAround: { current: new Set<string>() },
      targetIdentity: { current: null as string | null },
      cancelledTargetKey: { current: null as string | null },
      scrollSucceededTarget: { current: null as string | null },
      reassertionTimer: { current: null as number | null },
      reassertionAttempted: { current: new Set<string>() },
      mounted: { current: true },
      lifecycle: {
        current: {
          hostSessionId: sessionId,
          sessionId,
          messageId,
          target,
          isVisible,
          generation: 0,
        },
      },
    }),
    [],
  );
  const generation = sessionId
    ? (store.getState().messagePrompts?.generationBySession?.[sessionId] ?? 0)
    : 0;
  const effectiveSessionId = target?.sessionId ?? sessionId;
  const effectiveMessageId = target?.messageId ?? messageId;
  const effectiveTargetKey = scrollTargetKey(effectiveSessionId, effectiveMessageId, target);
  refs.lifecycle.current = {
    hostSessionId: sessionId,
    sessionId: effectiveSessionId,
    messageId: effectiveMessageId,
    target,
    isVisible,
    generation,
  };
  useEffect(() => {
    refs.mounted.current = true;
    return () => {
      refs.mounted.current = false;
      cancelTargetReassertion(refs.reassertionTimer);
    };
  }, [refs]);
  usePendingMessageScrollEffect({
    messageListRef,
    target,
    onConsumed,
    readinessKey,
    isInitialMessagesLoading,
    isVisible,
    hostSessionId: sessionId,
    effectiveSessionId,
    effectiveMessageId,
    effectiveTargetKey,
    targetBelongsToHost: targetBelongsToSessionHost(target, sessionId, generation),
    generation,
    settlementMode,
    store,
    refs,
    setIsLoading,
  });
  const cancel = useCallback(() => {
    if (effectiveTargetKey) refs.cancelledTargetKey.current = effectiveTargetKey;
    refs.targetIdentity.current = null;
    refs.lifecycle.current = { ...refs.lifecycle.current, messageId: null, target: null };
    refs.completedAround.current.clear();
    cancelTargetReassertion(refs.reassertionTimer);
    setIsLoading(false);
  }, [effectiveTargetKey, refs]);
  return { isLoading, cancel };
}

const SCROLL_TO_START_RETRY_DELAY_MS = 50;
const MAX_SCROLL_TO_START_ATTEMPTS = 120;

type PendingScrollToStartOptions = {
  messageListRef: RefObject<MessageListHandle | null>;
  firstMessageId: string | null;
  hasMore: boolean;
  pending: boolean;
  requestKey: number;
  onComplete: (didScroll: boolean) => void;
};

/** Keeps a scroll-to-start request alive until the final page's row is mounted. */
export function usePendingScrollToStart({
  messageListRef,
  firstMessageId,
  hasMore,
  pending,
  requestKey,
  onComplete,
}: PendingScrollToStartOptions) {
  const cancelRef = useRef<(() => void) | null>(null);
  const cancel = useCallback(() => cancelRef.current?.(), []);
  useEffect(() => {
    if (!pending || hasMore) return;
    if (!firstMessageId) {
      onComplete(false);
      return;
    }

    let cancelled = false;
    let frameId: number | null = null;
    let timeoutId: number | null = null;
    let attempts = 0;
    const stop = () => {
      cancelled = true;
      if (frameId !== null) cancelAnimationFrame(frameId);
      if (timeoutId !== null) window.clearTimeout(timeoutId);
      frameId = null;
      timeoutId = null;
    };
    cancelRef.current = stop;
    const finish = (didScroll: boolean) => {
      stop();
      if (cancelRef.current === stop) cancelRef.current = null;
      onComplete(didScroll);
    };
    const attempt = () => {
      frameId = null;
      timeoutId = null;
      if (cancelled) return;
      attempts += 1;
      const didScroll = Boolean(
        messageListRef.current?.scrollToMessage(firstMessageId, { align: "start" }),
      );
      if (didScroll || attempts >= MAX_SCROLL_TO_START_ATTEMPTS) {
        finish(didScroll);
        return;
      }
      timeoutId = window.setTimeout(() => {
        timeoutId = null;
        attempt();
      }, SCROLL_TO_START_RETRY_DELAY_MS);
    };

    frameId = requestAnimationFrame(attempt);
    return () => {
      stop();
      if (cancelRef.current === stop) cancelRef.current = null;
    };
  }, [firstMessageId, hasMore, messageListRef, onComplete, pending, requestKey]);
  return cancel;
}

/** Computes the render-item key the unread "New" divider should appear
 * immediately before. Read tracking acknowledges the newest loaded message,
 * including rows the transcript hides; the resulting divider anchor is mapped
 * onto the rendered items before placement. */
function useUnreadDividerBeforeItemKey(
  sessionId: string | null,
  isVisible: boolean,
  messages: Message[],
  groupedItems: RenderItem[],
  isInitialMessagesLoading: boolean,
) {
  const latestMessageId = useMemo(() => {
    const last = groupedItems.at(-1);
    return last?.type === "turn_group" && last.projected
      ? last.projected.last_id
      : newestAcknowledgeableMessageId(messages);
  }, [messages, groupedItems]);
  const dividerAnchor = useSessionReadTracking(
    sessionId,
    isVisible,
    latestMessageId,
    isInitialMessagesLoading,
  );
  return useMemo(
    () =>
      findUnreadDividerItemId(
        groupedItems,
        dividerCursorForRenderedItems(messages, groupedItems, dividerAnchor),
      ),
    [messages, groupedItems, dividerAnchor],
  );
}

function canJumpToStart(enabled: boolean, first: string | null, hidden: boolean, initial?: string) {
  return enabled && (Boolean(first && hidden) || Boolean(initial && initial !== first));
}

/** Floating session-search overlay over the transcript: the search bar plus
 * its hits list, with next/prev cycling through hits. Renders nothing while
 * the search is closed. */
function SessionSearchOverlay({
  search,
  agentLabel,
  agentName,
}: {
  search: ReturnType<typeof useSessionSearch>;
  agentLabel: string | null;
  agentName: string | null;
}) {
  const currentIdx = search.activeHitId
    ? search.hits.findIndex((h) => h.id === search.activeHitId)
    : -1;
  const total = search.hits.length;
  const handleNext = useCallback(() => {
    if (!total) return;
    const next = search.hits[(Math.max(currentIdx, -1) + 1) % total];
    if (next) search.setActiveHit(next.id);
  }, [search, currentIdx, total]);
  const handlePrev = useCallback(() => {
    if (!total) return;
    const prevIdx = (Math.max(currentIdx, 0) - 1 + total) % total;
    const prev = search.hits[prevIdx];
    if (prev) search.setActiveHit(prev.id);
  }, [search, currentIdx, total]);
  if (!search.isOpen) return null;
  return (
    <div className="absolute top-2 right-2 z-20 flex flex-col items-end gap-1">
      <PanelSearchBar
        className="static"
        value={search.query}
        onChange={search.setQuery}
        onNext={handleNext}
        onPrev={handlePrev}
        onClose={search.close}
        matchInfo={{ current: currentIdx >= 0 ? currentIdx + 1 : 0, total }}
        isLoading={search.isSearching}
        // Session search already debounces in useDebouncedSearch; skip the
        // bar's debounce so we don't stack 150ms + 180ms per keystroke.
        debounceMs={0}
      />
      <SessionSearchHits
        hits={search.hits}
        query={search.query}
        activeHitId={search.activeHitId}
        onSelect={search.setActiveHit}
        isSearching={search.isSearching}
        agentLabel={agentLabel}
        agentName={agentName}
      />
    </div>
  );
}

/** Returns the AgentProfileOption for the session's profile, or null. Uses
 * primitive profile id to avoid getSnapshot-cache errors from returning
 * fresh objects on every selector call. */
function useSessionAgentProfile(sessionId: string | null | undefined) {
  const profileId = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId]?.agent_profile_id ?? null) : null,
  );
  return useAppStore((state) =>
    profileId
      ? (state.agentProfiles.items.find((p: { id: string }) => p.id === profileId) ?? null)
      : null,
  );
}

/** Resolves the agent profile name + registry slug for the given session.
 * Label is "Profile Name" from the "Agent • Profile Name" store label; slug
 * feeds <AgentLogo> which fetches the logo by agent type. */
function useSessionAgentIdentity(sessionId: string | null | undefined): {
  label: string | null;
  name: string | null;
} {
  const profile = useSessionAgentProfile(sessionId);
  // Chat content identifies a named session independently from navigation titles.
  const sessionName = useAppStore((state) =>
    sessionId ? (state.taskSessions.items[sessionId]?.name ?? null) : null,
  );
  return useMemo(() => {
    if (!profile) return { label: sessionName, name: null };
    const parts = profile.label.split(" \u2022 ");
    const label = sessionName || parts[1] || parts[0] || profile.label;
    return { label, name: profile.agent_name ?? null };
  }, [profile, sessionName]);
}

type TaskChatPanelProps = {
  onSend?: (payload: ChatSubmitPayload) => ChatSubmitResult;
  sessionId?: string | null;
  taskId?: string | null;
  workspaceId?: string | null;
  /**
   * Task this panel belongs to, independent of whether it has a session yet.
   * Only the status row uses it, so a task with no session still shows its
   * dependency and autopilot chips. `taskId` above stays session-gated because
   * it also drives plan mode, the composer, and read tracking.
   */
  statusTaskId?: string | null;
  onOpenFile?: (path: string, repo?: string) => void;
  onOpenHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  showRequestChangesTooltip?: boolean;
  onRequestChangesTooltipDismiss?: () => void;
  /** Callback to open a file at a specific line (for comment clicks) */
  onOpenFileAtLine?: (filePath: string, repositoryName?: string) => void;
  /** Hide the sessions dropdown (session tabs in dockview replace it) */
  hideSessionsDropdown?: boolean;
  /** Mobile layout renders the task queue above its session picker. */
  hideLaunchQueueStatus?: boolean;
  /** Mobile layout renders the WIP queue above its session picker. */
  hideWipQueueStatus?: boolean;
  /**
   * Embedded multi-panel hosts do not own the global workbench or shortcuts.
   * They keep the conversation and composer, but suppress those side effects.
   */
  embedded?: boolean;
  /**
   * Whether this panel is the one actually on screen — gates the
   * Slack-style unread-divider read tracking (see
   * chat/use-session-read-tracking.ts). Dockview-hosted callers must pass
   * real tab-activation state (see hooks/use-panel-active.ts); other hosts
   * (mobile, quick chat, kanban preview) default to true since mounting
   * already implies visibility for them.
   */
  isVisible?: boolean;
  /** Whether this panel may own rich session detail reads and subscriptions. */
  detailActive?: boolean;
  panelId?: string | null;
  /** Legacy message-only target for non-Dockview hosts. */
  pendingScrollToMessageId?: string | null;
  /** Identity-bearing target for mobile/non-Dockview prompt navigation. */
  pendingScrollTarget?: PendingMessageScrollTarget | null;
  /** Called after a non-Dockview scroll target reaches a rendered row. */
  onPendingScrollConsumed?: (messageId: string) => void;
};

type ScrollTargetConsumptionParams = {
  resolvedSessionId: string | null;
  isVisible: boolean;
  panelId: string | null;
  messageListRef: RefObject<MessageListHandle | null>;
  /** Whether the target row is present in the current message snapshot. */
  targetRendered?: boolean;
  isInitialMessagesLoading: boolean;
  /** Rendered-transcript revision: retry a retained target when a row mounts
   * after the initial load or when older pages are prepended. */
  renderedMessageCount: number;
  /** The hidden message whose owning row the loaded window now resolves. */
  locatedMessageId?: string;
};

function shouldDeferTargetWindowLoad(
  messages: readonly { id: string }[],
  targetMessageId: string,
  isInitialMessagesLoading: boolean,
  targetRendered: boolean,
) {
  if (isInitialMessagesLoading) return true;
  return messages.some((message) => message.id === targetMessageId) && targetRendered;
}

const pendingDockviewOwnerCleanups = new Map<string, number>();

function cancelDockviewOwnerCleanup(ownerKey: string) {
  const timer = pendingDockviewOwnerCleanups.get(ownerKey);
  if (timer === undefined) return;
  window.clearTimeout(timer);
  pendingDockviewOwnerCleanups.delete(ownerKey);
}

function scheduleDockviewOwnerCleanup(
  ownerKey: string,
  targetToken: number,
  clearScrollTarget: (token: number) => void,
) {
  cancelDockviewOwnerCleanup(ownerKey);
  const timer = window.setTimeout(() => {
    if (pendingDockviewOwnerCleanups.get(ownerKey) !== timer) return;
    pendingDockviewOwnerCleanups.delete(ownerKey);
    clearScrollTarget(targetToken);
  }, 0);
  pendingDockviewOwnerCleanups.set(ownerKey, timer);
}

type DockviewOwnerLifecycleOptions = {
  resolvedSessionId: string | null;
  panelId: string | null;
  scrollTarget: TranscriptScrollTarget | null;
  clearScrollTarget: (token: number) => void;
  clearScrollTargetForOwner: (sessionId: string, panelId: string) => void;
  cancelReassertion: () => void;
};

function useDockviewOwnerLifecycle({
  resolvedSessionId,
  panelId,
  scrollTarget,
  clearScrollTarget,
  clearScrollTargetForOwner,
  cancelReassertion,
}: DockviewOwnerLifecycleOptions) {
  const previousOwnerRef = useRef<{ sessionId: string; panelId: string } | null>(null);
  const ownerTargetRef = useRef<TranscriptScrollTarget | null>(null);
  ownerTargetRef.current =
    panelId && scrollTarget?.sessionId === resolvedSessionId && scrollTarget.hostPanelId === panelId
      ? scrollTarget
      : null;
  const ownerKey = ownerTargetRef.current
    ? `${ownerTargetRef.current.sessionId}\u0000${ownerTargetRef.current.hostPanelId}\u0000${ownerTargetRef.current.token}`
    : null;

  useEffect(() => {
    if (!panelId) return;
    const previousOwner = previousOwnerRef.current;
    previousOwnerRef.current = resolvedSessionId ? { sessionId: resolvedSessionId, panelId } : null;
    if (
      previousOwner &&
      (previousOwner.sessionId !== resolvedSessionId || previousOwner.panelId !== panelId)
    ) {
      clearScrollTargetForOwner(previousOwner.sessionId, previousOwner.panelId);
      cancelReassertion();
    }
  }, [cancelReassertion, clearScrollTargetForOwner, panelId, resolvedSessionId]);

  useEffect(() => {
    if (ownerKey) cancelDockviewOwnerCleanup(ownerKey);
  }, [ownerKey]);

  useEffect(() => {
    if (!panelId) return;
    return () => {
      cancelReassertion();
      const target = ownerTargetRef.current;
      if (!target || target.sessionId !== resolvedSessionId || target.hostPanelId !== panelId)
        return;
      const cleanupKey = `${target.sessionId}\u0000${target.hostPanelId}\u0000${target.token}`;
      scheduleDockviewOwnerCleanup(cleanupKey, target.token, clearScrollTarget);
    };
  }, [cancelReassertion, clearScrollTarget, panelId, resolvedSessionId]);
}

type DockviewTargetRefs = {
  activeTargetKey: MutableRefObject<string | null>;
  reassertionAttempted: MutableRefObject<Set<string>>;
  requestKeys: MutableRefObject<Set<string>>;
  completedAround: MutableRefObject<Set<string>>;
  scrollSucceededTarget: MutableRefObject<string | null>;
  reassertionTimer: MutableRefObject<number | null>;
  mounted: MutableRefObject<boolean>;
  lifecycle: MutableRefObject<{
    resolvedSessionId: string | null;
    isVisible: boolean;
    panelId: string | null;
  }>;
};

type DockviewTargetAttemptOptions = {
  target: TranscriptScrollTarget;
  targetKey: string;
  messageListRef: RefObject<MessageListHandle | null>;
  isInitialMessagesLoading: boolean;
  targetRendered: boolean;
  appStore: StoreApi<AppState>;
  refs: DockviewTargetRefs;
  setJumpLoading: (loading: boolean) => void;
  clearScrollTarget: (token: number) => void;
  isCurrentTarget: () => boolean;
};

function attemptDockviewScrollTarget(options: DockviewTargetAttemptOptions) {
  const {
    target,
    targetKey,
    messageListRef,
    isInitialMessagesLoading,
    targetRendered,
    appStore,
    refs,
    setJumpLoading,
    clearScrollTarget,
    isCurrentTarget,
  } = options;
  if (
    refs.completedAround.current.has(targetKey) &&
    (refs.reassertionTimer.current !== null || refs.reassertionAttempted.current.has(targetKey))
  ) {
    return;
  }
  if (!isCurrentTarget()) return;
  const didScroll = messageListRef.current?.scrollToMessage(target.messageId, {
    align: "start",
  });
  const consume = () => clearScrollTarget(target.token);
  const scheduleReassertion = () =>
    scheduleTargetReassertion({
      targetKey,
      timerRef: refs.reassertionTimer,
      attemptedRef: refs.reassertionAttempted,
      completedAroundRef: refs.completedAround,
      isCurrentTarget,
      scroll: () => {
        messageListRef.current?.scrollToMessage(target.messageId, {
          align: "start",
          behavior: "auto",
        });
      },
      consume,
    });
  if (didScroll) {
    refs.scrollSucceededTarget.current = targetKey;
    if (refs.completedAround.current.has(targetKey)) scheduleReassertion();
    else if (!refs.requestKeys.current.has(targetKey)) consume();
    return;
  }
  const sessionMessages =
    timelineWindowMessages(appStore.getState().messages, target.sessionId) ?? [];
  if (
    shouldDeferTargetWindowLoad(
      sessionMessages,
      target.messageId,
      isInitialMessagesLoading,
      targetRendered,
    ) ||
    refs.requestKeys.current.has(targetKey) ||
    refs.completedAround.current.has(targetKey)
  ) {
    return;
  }
  requestMessageWindowAround({
    sessionId: target.sessionId,
    messageId: target.messageId,
    targetKey,
    store: appStore,
    requestKeysRef: refs.requestKeys,
    mountedRef: refs.mounted,
    isCurrentTarget,
    setLoading: setJumpLoading,
    onMerged: () => {
      refs.completedAround.current.add(targetKey);
      if (refs.scrollSucceededTarget.current === targetKey) scheduleReassertion();
    },
    onCancelled: consume,
  });
}

type DockviewTargetEffectOptions = ScrollTargetConsumptionParams & {
  scrollTarget: TranscriptScrollTarget | null;
  appStore: StoreApi<AppState>;
  refs: DockviewTargetRefs;
  setJumpLoading: (loading: boolean) => void;
  clearScrollTarget: (token: number) => void;
  cancelReassertion: () => void;
};

function useDockviewTargetEffect(options: DockviewTargetEffectOptions) {
  const {
    resolvedSessionId,
    isVisible,
    panelId,
    messageListRef,
    targetRendered = false,
    isInitialMessagesLoading,
    renderedMessageCount,
    locatedMessageId,
    scrollTarget,
    appStore,
    refs,
    setJumpLoading,
    clearScrollTarget,
    cancelReassertion,
  } = options;
  useEffect(() => {
    if (
      !isVisible ||
      !scrollTarget ||
      !panelId ||
      scrollTarget.sessionId !== resolvedSessionId ||
      scrollTarget.hostPanelId !== panelId
    ) {
      return;
    }
    const targetKey = `${scrollTarget.sessionId}\u0000${scrollTarget.hostPanelId}\u0000${scrollTarget.token}`;
    if (refs.activeTargetKey.current !== targetKey) {
      refs.activeTargetKey.current = targetKey;
      refs.reassertionAttempted.current.delete(targetKey);
      refs.scrollSucceededTarget.current = null;
      cancelReassertion();
    }
    const isCurrentTarget = () => {
      const latest = useDockviewStore.getState().scrollTarget;
      return (
        refs.mounted.current &&
        refs.lifecycle.current.isVisible &&
        refs.lifecycle.current.resolvedSessionId === scrollTarget.sessionId &&
        refs.lifecycle.current.panelId === scrollTarget.hostPanelId &&
        latest?.token === scrollTarget.token &&
        latest.sessionId === scrollTarget.sessionId &&
        latest.hostPanelId === scrollTarget.hostPanelId
      );
    };
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => {
        attemptDockviewScrollTarget({
          target: scrollTarget,
          targetKey,
          messageListRef,
          isInitialMessagesLoading,
          targetRendered,
          appStore,
          refs,
          setJumpLoading,
          clearScrollTarget,
          isCurrentTarget,
        });
      });
    });
    return () => cancelAnimationFrame(frame);
  }, [
    appStore,
    cancelReassertion,
    clearScrollTarget,
    isInitialMessagesLoading,
    isVisible,
    messageListRef,
    panelId,
    refs,
    renderedMessageCount,
    locatedMessageId,
    resolvedSessionId,
    scrollTarget,
    setJumpLoading,
    targetRendered,
  ]);
}

/**
 * Consumes Dockview transcript scroll targets. Around-window targets stay owned
 * through their first rendered placement and one delayed reassertion.
 */
export function useScrollTargetConsumption({
  resolvedSessionId,
  isVisible,
  panelId,
  messageListRef,
  isInitialMessagesLoading,
  targetRendered = false,
  renderedMessageCount,
  locatedMessageId,
}: ScrollTargetConsumptionParams) {
  const scrollTarget = useDockviewStore((state) => state.scrollTarget);
  const clearScrollTarget = useDockviewStore((state) => state.clearScrollTarget);
  const clearScrollTargetForOwner = useDockviewStore((state) => state.clearScrollTargetForOwner);
  const appStore = useAppStoreApi();
  const [jumpLoading, setJumpLoading] = useState(false);
  const refs = useMemo<DockviewTargetRefs>(
    () => ({
      activeTargetKey: { current: null },
      reassertionAttempted: { current: new Set<string>() },
      requestKeys: { current: new Set<string>() },
      completedAround: { current: new Set<string>() },
      scrollSucceededTarget: { current: null },
      reassertionTimer: { current: null },
      mounted: { current: true },
      lifecycle: { current: { resolvedSessionId, isVisible, panelId } },
    }),
    [],
  );
  refs.lifecycle.current = { resolvedSessionId, isVisible, panelId };
  const cancelReassertion = useCallback(
    () => cancelTargetReassertion(refs.reassertionTimer),
    [refs],
  );
  useEffect(() => {
    refs.mounted.current = true;
    return () => {
      refs.mounted.current = false;
      cancelReassertion();
    };
  }, [cancelReassertion, refs]);
  useDockviewOwnerLifecycle({
    resolvedSessionId,
    panelId,
    scrollTarget,
    clearScrollTarget,
    clearScrollTargetForOwner,
    cancelReassertion,
  });
  useEffect(() => {
    if (isVisible) return;
    cancelReassertion();
    if (
      scrollTarget &&
      panelId &&
      scrollTarget.sessionId === resolvedSessionId &&
      scrollTarget.hostPanelId === panelId
    ) {
      const targetKey = `${scrollTarget.sessionId}\u0000${scrollTarget.hostPanelId}\u0000${scrollTarget.token}`;
      refs.completedAround.current.delete(targetKey);
      if (refs.scrollSucceededTarget.current === targetKey) clearScrollTarget(scrollTarget.token);
    }
  }, [
    cancelReassertion,
    clearScrollTarget,
    isVisible,
    panelId,
    refs,
    resolvedSessionId,
    scrollTarget,
  ]);
  useDockviewTargetEffect({
    resolvedSessionId,
    isVisible,
    panelId,
    messageListRef,
    targetRendered,
    isInitialMessagesLoading,
    renderedMessageCount,
    locatedMessageId,
    scrollTarget,
    appStore,
    refs,
    setJumpLoading,
    clearScrollTarget,
    cancelReassertion,
  });
  return jumpLoading;
}

function usePanelLaunchStatusSummary(statusTaskId: string | null, taskIdHint: string | null) {
  const launchErrorContext = useTaskLaunchErrorContext();
  const summaryTaskId = statusTaskId ?? taskIdHint ?? launchErrorContext?.taskId ?? null;
  const launchStatusSummary = useTaskStatusSummary(
    summaryTaskId,
    launchErrorContext?.taskId === summaryTaskId ? launchErrorContext.statusSummary : undefined,
  );
  return { summaryTaskId, launchStatusSummary };
}

type PanelClarificationSectionProps = {
  isArchived: boolean;
  taskId: string | null;
  sessionId: string | null;
  currentTurnId: string | null | undefined;
  allMessages: readonly Message[];
  pendingClarification: Message | null | undefined;
  pendingClarificationGroup: readonly Message[] | null | undefined;
  agentDisconnected: boolean;
  onResolved: () => void;
  panelRef: RefObject<HTMLDivElement | null>;
  reservedSiblingRefs: readonly RefObject<HTMLElement | null>[];
  reservedHeightPx: ReturnType<typeof transcriptReservation>;
};

function PanelClarificationSection({
  isArchived,
  taskId,
  sessionId,
  currentTurnId,
  allMessages,
  pendingClarification,
  pendingClarificationGroup,
  agentDisconnected,
  onResolved,
  panelRef,
  reservedSiblingRefs,
  reservedHeightPx,
}: PanelClarificationSectionProps) {
  const { group: startedGroup, superseded: showingRetained } = useStartedClarificationGroup(
    allMessages,
    taskId,
    sessionId,
    currentTurnId,
    Boolean(pendingClarification),
  );
  const messages = startedGroup.length > 0 ? startedGroup : pendingClarificationGroup;
  const lateAnswer = useLateClarificationMessage(messages?.[0]);

  if (isArchived) return null;

  return (
    <ClarificationPanelSection
      pending={Boolean(pendingClarification) || startedGroup.length > 0}
      messages={messages}
      key={`${taskId ?? ""}::${sessionId ?? ""}::${(messages?.[0]?.metadata as { pending_id?: string } | undefined)?.pending_id ?? ""}`}
      agentDisconnected={showingRetained || agentDisconnected}
      onResolved={onResolved}
      onLateAnswer={lateAnswer.send}
      lateAnswerState={lateAnswer.state}
      mode={showingRetained ? "late" : "active"}
      retainLateDraft={showingRetained}
      retainedInPanel={showingRetained}
      waitingQuestion={showingRetained && Boolean(pendingClarification)}
      shortcutScopeRef={panelRef}
      initialMaxHeightVh={50}
      allocationRef={panelRef}
      anchorRef={panelRef}
      reservedSiblingRefs={reservedSiblingRefs}
      reservedHeightPx={reservedHeightPx}
    />
  );
}

export const TaskChatPanel = memo(function TaskChatPanel(props: TaskChatPanelProps) {
  const sessionlessContent = useContext(SessionlessChatContentContext);
  const taskId = props.statusTaskId ?? props.taskId ?? sessionlessContent?.taskId;
  if (sessionlessContent && !props.sessionId && sessionlessContent.taskId === taskId) {
    return (
      <PanelRoot data-testid="session-chat">
        <PanelBody className="flex" padding={false}>
          {sessionlessContent.content}
        </PanelBody>
      </PanelRoot>
    );
  }
  return <SessionChatPanel {...props} />;
});

// eslint-disable-next-line complexity, max-lines-per-function -- composes many sub-panels; each concern already factored into its own hook
function SessionChatPanel({
  onSend,
  sessionId = null,
  taskId: taskIdHint = null,
  statusTaskId = null,
  onOpenFile,
  onOpenHistoricalDiff,
  showRequestChangesTooltip = false,
  onRequestChangesTooltipDismiss,
  onOpenFileAtLine,
  hideSessionsDropdown,
  embedded = false,
  isVisible = true,
  detailActive = true,
  panelId = null,
  pendingScrollToMessageId = null,
  pendingScrollTarget,
  onPendingScrollConsumed,
  hideLaunchQueueStatus = false,
  hideWipQueueStatus = false,
}: TaskChatPanelProps) {
  const isArchived = useIsTaskArchived();
  const chatInputRef = useRef<ChatInputContainerHandle>(null);
  const { summaryTaskId, launchStatusSummary } = usePanelLaunchStatusSummary(
    statusTaskId,
    taskIdHint,
  );
  const { t } = useTranslation();
  useSettingsData(true);
  const panelState = useChatPanelState({
    sessionId,
    taskId: taskIdHint,
    detailActive,
    disableWorkbenchEffects: embedded,
    onOpenFile,
    onOpenFileAtLine,
  });
  const { isSending, handleSubmit } = useSubmitHandler(panelState, onSend);
  const {
    resolvedSessionId,
    session,
    taskId,
    isWorking,
    messagesLoading,
    historyRefreshPending,
    cachedHistoryRefreshPending,
    isInitialMessagesLoading,
    historyStatus,
    historyError,
    retryHistory,
    groupedItems,
    messages,
    allMessages,
    footerActionMessages,
    permissionsByToolCallId,
    childrenByParentToolCallId,
    agentMessageCount,
    pendingClarification,
    pendingClarificationGroup,
    currentTurnId,
  } = panelState;
  const taskLaunchError = statusSummaryTaskError(launchStatusSummary);
  const launchErrorOwned = Boolean(taskLaunchError);
  const showAgentStartHint = useComposerAgentStartHint(
    resolvedSessionId,
    session?.state,
    allMessages,
    footerActionMessages,
  );
  const { handleCancelTurn } = useChatPanelHandlers(resolvedSessionId, chatInputRef, {
    enableFocusShortcut: !embedded,
  });
  const { clarificationKey, handleClarificationResolved } = useClarificationKey(agentMessageCount);

  const panelRef = useRef<HTMLDivElement>(null);
  const launchQueueStatusRef = useRef<HTMLDivElement>(null);
  const wipQueueStatusRef = useRef<HTMLDivElement>(null);
  const chatFooterRef = useRef<HTMLDivElement>(null);
  const clarificationReservations = useMemo(
    () => [launchQueueStatusRef, wipQueueStatusRef, chatFooterRef],
    [],
  );
  const messageListRef = useRef<MessageListHandle>(null);
  const dividerBeforeItemKey = useUnreadDividerBeforeItemKey(
    resolvedSessionId,
    isSessionReadableInPanel(isVisible, session?.task_id, statusTaskId ?? taskIdHint),
    messages,
    groupedItems,
    isInitialMessagesLoading,
  );
  // Kanban previews intentionally pass `isVisible=false` so they do not
  // advance the read cursor, but their transcript is rendered in a visible
  // non-Dockview host. Keep read visibility separate from scroll geometry.
  const transcriptIsVisible = panelId === null || isVisible;
  const dockviewTarget = useDockviewStore((state) => state.scrollTarget);
  const reveals = useAppStore((state) =>
    resolvedSessionId ? state.messages.timelineBySession?.[resolvedSessionId]?.reveals : undefined,
  );
  // A hidden target becomes reachable when its path arrives, without any new row.
  const locatedId = useAppStore((state) =>
    resolvedSessionId
      ? state.messages.timelineBySession?.[resolvedSessionId]?.path?.at(-1)
      : undefined,
  );
  const dockviewTargetMessageId = dockviewTarget?.messageId ?? null;
  const isDockviewJumpLoading = useScrollTargetConsumption({
    resolvedSessionId,
    isVisible,
    panelId,
    messageListRef,
    isInitialMessagesLoading,
    targetRendered: Boolean(
      dockviewTargetMessageId && isMessageRowRendered(groupedItems, dockviewTargetMessageId),
    ),
    // A member page that mounts the target changes no top-level count.
    renderedMessageCount: allMessages.length + (reveals ?? 0),
    locatedMessageId: locatedId,
  });
  const windowMessages = useAppStore((state) =>
    resolvedSessionId
      ? (timelineWindowMessages(state.messages, resolvedSessionId) ?? EMPTY_WINDOW_MESSAGES)
      : EMPTY_WINDOW_MESSAGES,
  );
  const hasHostTarget = hasHostScrollTarget({
    pendingScrollToMessageId,
    pendingScrollTarget,
    panelId,
    dockviewTarget,
    sessionId: resolvedSessionId,
  });
  const [localTarget, setLocalTarget] = useState<PendingMessageScrollTarget | null>(null);
  const localToken = useRef(0);
  const landing = useRef<{ messageId: string; resolve: () => void } | null>(null);
  const pendingRowId =
    pendingScrollTarget?.messageId ?? pendingScrollToMessageId ?? localTarget?.messageId;
  const targetRowRendered = Boolean(
    pendingRowId && isMessageRowRendered(groupedItems, pendingRowId),
  );
  const readinessKey = `${windowMessages.length}:${isInitialMessagesLoading}:${
    windowMessages[0]?.id ?? ""
  }:${windowMessages.at(-1)?.id ?? ""}:${targetRowRendered}:${reveals ?? 0}:${locatedId ?? ""}`;
  const generation = useAppStore((state) =>
    resolvedSessionId ? (state.messagePrompts.generationBySession?.[resolvedSessionId] ?? 0) : 0,
  );
  useEffect(() => {
    if (
      hasHostTarget ||
      (localTarget &&
        (localTarget.sessionId !== resolvedSessionId || localTarget.generation !== generation))
    )
      setLocalTarget(null);
  }, [generation, hasHostTarget, localTarget, resolvedSessionId]);
  const consumeLocalTarget = useCallback((messageId: string) => {
    setLocalTarget((target) => (target?.messageId === messageId ? null : target));
    if (landing.current?.messageId !== messageId) return;
    landing.current.resolve();
    landing.current = null;
  }, []);
  const { isLoading: isPendingJumpLoading, cancel: cancelPendingMessageScroll } =
    usePendingMessageScroll({
      messageListRef,
      sessionId: resolvedSessionId,
      messageId: pendingScrollToMessageId,
      target: pendingScrollTarget,
      onConsumed: onPendingScrollConsumed,
      readinessKey,
      isInitialMessagesLoading,
      isVisible,
    });
  const { isLoading: isLocalJumpLoading } = usePendingMessageScroll({
    messageListRef,
    sessionId: resolvedSessionId,
    messageId: null,
    target: hasHostTarget ? null : localTarget,
    onConsumed: consumeLocalTarget,
    readinessKey,
    isInitialMessagesLoading,
    isVisible: transcriptIsVisible && !hasHostTarget,
    settlementMode: "identity",
  });
  const isJumpLoading = isDockviewJumpLoading || isPendingJumpLoading || isLocalJumpLoading;
  const projection = useSessionPrompts(resolvedSessionId, { firstLoadOnly: true, detailActive });
  const observed = useAppStore((state) =>
    resolvedSessionId ? state.messagePrompts.observedBySession?.[resolvedSessionId] : undefined,
  );
  const lastPromptMessage = useMemo(
    () => resolveLastPromptMessage(windowMessages, projection.prompts, observed),
    [windowMessages, projection.prompts, observed],
  );
  const lastPromptMessageId = lastPromptMessage?.id ?? null;
  const unloadedLastPrompt = Boolean(
    lastPromptMessage &&
    windowMessages.length > 0 &&
    !windowMessages.some((message) => message.id === lastPromptMessage.id),
  );
  const [lastPromptEdge, setLastPromptEdge] = useState<LastPromptEdge>("visible");
  const wasAtLatestRef = useRef(false);
  const dockedComposerActiveRef = useRef(false);
  const dockedResponseAlignmentRef = useRef<DockedResponseAlignment>(null);
  const userTranscriptScrollIntentUntilRef = useRef(0);
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const viewport = useVisualViewportOffset();
  const dockedComposerLayout = useDockedComposerLayout(
    panelRef,
    shouldDockTaskComposer(isMobile, viewport.keyboardOpen),
  );
  const [latestVisibilitySessionId, setLatestVisibilitySessionId] = useState<string | null>(null);
  const [latestVisibilityRevision, setLatestVisibilityRevision] = useState(0);
  const onLatestVisibilityChange = useCallback(
    (hasContentBelow: boolean, source: TranscriptVisibilityUpdateSource) => {
      const docked = dockedComposerActiveRef.current;
      const userScroll =
        source === "scroll" && performance.now() < userTranscriptScrollIntentUntilRef.current;
      if (!docked || source === "initial" || (source === "scroll" && userScroll)) {
        wasAtLatestRef.current = !hasContentBelow;
      }
      if (!docked && source === "scroll") {
        dockedResponseAlignmentRef.current = null;
      }
      if (docked && source === "scroll" && userScroll) {
        userTranscriptScrollIntentUntilRef.current = 0;
        const alignment: DockedResponseAlignment = hasContentBelow ? null : "end";
        if (dockedResponseAlignmentRef.current !== alignment) {
          dockedResponseAlignmentRef.current = alignment;
          setLatestVisibilityRevision((revision) => revision + 1);
        }
      }
      setLatestVisibilitySessionId(hasContentBelow ? resolvedSessionId : null);
    },
    [resolvedSessionId],
  );
  useEffect(() => {
    if (!isMobile) return;
    const visualViewport = window.visualViewport;
    if (!visualViewport) return;
    const capturePreKeyboardPosition = () => {
      if (
        !isVisualViewportKeyboardOpen(
          window.innerHeight,
          visualViewport.height,
          visualViewport.scale,
        )
      ) {
        return;
      }
      if (dockedResponseAlignmentRef.current === "end") {
        wasAtLatestRef.current = true;
        return;
      }
      const responseVisible = isLatestResponseVisible(panelRef.current);
      wasAtLatestRef.current = responseVisible;
      dockedResponseAlignmentRef.current = responseVisible ? "start" : null;
    };
    visualViewport.addEventListener("resize", capturePreKeyboardPosition, { capture: true });
    return () =>
      visualViewport.removeEventListener("resize", capturePreKeyboardPosition, { capture: true });
  }, [isMobile, panelRef]);
  useLayoutEffect(() => {
    const active = shouldDockTaskComposer(isMobile, viewport.keyboardOpen);
    dockedComposerActiveRef.current = active;
    if (active && wasAtLatestRef.current && dockedResponseAlignmentRef.current === null) {
      dockedResponseAlignmentRef.current = "start";
    }
  }, [isMobile, viewport.keyboardOpen]);
  useEffect(() => {
    if (!shouldDockTaskComposer(isMobile, viewport.keyboardOpen)) return;
    const transcript = panelRef.current?.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
    if (!transcript) return;
    let touchY: number | undefined;
    const noteUserScrollIntent = () => {
      userTranscriptScrollIntentUntilRef.current = performance.now() + 300;
      if (dockedResponseAlignmentRef.current === null) return;
      dockedResponseAlignmentRef.current = null;
      setLatestVisibilityRevision((revision) => revision + 1);
    };
    const onWheel = (event: WheelEvent) => {
      if (
        event.deltaY !== 0 &&
        !isNestedVerticalScrollInput(event.target, transcript, event.deltaY < 0 ? "up" : "down")
      ) {
        noteUserScrollIntent();
      }
    };
    const onTouchStart = (event: TouchEvent) => {
      touchY = event.touches[0]?.clientY;
    };
    const onTouchMove = (event: TouchEvent) => {
      const nextY = event.touches[0]?.clientY;
      if (touchY === undefined || nextY === undefined) return;
      if (Math.abs(nextY - touchY) >= 8) {
        const direction = nextY > touchY ? "up" : "down";
        touchY = nextY;
        if (!isNestedVerticalScrollInput(event.target, transcript, direction)) {
          noteUserScrollIntent();
        }
      }
    };
    const onTouchEnd = () => {
      touchY = undefined;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target;
      if (
        event.defaultPrevented ||
        (target instanceof Element &&
          target !== transcript &&
          target.closest(
            'button, input, select, textarea, a[href], [role="button"], [contenteditable]:not([contenteditable="false"])',
          ))
      ) {
        return;
      }
      if (["ArrowDown", "ArrowUp", "End", "Home", "PageDown", "PageUp", " "].includes(event.key)) {
        noteUserScrollIntent();
      }
    };
    transcript.addEventListener("wheel", onWheel, { passive: true });
    transcript.addEventListener("touchstart", onTouchStart, { passive: true });
    transcript.addEventListener("touchmove", onTouchMove, { passive: true });
    transcript.addEventListener("touchend", onTouchEnd);
    transcript.addEventListener("touchcancel", onTouchEnd);
    transcript.addEventListener("keydown", onKeyDown);
    return () => {
      transcript.removeEventListener("wheel", onWheel);
      transcript.removeEventListener("touchstart", onTouchStart);
      transcript.removeEventListener("touchmove", onTouchMove);
      transcript.removeEventListener("touchend", onTouchEnd);
      transcript.removeEventListener("touchcancel", onTouchEnd);
      transcript.removeEventListener("keydown", onKeyDown);
    };
  }, [isMobile, panelRef, viewport.keyboardOpen]);
  useEffect(() => {
    if (
      !shouldDockTaskComposer(isMobile, viewport.keyboardOpen) ||
      dockedResponseAlignmentRef.current === null
    )
      return;
    const alignLatestResponse = () => {
      const alignment = dockedResponseAlignmentRef.current;
      if (!alignment) return;
      const transcript = panelRef.current?.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
      const responses = transcript?.querySelectorAll<HTMLElement>(
        "[data-agent-message-body][data-message-id]",
      );
      const latestResponse = responses?.[responses.length - 1];
      if (!transcript || !latestResponse) return;
      const transcriptBounds = transcript.getBoundingClientRect();
      const responseBounds = latestResponse.getBoundingClientRect();
      const scrollDelta = getTranscriptResponseScrollDelta(
        responseBounds,
        transcriptBounds,
        8,
        alignment,
      );
      if (Math.abs(scrollDelta) > 1) transcript.scrollTop += scrollDelta;
    };
    let timer = 0;
    const scheduleAlignment = () => {
      if (timer) window.clearTimeout(timer);
      timer = window.setTimeout(() => {
        timer = 0;
        alignLatestResponse();
      }, 100);
    };
    const handleAlignmentTrigger = () => scheduleAlignment();
    const transcript = panelRef.current?.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
    if (!transcript) return;
    const observer = new ResizeObserver(handleAlignmentTrigger);
    observer.observe(transcript);
    const contentObserver = new MutationObserver(handleAlignmentTrigger);
    contentObserver.observe(transcript, { childList: true, subtree: true, characterData: true });
    const responses = transcript.querySelectorAll<HTMLElement>(
      "[data-agent-message-body][data-message-id]",
    );
    const latestResponse = responses[responses.length - 1];
    if (latestResponse) observer.observe(latestResponse);
    const visualViewport = window.visualViewport;
    visualViewport?.addEventListener("resize", handleAlignmentTrigger);
    visualViewport?.addEventListener("scroll", handleAlignmentTrigger);
    window.addEventListener("resize", handleAlignmentTrigger);
    transcript.addEventListener("scroll", handleAlignmentTrigger, { passive: true });
    scheduleAlignment();
    return () => {
      if (timer) window.clearTimeout(timer);
      observer.disconnect();
      contentObserver.disconnect();
      visualViewport?.removeEventListener("resize", handleAlignmentTrigger);
      visualViewport?.removeEventListener("scroll", handleAlignmentTrigger);
      window.removeEventListener("resize", handleAlignmentTrigger);
      transcript.removeEventListener("scroll", handleAlignmentTrigger);
    };
  }, [
    dockedComposerLayout?.maxHeight,
    isMobile,
    latestVisibilityRevision,
    panelRef,
    viewport.keyboardOpen,
    viewport.viewportHeight,
    viewport.viewportTop,
  ]);
  const showJumpToLatest =
    Boolean(resolvedSessionId) && latestVisibilitySessionId === resolvedSessionId;
  const showAnchoredPromptBar = useAppStore((state) => state.userSettings.showAnchoredPromptBar);
  const showScrollToLastPrompt = useAppStore((state) => state.userSettings.showScrollToLastPrompt);
  const showScrollToStart = useAppStore((state) => state.userSettings.showScrollToStart);
  // The anchored bar is a desktop-only, fine-pointer affordance; coarse
  // pointers use the compact scroll control instead.
  const showAnchoredBar = isFinePointer && !isMobile && showAnchoredPromptBar;
  const [anchoredBarHeight, setAnchoredBarHeight] = useState(0);
  const { anchoredBarVisible, scrollButtonEligible, scrollDirection } =
    resolveLastPromptControls(lastPromptEdge);
  const renderedItems = filterLaunchErrorItems(
    groupedItems,
    launchErrorOwned,
    taskLaunchError?.stamp,
    taskLaunchError?.occurred_at,
  );
  const canMountBar =
    windowMessages.length > 0 &&
    Boolean(
      lastPromptMessage &&
      (unloadedLastPrompt || isMessageRowRendered(renderedItems, lastPromptMessage.id)),
    );
  const showScrollButton =
    showScrollToLastPrompt &&
    Boolean(lastPromptMessageId) &&
    windowMessages.length > 0 &&
    (scrollButtonEligible || unloadedLastPrompt);
  const scrollToLastPrompt = useCallback(() => {
    if (!lastPromptMessageId || !resolvedSessionId) return;
    if (unloadedLastPrompt) {
      if (hasHostTarget) return;
      setLocalTarget({
        sessionId: resolvedSessionId,
        messageId: lastPromptMessageId,
        token: ++localToken.current,
        hostPanelId: panelId ?? "pending",
        generation,
      });
    } else {
      messageListRef.current?.scrollToMessage(lastPromptMessageId, { align: "start" });
    }
  }, [
    generation,
    hasHostTarget,
    lastPromptMessageId,
    panelId,
    resolvedSessionId,
    unloadedLastPrompt,
  ]);
  const projected = useAppStore(
    (state) => state.messages.timelineBySession?.[resolvedSessionId ?? ""],
  );
  const firstMessageId = useMemo(() => getFirstUserMessageId(allMessages), [allMessages]);
  const [isFirstMessageHidden, setIsFirstMessageHidden] = useState(false);
  const showScrollToStartButton = canJumpToStart(
    showScrollToStart,
    firstMessageId,
    isFirstMessageHidden,
    projected?.context.initial_prompt?.id,
  );
  const { loadMoreRaw, hasMore } = useLazyLoadMessages(resolvedSessionId);
  // A paginated session's `firstMessageId` only reflects the oldest message in
  // the currently loaded page while `hasMore` is true — jumping there directly
  // lands on a partial-page boundary, not the transcript's real start. Drain
  // older pages first so `firstMessageId` (derived from `allMessages` above,
  // which grows as pages prepend) has settled on the true first prompt by the
  // time the scroll fires.
  const [pendingScrollToStart, setPendingScrollToStart] = useState(false);
  const [scrollToStartRequest, setScrollToStartRequest] = useState(0);
  useDrainOlderMessages(resolvedSessionId, pendingScrollToStart && hasMore);
  const completeScrollToStart = useCallback((didScroll: boolean) => {
    setPendingScrollToStart(false);
    if (didScroll) setIsFirstMessageHidden(false);
  }, []);
  const cancelPendingScrollToStart = usePendingScrollToStart({
    messageListRef,
    firstMessageId,
    hasMore,
    pending: pendingScrollToStart,
    requestKey: scrollToStartRequest,
    onComplete: completeScrollToStart,
  });
  // Resolves once the target has settled, so search can centre and highlight it.
  const locateHit = useCallback(
    (id: string, signal?: AbortSignal) => {
      if (!resolvedSessionId) return Promise.resolve();
      const token = ++localToken.current;
      setLocalTarget({
        sessionId: resolvedSessionId,
        messageId: id,
        token,
        hostPanelId: panelId ?? "pending",
        generation,
      });
      return new Promise<void>((resolve) => {
        landing.current = { messageId: id, resolve };
        // A closed or superseded search must not keep steering the transcript.
        signal?.addEventListener("abort", () => {
          setLocalTarget((target) => (target?.token === token ? null : target));
          resolve();
        });
      });
    },
    [resolvedSessionId, panelId, generation],
  );
  const scrollToStart = useCallback(() => {
    messageListRef.current?.claimReaderPosition?.();
    const initial = projected?.context.initial_prompt?.id;
    if (initial) return void locateHit(initial);
    setScrollToStartRequest((request) => request + 1);
    setPendingScrollToStart(true);
  }, [projected, locateHit]);
  const jumpToLatest = useCallback(() => {
    const dockviewState = useDockviewStore.getState();
    cancelOlderTranscriptNavigation({
      sessionId: resolvedSessionId,
      panelId,
      dockviewTarget: dockviewState.scrollTarget,
      clearDockviewTarget: dockviewState.clearScrollTarget,
      pendingScrollTarget,
      pendingScrollToMessageId,
      consumePendingMessage: (messageId) => onPendingScrollConsumed?.(messageId),
      cancelPendingMessage: cancelPendingMessageScroll,
      cancelPendingScrollToStart,
      clearPendingScrollToStart: () => setPendingScrollToStart(false),
    });
    messageListRef.current?.scrollToLatest();
  }, [
    cancelPendingMessageScroll,
    cancelPendingScrollToStart,
    messageListRef,
    onPendingScrollConsumed,
    panelId,
    pendingScrollTarget,
    pendingScrollToMessageId,
    resolvedSessionId,
  ]);
  // Search can target backend rows before the visible transcript boundary.
  const navigateSearchHit = useCallback(
    (id: string) => {
      if (!messageListRef.current?.scrollToMessage(id, { align: "center" })) return null;
      const transcript = panelRef.current?.querySelector<HTMLElement>(CHAT_MESSAGE_LIST_SELECTOR);
      return transcript ? findMessageRow(transcript, id) : null;
    },
    [messageListRef],
  );
  const search = useSessionSearch(
    resolvedSessionId,
    loadMoreRaw,
    navigateSearchHit,
    projected && locateHit,
  );
  const { label: agentLabel, name: agentName } = useSessionAgentIdentity(resolvedSessionId);
  const subscriptionUsage = useSessionSubscriptionUsage(resolvedSessionId);
  usePanelSearch({
    containerRef: panelRef,
    isOpen: search.isOpen,
    onOpen: search.open,
    onClose: search.close,
  });

  // The message list has no focus-capturing child (unlike TipTap/xterm in the
  // plan/terminal panels), so clicking a message leaves focus on <body>. Make
  // the panel root itself focusable and route non-interactive clicks to it so
  // Ctrl+F can detect focus within the session panel.
  const handlePanelMouseDown = useCallback(
    (e: React.MouseEvent<HTMLDivElement>) => routePanelMouseDown(e, panelRef),
    [],
  );
  return (
    <SessionRecoveryProvider
      messagesLoading={messagesLoading}
      onDeliveryReconciled={retryHistory}
      session={session}
      sessionId={resolvedSessionId}
      messages={[...allMessages, ...footerActionMessages]}
      taskId={taskId}
      enabled={!isArchived && !launchErrorOwned}
    >
      <OpenAgentProvider
        dockviewHosted={panelId !== null}
        onShowInChat={search.setActiveHit}
        onOpenFile={onOpenFile}
      >
        <SelectionActionSlotProvider>
          <PanelRoot
            ref={panelRef}
            data-testid="session-chat"
            data-panel-kind="session"
            data-session-id={resolvedSessionId ?? undefined}
            data-detail-active={detailActive ? "true" : "false"}
            tabIndex={-1}
            onMouseDown={handlePanelMouseDown}
            className="outline-none"
          >
            {!hideLaunchQueueStatus && (
              <WorkflowCompletionStatus
                taskId={summaryTaskId}
                summary={launchStatusSummary?.workflow_completion}
              />
            )}
            <div ref={launchQueueStatusRef} className="shrink-0">
              {!hideLaunchQueueStatus && (
                <LaunchQueueStatus queue={launchStatusSummary?.launch_queue} />
              )}
            </div>
            <div ref={wipQueueStatusRef} className="shrink-0">
              {!hideWipQueueStatus && <WipQueueStatus taskId={summaryTaskId} />}
            </div>
            <PanelBody
              padding={false}
              scroll={false}
              className="relative flex min-h-0 flex-col overflow-hidden"
              style={{ paddingTop: dockedComposerLayout?.topReservation }}
            >
              <div className="flex min-h-0 flex-1 flex-col">
                {resolvedSessionId ? (
                  <div className="shrink-0 px-2">
                    <LaunchWarning sessionId={resolvedSessionId} />
                  </div>
                ) : null}
                <div className="min-h-0 flex-1">
                  <TaskMarkdownFileLinkProvider
                    taskId={taskId}
                    sessionId={resolvedSessionId}
                    worktreePath={getSessionWorkspacePath(session)}
                    detailActive={detailActive}
                    onOpenFile={onOpenFile}
                  >
                    <MessageList
                      ref={messageListRef}
                      items={groupedItems}
                      messages={allMessages}
                      footerActionMessages={footerActionMessages}
                      permissionsByToolCallId={permissionsByToolCallId}
                      childrenByParentToolCallId={childrenByParentToolCallId}
                      taskId={taskId ?? undefined}
                      sessionId={resolvedSessionId}
                      detailActive={detailActive}
                      messagesLoading={messagesLoading}
                      historyRefreshPending={historyRefreshPending}
                      cachedHistoryRefreshPending={cachedHistoryRefreshPending}
                      historyStatus={historyStatus}
                      historyError={historyError}
                      onRetryHistory={retryHistory}
                      isWorking={isWorking}
                      sessionState={session?.state}
                      worktreePath={getSessionWorkspacePath(session)}
                      onOpenFile={onOpenFile}
                      onOpenHistoricalDiff={onOpenHistoricalDiff}
                      dividerBeforeItemKey={dividerBeforeItemKey}
                      lastPromptMessageId={lastPromptMessageId}
                      lastPromptMessage={lastPromptMessage}
                      lastPromptUnloaded={unloadedLastPrompt}
                      onLastPromptEdgeChange={setLastPromptEdge}
                      onLatestVisibilityChange={onLatestVisibilityChange}
                      preserveLatestResponseOnResize={shouldDockTaskComposer(
                        isMobile,
                        viewport.keyboardOpen,
                      )}
                      firstMessageId={firstMessageId}
                      onFirstMessageHiddenChange={setIsFirstMessageHidden}
                      anchoredBarHeight={showAnchoredBar && canMountBar ? anchoredBarHeight : 0}
                      isVisible={transcriptIsVisible}
                      dockviewHosted={panelId !== null}
                      launchErrorOwned={launchErrorOwned}
                      launchErrorStamp={launchErrorOwned ? taskLaunchError?.stamp : undefined}
                      launchErrorOccurredAt={
                        launchErrorOwned ? taskLaunchError?.occurred_at : undefined
                      }
                      stickyPromptBar={
                        showAnchoredBar && canMountBar && lastPromptMessage ? (
                          <AnchoredLastPromptBar
                            promptText={visiblePrompt(lastPromptMessage).content}
                            isVisible={anchoredBarVisible}
                            onScrollUp={scrollToLastPrompt}
                            showScrollToLastPrompt={showScrollToLastPrompt}
                            onHeightChange={setAnchoredBarHeight}
                          />
                        ) : undefined
                      }
                    />
                  </TaskMarkdownFileLinkProvider>
                </div>
              </div>
              {isJumpLoading && (
                <div
                  data-testid="transcript-jump-loading"
                  role="status"
                  aria-live="polite"
                  className="absolute right-3 top-3 rounded-md bg-background px-2 py-1 text-xs text-muted-foreground shadow"
                >
                  {t("task:loading")}
                </div>
              )}
              <SessionSearchOverlay search={search} agentLabel={agentLabel} agentName={agentName} />
            </PanelBody>
            <ComposerFooterAllocation>
              <PanelClarificationSection
                isArchived={isArchived}
                taskId={taskId}
                sessionId={resolvedSessionId}
                currentTurnId={currentTurnId}
                allMessages={allMessages}
                pendingClarification={pendingClarification}
                pendingClarificationGroup={pendingClarificationGroup}
                agentDisconnected={session?.pending_action === null}
                onResolved={handleClarificationResolved}
                panelRef={panelRef}
                reservedSiblingRefs={clarificationReservations}
                reservedHeightPx={transcriptReservation(dockedComposerLayout)}
              />
              <div ref={chatFooterRef} className="shrink-0">
                <ChatFooter
                  isArchived={isArchived}
                  chatInputRef={chatInputRef}
                  clarificationKey={clarificationKey}
                  onClarificationResolved={handleClarificationResolved}
                  handleSubmit={handleSubmit}
                  handleCancelTurn={handleCancelTurn}
                  hostOwnsDelivery={Boolean(onSend)}
                  showRequestChangesTooltip={showRequestChangesTooltip}
                  onRequestChangesTooltipDismiss={onRequestChangesTooltipDismiss}
                  panelState={panelState}
                  isSending={isSending}
                  hideSessionsDropdown={hideSessionsDropdown}
                  hidePlanMode={embedded}
                  showScrollToLastPrompt={showScrollButton}
                  onScrollToLastPrompt={scrollToLastPrompt}
                  lastPromptScrollDirection={scrollDirection}
                  showJumpToLatest={showJumpToLatest}
                  onJumpToLatest={jumpToLatest}
                  showScrollToStart={showScrollToStartButton}
                  onScrollToStart={scrollToStart}
                  statusTaskId={statusTaskId ?? taskIdHint}
                  showAgentStartHint={showAgentStartHint}
                  launchErrorOwned={launchErrorOwned}
                  subscriptionUsage={subscriptionUsage}
                  keyboardDockedMaxHeight={dockedComposerLayout?.maxHeight}
                  keyboardBottomReservation={dockedComposerLayout?.bottomReservation}
                />
              </div>
            </ComposerFooterAllocation>
          </PanelRoot>
        </SelectionActionSlotProvider>
      </OpenAgentProvider>
    </SessionRecoveryProvider>
  );
}

type ChatFooterProps = {
  isArchived: boolean;
  chatInputRef: RefObject<
    import("@/components/task/chat/chat-input-container").ChatInputContainerHandle | null
  >;
  clarificationKey: number;
  onClarificationResolved: () => void;
  handleSubmit: ReturnType<typeof useSubmitHandler>["handleSubmit"];
  handleCancelTurn: () => Promise<void>;
  hostOwnsDelivery: boolean;
  showRequestChangesTooltip: boolean;
  onRequestChangesTooltipDismiss?: () => void;
  panelState: ReturnType<typeof useChatPanelState>;
  isSending: boolean;
  hideSessionsDropdown?: boolean;
  hidePlanMode?: boolean;
  showScrollToLastPrompt: boolean;
  onScrollToLastPrompt: () => void;
  lastPromptScrollDirection: "up" | "down";
  showJumpToLatest: boolean;
  onJumpToLatest: () => void;
  showScrollToStart: boolean;
  onScrollToStart: () => void;
  statusTaskId: string | null;
  /** Recovered-idle sessions render the composer hint (see ChatInputArea). */
  showAgentStartHint: boolean;
  launchErrorOwned: boolean;
  /** Antigravity personal sessions show the subscription cost guidance. */
  subscriptionUsage: boolean;
  keyboardDockedMaxHeight?: number;
  keyboardBottomReservation?: number;
};

/**
 * Composer footer: renders the chat input area (or the read-only archived
 * banner) and forwards the recovered-idle agent-start-hint visibility from
 * the panel down to the input.
 */
function ChatFooter({
  isArchived,
  chatInputRef,
  clarificationKey,
  onClarificationResolved,
  handleSubmit,
  handleCancelTurn,
  hostOwnsDelivery,
  showRequestChangesTooltip,
  onRequestChangesTooltipDismiss,
  panelState,
  isSending,
  hideSessionsDropdown,
  hidePlanMode,
  showScrollToLastPrompt,
  onScrollToLastPrompt,
  lastPromptScrollDirection,
  showJumpToLatest,
  onJumpToLatest,
  showScrollToStart,
  onScrollToStart,
  statusTaskId,
  showAgentStartHint,
  launchErrorOwned,
  subscriptionUsage,
  keyboardDockedMaxHeight,
  keyboardBottomReservation,
}: ChatFooterProps) {
  const { t } = useTranslation();
  if (isArchived) {
    return (
      <div
        data-testid="archived-chat-footer"
        className="bg-muted/50 flex flex-shrink-0 flex-wrap items-center gap-1.5 border-t px-4 py-2 text-sm text-muted-foreground"
      >
        <span className="flex-1 text-center">{t("task:thisTaskIsArchivedAndRead")}</span>
        <div className="flex shrink-0 items-center gap-1.5">
          <ConversationUsageDisplay
            taskId={panelState.taskId ?? statusTaskId}
            sessionId={panelState.resolvedSessionId}
            detailActive={panelState.detailActive}
            subscriptionBilling={subscriptionUsage}
          />
          <JumpToLatestButton isVisible={showJumpToLatest} onClick={onJumpToLatest} />
        </div>
      </div>
    );
  }
  return (
    <ChatInputArea
      chatInputRef={chatInputRef}
      clarificationKey={clarificationKey}
      onClarificationResolved={onClarificationResolved}
      handleSubmit={handleSubmit}
      handleCancelTurn={handleCancelTurn}
      hostOwnsDelivery={hostOwnsDelivery}
      showRequestChangesTooltip={showRequestChangesTooltip}
      onRequestChangesTooltipDismiss={onRequestChangesTooltipDismiss}
      panelState={panelState}
      isSending={isSending}
      hideSessionsDropdown={hideSessionsDropdown}
      hidePlanMode={hidePlanMode}
      showScrollToLastPrompt={showScrollToLastPrompt}
      onScrollToLastPrompt={onScrollToLastPrompt}
      lastPromptScrollDirection={lastPromptScrollDirection}
      showJumpToLatest={showJumpToLatest}
      onJumpToLatest={onJumpToLatest}
      showScrollToStart={showScrollToStart}
      onScrollToStart={onScrollToStart}
      statusTaskId={statusTaskId}
      showAgentStartHint={showAgentStartHint}
      launchErrorOwned={launchErrorOwned}
      keyboardDockedMaxHeight={keyboardDockedMaxHeight}
      keyboardBottomReservation={keyboardBottomReservation}
    />
  );
}
