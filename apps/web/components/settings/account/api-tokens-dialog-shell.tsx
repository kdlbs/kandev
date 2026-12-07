"use client";

import type { ReactNode, RefObject } from "react";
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
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";
import { SettingsErrorText } from "@/components/settings/settings-typography";

export function TokenDialogShell({
  open,
  onOpenChange,
  isMobile,
  focusReturnRef,
  title,
  description,
  error,
  busy,
  body,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
  title: string;
  description: string;
  error: string | null;
  busy: boolean;
  body: ReactNode;
  footer: ReactNode;
}) {
  const returnFocus = createFocusReturnHandler(focusReturnRef);
  const errorMessage = error && (
    <SettingsErrorText
      className={isMobile ? "shrink-0 px-4" : "shrink-0"}
      data-testid="api-tokens-mint-error"
    >
      {error}
    </SettingsErrorText>
  );
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange} dismissible={!busy}>
        <DrawerContent
          data-testid="api-tokens-mint-dialog"
          className="flex max-h-[100dvh] flex-col"
          onCloseAutoFocus={returnFocus}
        >
          <DrawerHeader className="shrink-0 px-4 py-3 text-left">
            <DrawerTitle>{title}</DrawerTitle>
            <DrawerDescription>{description}</DrawerDescription>
          </DrawerHeader>
          <div
            className="min-h-0 flex-1 overflow-y-auto px-4 py-2"
            data-testid="api-tokens-mint-scroll-body"
          >
            {body}
          </div>
          {errorMessage}
          <DrawerFooter className="shrink-0 flex-row justify-end pb-[calc(1rem+env(safe-area-inset-bottom))]">
            {footer}
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="api-tokens-mint-dialog"
        className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden"
        showCloseButton={!busy}
        onCloseAutoFocus={returnFocus}
      >
        <DialogHeader className="shrink-0">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <div
          className="-m-1 min-h-0 overflow-y-auto overscroll-contain p-1"
          data-testid="api-tokens-mint-scroll-body"
        >
          {body}
        </div>
        {errorMessage}
        <DialogFooter className="shrink-0">{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
