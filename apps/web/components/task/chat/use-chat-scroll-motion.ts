import { useCallback, useLayoutEffect, useRef, type RefObject } from "react";
import {
  createChatScrollMotion,
  listenForScrollIntent,
  type ScrollMotion,
} from "./chat-scroll-motion";
export type ChatScrollMotionOptions = {
  scrollRef: RefObject<HTMLDivElement | null>;
  motionEnabled: boolean;
  enabled: boolean;
  isVisible: boolean;
  sessionId: string | null;
  isNearBottomRef: RefObject<boolean>;
  preserveLatestResponseOnResize?: boolean;
  isBlocked: () => boolean;
  instant: (element: HTMLElement) => void;
  onUserScrollIntent?: () => void;
};

function useInspectionPause(
  latest: RefObject<ChatScrollMotionOptions>,
  driver: RefObject<ScrollMotion | null>,
  pendingResize: RefObject<boolean>,
  userReading: RefObject<boolean>,
) {
  const { scrollRef, sessionId, isNearBottomRef } = latest.current;
  const inspecting = useRef(false);
  const pauseForInspection = useCallback(() => {
    const value = latest.current;
    const element = value.scrollRef.current;
    if (!element || !value.enabled || !value.isVisible) return;
    driver.current?.cancel();
    pendingResize.current = false;
    userReading.current = true;
    value.isNearBottomRef.current = false;
    inspecting.current = true;
    // The browser can pin the bottom sentinel independently of resize follow.
    element.style.overflowAnchor = "none";
    value.onUserScrollIntent?.();
  }, [latest, driver, pendingResize, userReading]);

  const release = useCallback(
    (element: HTMLElement) => {
      inspecting.current = false;
      element.style.removeProperty("overflow-anchor");
      userReading.current = false;
    },
    [userReading],
  );
  const releaseAtBottom = useCallback(
    (scroll?: Event) => {
      const element = scrollRef.current;
      if (!inspecting.current || !element || !element.clientHeight) return;
      // A fitting placeholder does not predict the size of the first response.
      if (!scroll && element.querySelector("[data-pending-activity-output]")) return;
      if (element.scrollHeight - element.scrollTop - element.clientHeight < 3) {
        release(element);
        isNearBottomRef.current = true;
      }
    },
    [scrollRef, release, isNearBottomRef],
  );
  useLayoutEffect(() => {
    const element = scrollRef.current;
    // Inspection belongs to the session across auto-scroll preference changes.
    if (!element) return;
    // An equal-height output can replace the placeholder without a resize.
    const settlement = new MutationObserver(() => releaseAtBottom());
    settlement.observe(element, {
      subtree: true,
      attributeFilter: ["data-pending-activity-output"],
    });
    element.addEventListener("scroll", releaseAtBottom);
    return () => {
      settlement.disconnect();
      element.removeEventListener("scroll", releaseAtBottom);
      if (inspecting.current) release(element);
    };
  }, [scrollRef, sessionId, releaseAtBottom, release]);
  return { pauseForInspection, releaseAtBottom };
}

export function useChatScrollMotion(options: ChatScrollMotionOptions) {
  const latest = useRef(options);
  latest.current = options;
  const driver = useRef<ScrollMotion | null>(null);
  const userReading = useRef(false);
  const pendingResize = useRef(false);
  const { pauseForInspection, releaseAtBottom } = useInspectionPause(
    latest,
    driver,
    pendingResize,
    userReading,
  );
  const canFollow = useCallback(() => {
    const value = latest.current;
    return value.enabled && value.isVisible && !value.isBlocked() && value.isNearBottomRef.current;
  }, []);
  const followPendingResize = useCallback(() => {
    const value = latest.current;
    const element = value.scrollRef.current;
    if (!element || !pendingResize.current) return;
    if (value.preserveLatestResponseOnResize) {
      pendingResize.current = false;
      return;
    }
    if (!value.enabled || !value.isVisible || !value.isNearBottomRef.current) {
      pendingResize.current = false;
      return;
    }
    if (!canFollow()) return;
    pendingResize.current = false;
    if (driver.current) driver.current.request();
    else value.instant(element);
  }, [canFollow]);
  const requestResizeFollow = useCallback(() => {
    pendingResize.current = true;
    followPendingResize();
  }, [followPendingResize]);
  // Loading can release its scroll guard without another content resize.
  useLayoutEffect(followPendingResize);
  useLayoutEffect(() => {
    const element = options.scrollRef.current;
    if (!element || !options.enabled || !options.isVisible) return;
    const onUserScrollIntent = () => {
      userReading.current = true;
      latest.current.isNearBottomRef.current = false;
      latest.current.onUserScrollIntent?.();
    };
    let motion: ScrollMotion | null = null;
    let removeIntentListener = () => {};
    if (options.motionEnabled) {
      motion = createChatScrollMotion(element, canFollow, onUserScrollIntent);
      driver.current = motion;
    } else {
      removeIntentListener = listenForScrollIntent(element, onUserScrollIntent);
    }
    const observer = new ResizeObserver(() => {
      // Collapse can reach the bottom without emitting a scroll event.
      releaseAtBottom();
      pendingResize.current = true;
      followPendingResize();
    });
    const content = element.querySelector("[data-chat-content]");
    if (content) observer.observe(content);
    return () => {
      const settle = Boolean(motion?.isRunning() && !latest.current.motionEnabled && canFollow());
      observer.disconnect();
      pendingResize.current = false;
      removeIntentListener();
      motion?.dispose();
      if (driver.current === motion) driver.current = null;
      if (settle) latest.current.instant(element);
    };
  }, [
    options.scrollRef,
    options.motionEnabled,
    options.enabled,
    options.isVisible,
    options.sessionId,
    canFollow,
    followPendingResize,
    releaseAtBottom,
  ]);
  const followBottom = useCallback(() => {
    const value = latest.current;
    const element = value.scrollRef.current;
    if (!element || !value.enabled || !value.isVisible || value.isBlocked()) return;
    userReading.current = false;
    value.isNearBottomRef.current = true;
    if (driver.current) driver.current.request();
    else value.instant(element);
  }, []);
  const cancel = useCallback(() => driver.current?.cancel(), []);
  const isAnimating = useCallback(() => driver.current?.isRunning() ?? false, []);
  return {
    pauseForInspection,
    followBottom,
    requestResizeFollow,
    cancel,
    isAnimating,
    userReading,
  };
}
