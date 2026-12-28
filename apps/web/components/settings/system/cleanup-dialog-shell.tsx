"use client";

import { useRef, type ReactNode, type RefObject } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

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

function focusMobileDrawerTitle(
  content: HTMLElement,
  body: HTMLDivElement | null,
  title: HTMLHeadingElement | null,
) {
  const focusHeading = () => {
    content.scrollTop = 0;
    body?.scrollTo({ top: 0 });
    title?.focus({ preventScroll: true });
  };
  focusHeading();
  window.requestAnimationFrame(focusHeading);
}

export function CleanupDialogShell({
  open,
  onOpenChange,
  title,
  description,
  testIdBase,
  children,
  footer,
  desktopClassName,
  returnFocusRef,
}: CleanupDialogShellProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const openerRef = useRef<HTMLElement | null>(null);
  const mobileTitleRef = useRef<HTMLHeadingElement | null>(null);
  const mobileBodyRef = useRef<HTMLDivElement | null>(null);
  const rememberOpener = () => {
    if (openerRef.current) return;
    if (returnFocusRef?.current) {
      openerRef.current = returnFocusRef.current;
      return;
    }
    const active = typeof document === "undefined" ? null : document.activeElement;
    if (active instanceof HTMLElement && active !== document.body) openerRef.current = active;
  };
  const restoreOpener = (event: Event) => {
    const target = returnFocusRef?.current ?? openerRef.current;
    openerRef.current = null;
    if (!target || !target.isConnected) return;
    if (target.hasAttribute("disabled") || target.getAttribute("aria-disabled") === "true") return;
    event.preventDefault();
    target.focus();
  };
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerContent
          data-testid={`${testIdBase}-drawer`}
          className="h-[min(90dvh,760px)] max-h-[calc(100dvh-16px-env(safe-area-inset-bottom,0px))] min-w-0 !overflow-hidden p-0"
          onOpenAutoFocus={(event) => {
            rememberOpener();
            event.preventDefault();
            focusMobileDrawerTitle(
              event.currentTarget as HTMLElement,
              mobileBodyRef.current,
              mobileTitleRef.current,
            );
          }}
          onCloseAutoFocus={restoreOpener}
        >
          <DrawerHeader className="sticky top-0 z-10 shrink-0 border-b bg-background px-4 py-3 text-left">
            <DrawerTitle ref={mobileTitleRef} tabIndex={-1} className="text-base">
              {title}
            </DrawerTitle>
            {description && (
              <DrawerDescription className="break-words text-xs">{description}</DrawerDescription>
            )}
          </DrawerHeader>
          <div
            ref={mobileBodyRef}
            className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4"
          >
            {children}
          </div>
          {footer && (
            <div className="sticky bottom-0 z-10 shrink-0 border-t bg-background px-4 py-3 pb-[calc(0.75rem+env(safe-area-inset-bottom,0px))]">
              {footer}
            </div>
          )}
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid={`${testIdBase}-dialog`}
        onOpenAutoFocus={rememberOpener}
        onCloseAutoFocus={restoreOpener}
        className={`flex max-h-[88dvh] w-[calc(100vw-2rem)] max-w-[calc(100vw-2rem)] min-w-0 flex-col overflow-hidden p-0 ${desktopClassName ?? "sm:max-w-2xl"}`}
      >
        <DialogHeader className="shrink-0 border-b px-4 py-3 pr-12 text-left">
          <DialogTitle className="text-base">{title}</DialogTitle>
          {description && (
            <DialogDescription className="break-words text-xs">{description}</DialogDescription>
          )}
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 py-4">
          {children}
        </div>
        {footer && (
          <DialogFooter className="shrink-0 border-t px-4 py-3 pb-[calc(0.75rem+env(safe-area-inset-bottom,0px))] sm:pb-3">
            {footer}
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  );
}
