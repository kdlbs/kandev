import type { RefObject } from "react";

export type QuickChatLauncherFocusOptions = {
  silent?: boolean;
  returnFocusRef?: RefObject<HTMLElement | null>;
};

let launcherFocus: HTMLElement | null = null;
let launcherFocusShouldBeSilent = false;
type LauncherHandlers = {
  close: () => void;
  resetPendingStarts: () => void;
};
let launcherHandlers: LauncherHandlers | null = null;
const SILENT_FOCUS_ATTRIBUTE = "data-quick-chat-silent-focus";

function markFocusAsSilent(element: HTMLElement): void {
  element.setAttribute(SILENT_FOCUS_ATTRIBUTE, "true");
  element.addEventListener("blur", () => element.removeAttribute(SILENT_FOCUS_ATTRIBUTE), {
    once: true,
  });
}

/** Records the control that opened the shared Quick Chat surface. */
export function captureQuickChatLauncherFocus(options: QuickChatLauncherFocusOptions = {}): void {
  launcherFocusShouldBeSilent = false;
  if (typeof document === "undefined") return;
  launcherFocus =
    options.returnFocusRef?.current ??
    (document.activeElement instanceof HTMLElement ? document.activeElement : null);
  launcherFocusShouldBeSilent = options.silent ?? true;
}

/** Restores launcher focus after the shared dialog has finished closing. */
export function restoreQuickChatLauncherFocus(): void {
  const element = launcherFocus;
  const shouldSilenceFocus = launcherFocusShouldBeSilent;
  launcherFocus = null;
  launcherFocusShouldBeSilent = false;
  if (!element) return;
  requestAnimationFrame(() => {
    if (!element.isConnected) return;
    if (shouldSilenceFocus) markFocusAsSilent(element);
    element.focus();
  });
}

/** Global launchers share the mounted modal's selection and close lifecycle. */
export function registerQuickChatLauncherHandlers(handlers: LauncherHandlers): () => void {
  launcherHandlers = handlers;
  return () => {
    if (launcherHandlers === handlers) launcherHandlers = null;
  };
}

export function supersedeQuickChatStarts(): void {
  launcherHandlers?.resetPendingStarts();
}

export function requestQuickChatClose(): boolean {
  if (!launcherHandlers) return false;
  launcherHandlers.close();
  return true;
}
