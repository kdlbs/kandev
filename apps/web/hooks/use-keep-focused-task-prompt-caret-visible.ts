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
) {
  useLayoutEffect(() => {
    if (!enabled) return;
    const prompt = document.querySelector<HTMLElement>(
      '[data-testid="create-task-dialog"] [data-testid="task-description-input"]',
    );
    const body = prompt?.closest<HTMLElement>('[data-testid="task-create-form-body"]');
    if (!prompt || !body || document.activeElement !== prompt) return;

    let firstFrame = 0;
    let secondFrame = 0;
    const scheduleAdjustment = () => {
      cancelAnimationFrame(firstFrame);
      cancelAnimationFrame(secondFrame);
      firstFrame = requestAnimationFrame(() => {
        secondFrame = requestAnimationFrame(() => keepCaretInsideBody(prompt, body));
      });
    };

    const resizeObserver = new ResizeObserver(scheduleAdjustment);
    resizeObserver.observe(body);
    resizeObserver.observe(prompt);
    scheduleAdjustment();

    return () => {
      resizeObserver.disconnect();
      cancelAnimationFrame(firstFrame);
      cancelAnimationFrame(secondFrame);
    };
  }, [enabled, viewport.viewportHeight, viewport.viewportTop]);
}
