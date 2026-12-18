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
export function useChatScrollMotion(options: ChatScrollMotionOptions) {
  const latest = useRef(options);
  latest.current = options;
  const driver = useRef<ScrollMotion | null>(null);
  const userReading = useRef(false);
  const pendingResize = useRef(false);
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
  return { followBottom, requestResizeFollow, cancel, isAnimating, userReading };
}
