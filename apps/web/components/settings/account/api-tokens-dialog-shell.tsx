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

export function TokenDialogShell({
  open,
  onOpenChange,
  isMobile,
  focusReturnRef,
  title,
  description,
  body,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
  title: string;
  description: string;
  body: ReactNode;
  footer: ReactNode;
}) {
  const returnFocus = createFocusReturnHandler(focusReturnRef);
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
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
        <DialogFooter className="shrink-0">{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
