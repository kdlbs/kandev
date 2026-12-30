import type { VisualViewportOffset } from "@/hooks/use-visual-viewport-offset";

const COMPACT_PHONE_VIEWPORT_HEIGHT = 1000;

export function shouldUseCompactPhoneViewport(isMobile: boolean, viewportHeight: number) {
  return isMobile && viewportHeight > 0 && viewportHeight < COMPACT_PHONE_VIEWPORT_HEIGHT;
}

export function taskCreateDialogViewportStyle(viewport: VisualViewportOffset) {
  if (!viewport.keyboardOpen) return undefined;
  return {
    top: `${viewport.viewportTop}px`,
    height: `${viewport.viewportHeight}px`,
    left: "50%",
    right: "auto",
    bottom: "auto",
    margin: 0,
    translate: "-50% 0",
  };
}
