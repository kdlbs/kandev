"use client";

import { memo, useCallback, type ReactNode } from "react";
import { Button } from "@kandev/ui/button";
import { IconAlertCircle, IconX } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import type { Message, TaskSessionState } from "@/lib/types/http";
import type { TurnChangeSetSummary } from "@/lib/types/turn-changes";
import type { HistoricalTurnDiffTarget } from "@/lib/state/diff-target-types";
import type { RenderItem } from "@/hooks/use-processed-messages";
import { MessageRenderer } from "@/components/task/chat/message-renderer";
import { ActivityChip } from "@/app/coordinator/copilot/activity-chip";
import { TurnGroupMessage } from "@/components/task/chat/messages/turn-group-message";
import { PrepareProgress } from "@/components/session/prepare-progress";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { dismissLastAgentError } from "@/lib/api/domains/session-api";
import { RemediationLink } from "@/components/task/remediation-link";
import {
  type LastAgentError,
  lastAgentErrorStamp,
  readLastAgentError,
} from "@/lib/session-last-agent-error";
import { isLaunchErrorSurfaceMessage } from "./types";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { MessageHistoryStatus } from "@/hooks/domains/session/use-message-fetch-state";
import { SessionHistoryFeedback } from "./session-entry-feedback";
import {
  comparePromptOrder,
  findLastStoredUserPromptIndex,
  isStoredUserPrompt,
} from "@/lib/session-last-prompt";
import { TASK_DESCRIPTION_SYNTHETIC_ID } from "@/hooks/initial-prompt-preview";
import type { ScrollToMessageOptions } from "./message-list-types";

export type MessageListProps = {
  items: RenderItem[];
  messages: Message[];
  /** Transient user content admitted before its persisted message is available. */
  pendingOpeningMessage?: ReactNode;
  /** Action messages rendered after the env prep error status in the footer. */
  footerActionMessages?: Message[];
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId: Map<string, Message[]>;
  taskId?: string;
  sessionId: string | null;
  detailActive?: boolean;
  messagesLoading: boolean;
  /** Latest-session history is still reconciling while cached rows remain visible. */
  historyRefreshPending?: boolean;
  /** Undefined when the caller has no cached transcript or uses inline feedback. */
  cachedHistoryRefreshPending?: boolean;
  historyStatus?: MessageHistoryStatus;
  historyError?: unknown;
  onRetryHistory?: () => void;
  isWorking: boolean;
  sessionState?: TaskSessionState;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  onOpenHistoricalDiff?: (target: HistoricalTurnDiffTarget) => void;
  turnChangeSummaries?: TurnChangeSetSummary[];
  showTurnChangedFiles?: boolean;
  /** Render item key (see getItemKey) the unread "New" divider should
   *  appear immediately before; null/undefined renders no divider. */
  dividerBeforeItemKey?: string | null;
  /** Id of the most recent user-sent message, when known. Drives the
   * scroll-to-last-prompt button (always active) and the anchored-bar
   * affordance (opt-in, desktop only). */
  lastPromptMessageId?: string | null;
  /** Stored last prompt and its absence from the cached transcript window. */
  lastPromptMessage?: Message | null;
  lastPromptUnloaded?: boolean;
  /** Called whenever the last prompt's position relative to the transcript
   * viewport changes: fully `"above"` it (scrolled past, further down the
   * transcript), fully `"below"` it (not yet reached, e.g. browsing earlier
   * history), or still `"visible"` (some intersection remains). */
  onLastPromptEdgeChange?: (edge: LastPromptEdge) => void;
  /** Id of the earliest user-sent message, when known. Drives the
   * scroll-to-start button. */
  firstMessageId?: string | null;
  /** Called whenever the first message stops being fully visible (`true`) or
   * becomes fully visible again (`false`). */
  onFirstMessageHiddenChange?: (isHidden: boolean) => void;
  /** Called when transcript rows extend below the current viewport. */
  onLatestVisibilityChange?: (isVisible: boolean, source: TranscriptVisibilityUpdateSource) => void;
  /** Preserve the latest response's reading position while mobile composer space is reserved. */
  preserveLatestResponseOnResize?: boolean;
  /** Rendered as the first child inside the scroll container, sticky at its
   * top — the desktop-only, opt-in anchored last-prompt bar. `null`/`undefined`
   * when the setting is off or on mobile. */
  stickyPromptBar?: ReactNode;
  /** Current rendered height (px) of the anchored last-prompt bar's pinned
   * overlay, or 0/undefined when it isn't showing. Lets a target scrolled
   * to the top of the transcript (e.g. the unread "New" divider) reserve
   * room for the overlay instead of being covered by it. */
  anchoredBarHeight?: number;
  /** Whether the host panel is actually visible. Persistent Dockview panels
   * remain mounted while inactive and use this transition to recover missed
   * oldest-page sentinel observations. */
  isVisible?: boolean;
  /** The task-owned launch card renders the matching failure. */
  launchErrorOwned?: boolean;
  /** Stamp used to distinguish a matching last-agent-error notice. */
  launchErrorStamp?: string;
  /** Timestamp used to identify unstamped synthetic rows from the active failure. */
  launchErrorOccurredAt?: string;
};

/** Imperative handle exposed by `MessageList`, letting the chat panel scroll
 * to an arbitrary message (e.g. the last
 * prompt) from outside the list — from the composer's scroll-up button. */
export type MessageListHandle = {
  scrollToMessage: (messageId: string, options?: ScrollToMessageOptions) => boolean;
  /** Navigates to the newest rendered transcript content and takes focus. */
  scrollToLatest: () => boolean;
  /** Claims transcript position before async older-page navigation starts. */
  claimReaderPosition?: () => void;
};

/** Render key for a transcript item: `item.id` for turn-group, prepare-
 * progress, and agent-error-notice items; the message id for message rows. */
export function getItemKey(item: RenderItem): string {
  if (
    item.type === "turn_group" ||
    item.type === "prepare_progress" ||
    item.type === "agent_error_notice"
  )
    return item.id;
  return item.message.id;
}

const LAUNCH_ERROR_STAMP_KEYS = ["launch_error_stamp", "error_stamp"] as const;

function launchErrorSurfaceStamp(message: Message): string | undefined {
  const metadata = message.metadata as Record<string, unknown> | undefined;
  for (const key of LAUNCH_ERROR_STAMP_KEYS) {
    const value = metadata?.[key];
    if (typeof value === "string" && value.length > 0) return value;
  }
  return undefined;
}

function launchErrorSurfaceMessageIds(
  messages: Message[],
  launchErrorStamp?: string,
  launchErrorOccurredAt?: string,
): Set<string> {
  const launchMessages = messages.filter(isLaunchErrorSurfaceMessage);
  if (launchMessages.length === 0) return new Set();

  const unstampedMessages = launchMessages.filter(
    (message) => launchErrorSurfaceStamp(message) === undefined,
  );
  const hiddenIds = new Set<string>();
  if (launchErrorStamp) {
    const stampedMatches = launchMessages.filter(
      (message) => launchErrorSurfaceStamp(message) === launchErrorStamp,
    );
    stampedMatches.forEach((message) => hiddenIds.add(message.id));
  }

  const occurredAt = launchErrorOccurredAt ? Date.parse(launchErrorOccurredAt) : Number.NaN;
  if (!Number.isNaN(occurredAt)) {
    unstampedMessages.forEach((message) => {
      const createdAt = Date.parse(message.created_at);
      if (!Number.isNaN(createdAt) && createdAt >= occurredAt) hiddenIds.add(message.id);
    });
  }

  if (hiddenIds.size > 0 || launchErrorStamp || launchErrorOccurredAt) return hiddenIds;

  // Older synthetic rows do not carry the launch stamp. Keep historical rows
  // intact and hide only the most recent row when no identity is available.
  const fallbackMessage = launchMessages[launchMessages.length - 1];
  return fallbackMessage ? new Set([fallbackMessage.id]) : new Set();
}

/** Remove the launch-only transcript decorations once the task card owns them. */
export function filterLaunchErrorMessages(
  messages: Message[],
  launchErrorOwned: boolean,
  launchErrorStamp?: string,
  launchErrorOccurredAt?: string,
): Message[] {
  if (!launchErrorOwned) return messages;
  const hiddenIds = launchErrorSurfaceMessageIds(messages, launchErrorStamp, launchErrorOccurredAt);
  return messages.filter((message) => !hiddenIds.has(message.id));
}

/** Remove synthetic launch rows while preserving ordinary transcript activity. */
export function filterLaunchErrorItems(
  items: RenderItem[],
  launchErrorOwned: boolean,
  launchErrorStamp?: string,
  launchErrorOccurredAt?: string,
): RenderItem[] {
  if (!launchErrorOwned) return items;
  const hiddenMessageIds = launchErrorSurfaceMessageIds(
    items.flatMap((item) => (item.type === "message" ? [item.message] : [])),
    launchErrorStamp,
    launchErrorOccurredAt,
  );
  return items.filter((item) => {
    if (item.type === "prepare_progress") return false;
    if (item.type === "agent_error_notice") {
      return !launchErrorStamp || lastAgentErrorStamp(item.error) !== launchErrorStamp;
    }
    return item.type !== "message" || !hiddenMessageIds.has(item.message.id);
  });
}

/** The active turn id, but only while the agent is working — turns no longer
 * in progress aren't treated as active. */
export function getEffectiveActiveTurnId(
  activeTurnId: string | null,
  isWorking: boolean,
): string | null {
  return isWorking ? activeTurnId : null;
}

/** Index of the most recent user-authored message, or -1 when there is none. */
function isStoredUserMessage(message: Message): boolean {
  return isStoredUserPrompt(message);
}

function findLastUserMessageIndex(messages: Message[]): number {
  return findLastStoredUserPromptIndex(messages);
}

/** Id of the most recent user-authored message — the "last prompt" the user
 * sent. Used to power the transcript's scroll-to-last-prompt affordances. */
export function getLastUserMessageId(messages: Message[]): string | null {
  const index = findLastUserMessageIndex(messages);
  return index >= 0 ? messages[index].id : null;
}

/** Id of the earliest user-authored message — the "first prompt" (usually
 * the task description). Used to power the transcript's scroll-to-start
 * affordance. */
export function getFirstUserMessageId(messages: Message[]): string | null {
  const first = messages.find(isStoredUserMessage);
  return first ? first.id : null;
}

/**
 * Whether the transcript's auto-follow-bottom behavior should force a scroll
 * to the bottom right now. `false` whenever a user-initiated programmatic
 * scroll (scroll-to-start / scroll-to-last-prompt) is still in flight or a
 * layout-rebuild restore is pending — otherwise a message streaming in
 * mid-scroll would silently snap the transcript back down and cancel the
 * user's action.
 */
export function shouldAutoScrollToBottom(params: {
  isNearBottom: boolean;
  isProgrammaticScrollLocked: boolean;
  hasPendingLayoutRestore: boolean;
}): boolean {
  return (
    params.isNearBottom && !params.isProgrammaticScrollLocked && !params.hasPendingLayoutRestore
  );
}

/** Where the last prompt sits relative to the transcript viewport: fully
 * `"above"` it (scrolled past going down), fully `"below"` it (not yet
 * reached, e.g. still browsing earlier history), or `"visible"` (some
 * intersection remains). The two-pixel tolerance avoids flickering at
 * fractional layout boundaries while scrolling settles. */
export type LastPromptEdge = "above" | "below" | "visible";

export type TranscriptVisibilityUpdateSource = "initial" | "scroll" | "resize";

/** Classifies the last prompt's position relative to the transcript viewport:
 * fully `"above"` it (scrolled past), fully `"below"` it (not yet reached),
 * or `"visible"` — with a two-pixel tolerance against flicker. */
export function resolveLastPromptEdge(container: HTMLElement, target: HTMLElement): LastPromptEdge {
  const containerRect = container.getBoundingClientRect();
  const targetRect = target.getBoundingClientRect();
  const tolerance = 2;
  if (targetRect.bottom < containerRect.top - tolerance) return "above";
  if (targetRect.top > containerRect.bottom + tolerance) return "below";
  return "visible";
}
export type PromptNeighbors = {
  olderKey: string | null;
  newerKey: string | null;
  unordered: boolean;
};

const OLDER_PROMPT_BOUND = 1;
const NEWER_PROMPT_BOUND = 2;
const UNORDERED_PROMPT_ROW = 4;

function classifyPromptItem(item: RenderItem, prompt: Message): number {
  if (item.type !== "message" && item.type !== "turn_group") return 0;
  let flags = 0;
  const count = item.type === "message" ? 1 : item.messages.length;
  for (let index = 0; index < count; index++) {
    const message = item.type === "message" ? item.message : item.messages[index];
    if (message.id === TASK_DESCRIPTION_SYNTHETIC_ID) continue;
    const order = comparePromptOrder(message, prompt);
    if (order === null) flags |= UNORDERED_PROMPT_ROW;
    else if (order < 0) flags |= OLDER_PROMPT_BOUND;
    else if (order > 0) flags |= NEWER_PROMPT_BOUND;
  }
  return flags;
}

export function findPromptNeighbors(
  items: readonly RenderItem[],
  prompt: Message,
): PromptNeighbors {
  let olderKey: string | null = null;
  let newerKey: string | null = null;
  let unordered = false;
  for (const item of items) {
    const flags = classifyPromptItem(item, prompt);
    if (flags & OLDER_PROMPT_BOUND) olderKey = getItemKey(item);
    if (flags & NEWER_PROMPT_BOUND && !newerKey) newerKey = getItemKey(item);
    if (flags & UNORDERED_PROMPT_ROW) unordered = true;
  }
  return { olderKey, newerKey, unordered };
}

/** Infers an unloaded prompt's position from the rendered rows that bound its slot. */
export function resolveUnloadedPromptEdge(
  container: HTMLElement,
  older: HTMLElement | null,
  newer: HTMLElement | null,
): LastPromptEdge {
  if (!older && !newer) return "visible";
  if (!newer) return "below";
  if (!older) return "above";
  const viewport = container.getBoundingClientRect();
  const olderRect = older.getBoundingClientRect();
  const newerRect = older === newer ? olderRect : newer.getBoundingClientRect();
  const tolerance = 2;
  if (olderRect.bottom < viewport.top - tolerance && newerRect.top > viewport.bottom + tolerance)
    return "visible";
  if (newerRect.bottom < viewport.top - tolerance) return "above";
  if (olderRect.top > viewport.bottom + tolerance) return "below";
  return "visible";
}

/** Derives the anchored bar's visibility and the always-on scroll button's
 * eligibility/direction from the last prompt's edge state. The anchored bar
 * only ever represents "you scrolled past it going down" (`above`) — it
 * must stay closed while the prompt is merely below the viewport because
 * the user hasn't reached it yet (e.g. browsing earlier history). The
 * scroll button instead stays eligible in both out-of-view states, but
 * points toward wherever the prompt actually is. */
export function resolveLastPromptControls(edge: LastPromptEdge): {
  anchoredBarVisible: boolean;
  scrollButtonEligible: boolean;
  scrollDirection: "up" | "down";
} {
  return {
    anchoredBarVisible: edge === "above",
    scrollButtonEligible: edge !== "visible",
    scrollDirection: edge === "below" ? "down" : "up",
  };
}

/** True when `target` sits entirely within `container`'s visible viewport —
 * neither edge clipped above or below. Powers the "scroll to start" button's
 * visibility, which appears as soon as the first prompt is even partially
 * clipped. */
export function isElementFullyVisible(container: HTMLElement, target: HTMLElement): boolean {
  const c = container.getBoundingClientRect();
  const t = target.getBoundingClientRect();
  const tolerance = 0.5;
  return t.top >= c.top - tolerance && t.bottom <= c.bottom + tolerance;
}

/** True when rendered transcript content extends below its viewport. */
export function hasTranscriptContentBelowViewport(params: {
  hasContent: boolean;
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
  tolerance?: number;
}): boolean {
  return (
    params.hasContent &&
    params.scrollHeight - params.scrollTop - params.clientHeight > (params.tolerance ?? 8)
  );
}

/** Pixel offset to reserve at the top of the transcript for the anchored
 * last-prompt bar's pinned overlay, so a scroll-into-view target (namely
 * the unread "New" divider) lands below it instead of underneath it.
 * Clamps an unmeasured/negative height to zero and rounds to whole pixels
 * — callers feed this straight into a CSS `scroll-margin-top`. */
export function anchoredBarScrollOffsetPx(anchoredBarHeight: number | undefined): number {
  return Math.max(0, Math.round(anchoredBarHeight ?? 0));
}

/** Only the latest ordinary agent row in the active turn can be the streaming reply. */
export function getStreamingAgentMessageId(messages: Message[]): string | null {
  const latestUserIndex = findLastUserMessageIndex(messages);
  for (let i = messages.length - 1; i > latestUserIndex; i--) {
    const message = messages[i];
    if (
      message.author_type === "agent" &&
      (message.type === "message" || message.type === "content" || !message.type)
    ) {
      return message.id;
    }
  }
  return null;
}

/** Id of the final turn-group item in the list, or null when there is none. */
export function getLastTurnGroupId(items: RenderItem[]) {
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i];
    if (item.type === "turn_group") return item.id;
  }
  return null;
}

/** Derives the transcript's loading presentation: whether this is the initial
 * load and whether the loading spinner should show (suppressed for CREATED
 * sessions, which are prepare-only, and while the agent is working). */
export function getConversationLoadingState(params: {
  messagesLoading: boolean;
  messagesCount: number;
  isWorking: boolean;
  sessionState?: TaskSessionState | null;
}) {
  const isInitialLoading = params.messagesLoading && params.messagesCount === 0;
  const isNonLoadableSession =
    !params.sessionState ||
    params.sessionState === "CREATED" ||
    params.sessionState === "FAILED" ||
    params.sessionState === "COMPLETED" ||
    params.sessionState === "CANCELLED";
  // CREATED sessions are prepare-only: the agent hasn't been started yet, so
  // there is no conversation to load and the "Start agent" button is the
  // primary CTA. Suppress the spinner unconditionally to avoid a misleading
  // overlay racing with that button (synthetic task-description counts as a
  // message and would otherwise trip the messagesCount > 0 branch).
  if (params.sessionState === "CREATED") {
    return { isInitialLoading, showLoadingState: false };
  }
  return {
    isInitialLoading,
    showLoadingState:
      params.messagesLoading &&
      !params.isWorking &&
      (params.messagesCount > 0 || !isNonLoadableSession),
  };
}

/**
 * Decides whether message-list-native's initial divider-scroll effect may
 * (re-)apply `scrollIntoView` on the divider this render, versus leaving
 * whatever position the reader (or a prior correction) already settled on.
 *
 * True on the very first successful application (didScrollToDivider is
 * false) regardless of the other two gates — that first placement must
 * always happen once a divider target exists. After that, a re-assertion
 * (e.g. the transcript's initial data arriving in more than one wave, which
 * can shift where the divider actually lands) is only allowed while BOTH
 * the reader hasn't interacted yet (isUserScrolling — wheel, touch, or a
 * key press) AND the visit is still within its short settling window since
 * mount. Either gate tripping freezes the position for good: a live
 * message arriving well after the visit has genuinely settled — with no
 * interaction event to catch, e.g. a scrollbar drag — must never yank the
 * reader back to the divider.
 */
export function canReassertDividerScroll(params: {
  hasDividerTarget: boolean;
  didScrollToDivider: boolean;
  isUserScrolling: boolean;
  isWithinSettlingWindow: boolean;
}): boolean {
  if (!params.hasDividerTarget) return false;
  if (!params.didScrollToDivider) return true;
  return !params.isUserScrolling && params.isWithinSettlingWindow;
}

// The chat banner stays visible until the user explicitly dismisses it, even
// after the agent resumes — so the user can read the full error message at
// their own pace. The sidebar icon, by contrast, also auto-hides once the
// agent posts a new message (see agentErrorMessageForTask).
/** Banner showing the session's last agent error, with a dismiss button that
 * persists until the user explicitly dismisses it. Renders nothing when
 * there's no error or it was already dismissed. */
export function LastAgentErrorNotice({
  sessionId,
  error,
}: {
  sessionId: string | null;
  error: LastAgentError | null;
}) {
  const { t } = useTranslation();
  const stamp = error ? lastAgentErrorStamp(error) : "";
  const dismissedStamp = useAppStore((state) =>
    sessionId ? state.dismissedAgentErrors[sessionId] : undefined,
  );
  const dismissAgentError = useAppStore((state) => state.dismissAgentError);
  const setTaskSession = useAppStore((state) => state.setTaskSession);
  const store = useAppStoreApi();

  const dismiss = useCallback(() => {
    if (!sessionId || !stamp) return;
    void dismissLastAgentError(sessionId, stamp)
      .then((resp) => {
        const current = readLastAgentError(
          store.getState().taskSessions.items[sessionId]?.metadata,
        );
        if (current && lastAgentErrorStamp(current) !== stamp) return;
        dismissAgentError(sessionId, stamp);
        setTaskSession(resp.session);
      })
      .catch((err: unknown) => {
        console.error("Failed to dismiss last agent error", err);
      });
  }, [dismissAgentError, sessionId, stamp, setTaskSession, store]);

  if (!error || dismissedStamp === stamp) return null;

  return (
    <div
      data-testid="last-agent-error-notice"
      className="mb-3 rounded-md border border-destructive/25 bg-destructive/10 text-destructive"
      role="alert"
    >
      <div className="flex items-start gap-2 px-3 py-2">
        <IconAlertCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <div className="text-xs font-medium">{t("task:previousAgentError")}</div>
          <pre className="mt-1 max-h-40 overflow-y-auto whitespace-pre-wrap break-words text-[11px] leading-relaxed text-destructive/85">
            {error.message}
          </pre>
          {error.details && (
            <details className="mt-2 min-w-0 text-[11px]" data-testid="last-agent-error-details">
              <summary className="cursor-pointer font-medium">{t("task:technicalDetails")}</summary>
              <pre className="mt-1 max-h-40 overflow-y-auto whitespace-pre-wrap break-words leading-relaxed text-destructive/85">
                {error.details}
              </pre>
            </details>
          )}
          {error.remediationUrl && (
            <div className="mt-1">
              <RemediationLink url={error.remediationUrl} className="text-destructive/85" />
            </div>
          )}
        </div>
        <button
          type="button"
          className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-destructive/10 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          aria-label={t("task:hidePreviousAgentError")}
          onClick={dismiss}
        >
          <IconX className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}

/**
 * Slack-style unread-messages divider: a red rule with a "New" label,
 * positioned by the caller immediately before the first unread render item
 * (see hooks/use-processed-messages.ts's findUnreadDividerItemId).
 */
export function UnreadDivider() {
  const { t } = useTranslation();
  return (
    <div
      data-testid="unread-divider"
      role="separator"
      aria-label={t("task:newMessages")}
      className="relative my-3 flex items-center"
    >
      <div className="h-px flex-1 bg-destructive" />
      <span className="ml-2 shrink-0 text-[10px] font-semibold uppercase tracking-wide text-destructive">
        {t("task:new")}
      </span>
    </div>
  );
}

function SessionHistoryStatus({
  sessionId,
  sessionState,
  historyStatus,
  historyError,
  onRetryHistory,
}: {
  sessionId: string | null;
  sessionState?: TaskSessionState;
  historyStatus: MessageHistoryStatus;
  historyError: unknown;
  onRetryHistory?: () => void;
}) {
  if (!sessionId || sessionState === "CREATED" || historyStatus === "ready" || !onRetryHistory) {
    return null;
  }
  return (
    <SessionHistoryFeedback status={historyStatus} error={historyError} onRetry={onRetryHistory} />
  );
}

/** Transcript status footer: the loading-older indicator, an explicit
 * load-older button, the conversation loading spinner, and the empty-state
 * message when there are no messages. */
// eslint-disable-next-line complexity -- transcript status owns independent loading, pagination, and recovery states.
export function MessageListStatus({
  isLoadingMore,
  hasMore,
  showLoadingState,
  messagesLoading,
  isInitialLoading,
  messagesCount,
  onLoadMore,
  showRecovery = false,
  sessionId = null,
  sessionState,
  historyStatus = "ready",
  historyError = null,
  onRetryHistory,
}: {
  isLoadingMore: boolean;
  hasMore: boolean;
  showLoadingState: boolean;
  messagesLoading: boolean;
  isInitialLoading: boolean;
  messagesCount: number;
  /**
   * Explicitly load the previous page of older messages. Rendered as a button so
   * older history is always reachable even when the scroll-up IntersectionObserver
   * fails to re-arm (e.g. pinned at the very top with the sentinel always in view).
   */
  onLoadMore?: () => void;
  /** Shows the explicit control only after a recoverable pagination failure. */
  showRecovery?: boolean;
  sessionId?: string | null;
  sessionState?: TaskSessionState;
  historyStatus?: MessageHistoryStatus;
  historyError?: unknown;
  onRetryHistory?: () => void;
}) {
  const { t } = useTranslation();
  const { isFinePointer } = useResponsiveBreakpoint();
  return (
    <>
      {isLoadingMore && hasMore && (
        <div className="text-center text-xs text-muted-foreground py-2">
          {t("task:loadingOlderMessages")}
        </div>
      )}
      {hasMore && !isLoadingMore && showRecovery && onLoadMore && (
        <div className="flex justify-center py-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className={`cursor-pointer text-xs text-muted-foreground ${isFinePointer ? "" : "min-h-11"}`}
            data-testid="load-older-messages"
            onClick={onLoadMore}
          >
            {t("task:loadOlderMessages")}
          </Button>
        </div>
      )}
      <SessionHistoryStatus
        sessionId={sessionId}
        sessionState={sessionState}
        historyStatus={historyStatus}
        historyError={historyError}
        onRetryHistory={onRetryHistory}
      />
      {showLoadingState && historyStatus === "ready" && (
        <div
          className="flex items-center justify-center py-8 text-muted-foreground"
          data-testid="conversation-loading-state"
        >
          <GridSpinner className="text-primary mr-2" />
          <span>{t("task:loadingConversation")}</span>
        </div>
      )}
      {!messagesLoading &&
        !isInitialLoading &&
        messagesCount === 0 &&
        historyStatus === "ready" && (
          <div className="flex items-center justify-center py-8 text-muted-foreground">
            <span>{t("task:noMessagesYetStartTheConversation")}</span>
          </div>
        )}
    </>
  );
}

export const MessageItem = memo(function MessageItem({
  item,
  sessionId,
  permissionsByToolCallId,
  childrenByParentToolCallId,
  taskId,
  worktreePath,
  onOpenFile,
  isTranscriptTailGroup,
  activeTurnId,
  streamingMessageId,
  onScrollToMessage,
}: {
  item: RenderItem;
  sessionId: string | null;
  permissionsByToolCallId: Map<string, Message>;
  childrenByParentToolCallId: Map<string, Message[]>;
  taskId?: string;
  worktreePath?: string;
  onOpenFile?: (path: string, repo?: string) => void;
  isTranscriptTailGroup: boolean;
  activeTurnId?: string | null;
  streamingMessageId?: string | null;
  onScrollToMessage: (id: string) => void;
}) {
  if (item.type === "prepare_progress") {
    return <PrepareProgress sessionId={item.sessionId} />;
  }
  if (item.type === "agent_error_notice") {
    return <LastAgentErrorNotice sessionId={item.sessionId} error={item.error} />;
  }
  if (item.type === "turn_group" && item.activityChip) {
    return (
      <ActivityChip
        group={item}
        chip={item.activityChip}
        sessionId={sessionId}
        permissionsByToolCallId={permissionsByToolCallId}
        childrenByParentToolCallId={childrenByParentToolCallId}
        taskId={taskId}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile}
        streamingMessageId={streamingMessageId}
        onScrollToMessage={onScrollToMessage}
      />
    );
  }
  if (item.type === "turn_group") {
    const isContainingTurnActive = Boolean(activeTurnId && item.turnId === activeTurnId);
    return (
      <TurnGroupMessage
        group={item}
        sessionId={sessionId}
        permissionsByToolCallId={permissionsByToolCallId}
        childrenByParentToolCallId={childrenByParentToolCallId}
        taskId={taskId}
        worktreePath={worktreePath}
        onOpenFile={onOpenFile}
        isTranscriptTailGroup={isTranscriptTailGroup}
        isTurnActive={isContainingTurnActive}
        streamingMessageId={streamingMessageId}
        onScrollToMessage={onScrollToMessage}
      />
    );
  }
  const isContainingTurnActive = Boolean(activeTurnId && item.message.turn_id === activeTurnId);
  return (
    <MessageRenderer
      comment={item.message}
      isTaskDescription={item.message.id === "task-description"}
      taskId={taskId}
      permissionsByToolCallId={permissionsByToolCallId}
      childrenByParentToolCallId={childrenByParentToolCallId}
      worktreePath={worktreePath}
      sessionId={sessionId ?? undefined}
      isTurnActive={isContainingTurnActive && item.message.id === streamingMessageId}
      isContainingTurnActive={isContainingTurnActive}
      onOpenFile={onOpenFile}
      onScrollToMessage={onScrollToMessage}
    />
  );
});
