"use client";

import type { ReactElement, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { SubscriptionsMobileArea } from "./subscriptions-mobile-area";

const TITLE_KEY = "task:subscriptions.title";

type SummarySurfaceProps = {
  touch: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus: (event: Event) => void;
  trigger: ReactElement;
  children: ReactNode;
};

export function WatchSummarySurface({
  touch,
  open,
  onOpenChange,
  onCloseAutoFocus,
  trigger,
  children,
}: SummarySurfaceProps) {
  const { t } = useTranslation();
  if (touch)
    return (
      <Drawer autoFocus open={open} onOpenChange={onOpenChange}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent
          data-testid="subscription-watch-drawer"
          className="max-h-[min(75dvh,calc(100dvh-env(safe-area-inset-bottom)))]"
          onCloseAutoFocus={onCloseAutoFocus}
        >
          <DrawerHeader className="sr-only">
            <DrawerTitle>{t(TITLE_KEY)}</DrawerTitle>
            <DrawerDescription>{t(TITLE_KEY)}</DrawerDescription>
          </DrawerHeader>
          {children}
        </DrawerContent>
      </Drawer>
    );
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        data-testid="subscription-watch-popover"
        side="top"
        align="start"
        sideOffset={6}
        collisionPadding={8}
        className="w-96 max-w-[calc(100vw-1rem)] gap-0 p-0 shadow-lg"
        onCloseAutoFocus={onCloseAutoFocus}
      >
        {children}
      </PopoverContent>
    </Popover>
  );
}

export function WatchInspectionDrawer({
  taskId,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: {
  taskId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCloseAutoFocus: (event: Event) => void;
}) {
  const { t } = useTranslation();
  return (
    <Drawer autoFocus open={open} onOpenChange={onOpenChange}>
      <DrawerContent
        style={{ height: "100dvh", maxHeight: "100dvh", marginTop: 0 }}
        className="pb-[env(safe-area-inset-bottom)]"
        onCloseAutoFocus={onCloseAutoFocus}
      >
        <DrawerHeader className="sr-only">
          <DrawerTitle>{t(TITLE_KEY)}</DrawerTitle>
          <DrawerDescription>{t(TITLE_KEY)}</DrawerDescription>
        </DrawerHeader>
        <SubscriptionsMobileArea taskId={taskId} onClose={() => onOpenChange(false)} />
      </DrawerContent>
    </Drawer>
  );
}
