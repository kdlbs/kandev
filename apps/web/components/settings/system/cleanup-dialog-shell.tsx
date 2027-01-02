"use client";

import type { ReactNode, RefObject } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { SettingsDialog } from "@/components/settings/settings-dialog";

export type CleanupDialogShellProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  testIdBase: string;
  children: ReactNode;
  footer?: ReactNode;
  desktopClassName?: string;
  returnFocusRef?: RefObject<HTMLElement | null>;
};

export function CleanupDialogShell({
  open,
  onOpenChange,
  title,
  description,
  testIdBase,
  children,
  footer,
  returnFocusRef,
}: CleanupDialogShellProps) {
  const { isMobile } = useResponsiveBreakpoint();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      size="wide"
      focusTitleOnPhone
      contentTestId={`${testIdBase}-${isMobile ? "drawer" : "dialog"}`}
      footer={footer}
      getReturnFocus={() => returnFocusRef?.current ?? null}
    >
      {children}
    </SettingsDialog>
  );
}
