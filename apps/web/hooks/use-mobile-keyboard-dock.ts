import type { CSSProperties } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";

const MOBILE_CHAT_AREA_BOTTOM_PADDING = "0.5rem";

export function useMobileKeyboardDockStyle(): CSSProperties | undefined {
  const { isMobile } = useResponsiveBreakpoint();
  const viewport = useVisualViewportOffset();
  if (!isMobile || !viewport.keyboardOpen) return undefined;

  return {
    position: "fixed",
    left: 0,
    right: 0,
    bottom: `calc(${viewport.bottomOffset}px + ${MOBILE_CHAT_AREA_BOTTOM_PADDING})`,
    zIndex: 40,
  };
}
