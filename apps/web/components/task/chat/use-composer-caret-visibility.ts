import { useLayoutEffect, type RefObject } from "react";

export function getCaretScrollAdjustment(
  caretTop: number,
  caretBottom: number,
  viewportTop: number,
  viewportBottom: number,
): number {
  if (caretTop < viewportTop) return caretTop - viewportTop;
  if (caretBottom > viewportBottom) return caretBottom - viewportBottom;
  return 0;
}

export function useComposerCaretVisibility(
  fieldRef: RefObject<HTMLElement | null>,
  enabled: boolean,
) {
  useLayoutEffect(() => {
    const field = fieldRef.current;
    const editor = field?.querySelector<HTMLElement>(".tiptap.ProseMirror");
    if (!enabled || !field || !editor) return;

    let layoutFrame = 0;
    let checkFrame = 0;
    const keepCaretVisible = () => {
      checkFrame = 0;
      const selection = editor.ownerDocument.getSelection();
      if (!selection?.rangeCount || !editor.contains(selection.anchorNode)) return;
      const caret = selection.getRangeAt(0).cloneRange();
      caret.collapse(false);
      const caretRect = caret.getBoundingClientRect();
      const editorRect = editor.getBoundingClientRect();
      const adjustment = getCaretScrollAdjustment(
        caretRect.top,
        caretRect.bottom,
        editorRect.top,
        editorRect.bottom,
      );
      if (adjustment) editor.scrollTop += adjustment;
    };
    const scheduleCaretCheck = () => {
      if (layoutFrame || checkFrame) return;
      layoutFrame = requestAnimationFrame(() => {
        layoutFrame = 0;
        checkFrame = requestAnimationFrame(keepCaretVisible);
      });
    };

    const viewport = window.visualViewport;
    const resizeObserver = new ResizeObserver(scheduleCaretCheck);
    resizeObserver.observe(field);
    resizeObserver.observe(editor);
    const mutationObserver = new MutationObserver(scheduleCaretCheck);
    mutationObserver.observe(editor, { childList: true, characterData: true, subtree: true });
    editor.addEventListener("focus", scheduleCaretCheck);
    editor.addEventListener("input", scheduleCaretCheck);
    editor.addEventListener("keyup", scheduleCaretCheck);
    editor.ownerDocument.addEventListener("selectionchange", scheduleCaretCheck);
    viewport?.addEventListener("resize", scheduleCaretCheck);
    viewport?.addEventListener("scroll", scheduleCaretCheck);
    scheduleCaretCheck();

    return () => {
      if (layoutFrame) cancelAnimationFrame(layoutFrame);
      if (checkFrame) cancelAnimationFrame(checkFrame);
      resizeObserver.disconnect();
      mutationObserver.disconnect();
      editor.removeEventListener("focus", scheduleCaretCheck);
      editor.removeEventListener("input", scheduleCaretCheck);
      editor.removeEventListener("keyup", scheduleCaretCheck);
      editor.ownerDocument.removeEventListener("selectionchange", scheduleCaretCheck);
      viewport?.removeEventListener("resize", scheduleCaretCheck);
      viewport?.removeEventListener("scroll", scheduleCaretCheck);
    };
  }, [enabled, fieldRef]);
}
