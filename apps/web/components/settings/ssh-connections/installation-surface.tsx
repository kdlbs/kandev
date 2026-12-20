"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@kandev/ui/dialog";
import { Drawer, DrawerContent, DrawerDescription, DrawerTitle } from "@kandev/ui/drawer";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";

export function InstallationSurface({
  account,
  children,
  onClose,
  onRestoreFocus,
}: {
  account: string;
  children: ReactNode;
  onClose: () => void;
  onRestoreFocus: () => void;
}) {
  const { t } = useTranslation();
  const touch = useTouchDrawer();
  const Title = touch ? DrawerTitle : DialogTitle;
  const Description = touch ? DrawerDescription : DialogDescription;
  const changeOpen = (open: boolean) => {
    if (!open) onClose();
  };
  const restoreFocus = (event: Event) => {
    event.preventDefault();
    onRestoreFocus();
  };
  const content = (
    <div className="flex min-h-0 flex-col overflow-hidden px-1">
      <header className="flex shrink-0 items-start justify-between gap-3 border-b px-4 py-3 md:px-5">
        <div className="min-w-0">
          <Title>{t("settings:sshManager.ui.installKey")}</Title>
          <Description className="mt-1 break-all">{account}</Description>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="max-md:size-11 [@media(pointer:coarse)]:size-11"
          onClick={onClose}
          aria-label={t("settings:sshManager.ui.cancelInstall")}
        >
          <IconX aria-hidden />
        </Button>
      </header>
      <div className="min-h-0 overflow-y-auto overscroll-contain px-4 py-4 pb-[max(1rem,env(safe-area-inset-bottom))] md:px-5">
        {children}
      </div>
    </div>
  );
  if (touch) {
    return (
      <Drawer open onOpenChange={changeOpen} autoFocus>
        <DrawerContent
          onCloseAutoFocus={restoreFocus}
          className="max-h-[92dvh] motion-reduce:transition-none data-[vaul-drawer-direction=bottom]:max-h-[92dvh]"
        >
          {content}
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open onOpenChange={changeOpen}>
      <DialogContent
        onCloseAutoFocus={restoreFocus}
        showCloseButton={false}
        enterConfirms={false}
        overlayClassName="motion-reduce:animate-none"
        className="flex max-h-[90dvh] flex-col gap-0 overflow-hidden p-0 motion-reduce:animate-none sm:max-w-[34rem]"
      >
        {content}
      </DialogContent>
    </Dialog>
  );
}
