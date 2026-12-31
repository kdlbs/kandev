import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

/** True when buttons and rows should meet the 44px touch target minimum. */
export function useTouchTargets(): boolean {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  return isMobile || !isFinePointer;
}
