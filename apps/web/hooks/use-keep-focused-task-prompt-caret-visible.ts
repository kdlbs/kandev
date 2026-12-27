import { useLayoutEffect } from "react";
import type { VisualViewportOffset } from "@/hooks/use-visual-viewport-offset";

function readFocusedCaretRect(prompt: HTMLElement): DOMRect | null {
  const selection = window.getSelection();
  if (!selection?.focusNode || !prompt.contains(selection.focusNode)) return null;

  const range = document.createRange();
  range.setStart(selection.focusNode, selection.focusOffset);
  range.collapse(true);
  let rect = range.getBoundingClientRect();
  if (rect.height > 0) return rect;

  if (selection.focusNode.nodeType !== Node.TEXT_NODE) return null;
  const textLength = selection.focusNode.textContent?.length ?? 0;
  if (textLength === 0) return null;

  const offset = Math.min(selection.focusOffset, textLength);
  const start = Math.max(0, offset - 1);
  range.setStart(selection.focusNode, start);
  range.setEnd(selection.focusNode, Math.min(textLength, start + 1));
  rect = range.getBoundingClientRect();
  return rect.height > 0 ? rect : null;
}

function keepCaretInsideBody(prompt: HTMLElement, body: HTMLElement) {
  const bodyRect = body.getBoundingClientRect();
  const caretRect = readFocusedCaretRect(prompt) ?? prompt.getBoundingClientRect();
  const inset = 8;
  if (caretRect.bottom > bodyRect.bottom - inset) {
    body.scrollTop += Math.ceil(caretRect.bottom - bodyRect.bottom + inset);
  } else if (caretRect.top < bodyRect.top + inset) {
    body.scrollTop = Math.max(0, body.scrollTop - Math.ceil(bodyRect.top - caretRect.top + inset));
  }
}

export function useKeepFocusedTaskPromptCaretVisible(
  enabled: boolean,
  viewport: Pick<VisualViewportOffset, "viewportHeight" | "viewportTop">,
  bodyRef: { readonly current: HTMLElement | null },
) {
  useLayoutEffect(() => {
    const body = enabled ? bodyRef.current : null;
    if (!body) return;

    let firstFrame = 0;
    let secondFrame = 0;
    const scheduleAdjustment = () => {
      cancelAnimationFrame(firstFrame);
      cancelAnimationFrame(secondFrame);
      firstFrame = requestAnimationFrame(() => {
        secondFrame = requestAnimationFrame(() => {
          const activeElement = document.activeElement;
          if (activeElement instanceof HTMLElement && body.contains(activeElement)) {
            keepCaretInsideBody(activeElement, body);
          }
        });
      });
    };

    const resizeObserver = new ResizeObserver(scheduleAdjustment);
    resizeObserver.observe(body);
    let observedPrompt: HTMLElement | null = null;
    const updateFocusedPrompt = () => {
      const activeElement = document.activeElement;
      const focusedPrompt =
        activeElement instanceof HTMLElement && body.contains(activeElement) ? activeElement : null;
      if (focusedPrompt !== observedPrompt) {
        if (observedPrompt) resizeObserver.unobserve(observedPrompt);
        observedPrompt = focusedPrompt;
        if (observedPrompt) resizeObserver.observe(observedPrompt);
      }
      if (focusedPrompt) scheduleAdjustment();
    };
    body.addEventListener("focusin", updateFocusedPrompt);
    body.addEventListener("focusout", updateFocusedPrompt);
    updateFocusedPrompt();

    return () => {
      body.removeEventListener("focusin", updateFocusedPrompt);
      body.removeEventListener("focusout", updateFocusedPrompt);
      resizeObserver.disconnect();
      cancelAnimationFrame(firstFrame);
      cancelAnimationFrame(secondFrame);
    };
  }, [bodyRef, enabled, viewport.viewportHeight, viewport.viewportTop]);
}
