"use client";

import { createContext, useContext } from "react";
import type { ResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

export function shouldUseCompactTaskChrome(breakpoint: ResponsiveBreakpoint): boolean {
  return breakpoint.isMobile || breakpoint.isTablet;
}

export function useCompactTaskChrome(): boolean {
  return shouldUseCompactTaskChrome(useResponsiveBreakpoint());
}

export function shouldUseTouchDrawer(breakpoint: ResponsiveBreakpoint): boolean {
  return !breakpoint.isFinePointer;
}

// Nested pickers must stay above the parent drawer even with a fine pointer.
export const TaskPickerDrawerContext = createContext(false);

export function useTouchDrawer(): boolean {
  const insideDrawer = useContext(TaskPickerDrawerContext);
  return shouldUseTouchDrawer(useResponsiveBreakpoint()) || insideDrawer;
}
