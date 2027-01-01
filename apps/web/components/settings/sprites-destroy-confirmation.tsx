"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { ActionConfirmPopover } from "@/components/confirmation/action-confirm-popover";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import { settingsActionClassName } from "./settings-control";

export type SpritesDestroyConfirmationProps = {
  names: string[];
  bulk: boolean;
  inUseCount: number;
  open: boolean;
  anchorRef: RefObject<HTMLElement | null>;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  onConfirm: () => void | Promise<void>;
};

/** Uses the row action as the desktop anchor and the shared phone drawer surface. */
export function SpritesDestroyConfirmation({
  names,
  bulk,
  inUseCount,
  open,
  anchorRef,
  onOpenChange,
  onCancel,
  onConfirm,
}: SpritesDestroyConfirmationProps) {
  const { t } = useTranslation();
  const isBulk = bulk;
  const title = t(isBulk ? "settings:destroyAllSpritesTitle" : "settings:destroySpriteTitle");
  const description = t("settings:spritesDestroyWarning", {
    inUse: inUseCount,
    count: names.length,
  });
  const confirmLabel = isBulk
    ? t("settings:destroySpritesCount", { count: names.length })
    : t("settings:destroySprite");
  const confirmAriaLabel = isBulk
    ? t("settings:destroySpritesCount", { count: names.length })
    : t("settings:destroySpriteNamed", { name: names[0] ?? "" });
  const confirmTestId = "sprites-destroy-confirm";

  const fallback = isBulk ? (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent data-testid="sprites-destroy-all-confirmation">
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel
            data-testid="sprites-destroy-cancel"
            className={settingsActionClassName("cursor-pointer")}
            onClick={onCancel}
          >
            {t("common:cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            data-testid={confirmTestId}
            aria-label={confirmAriaLabel}
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => void onConfirm()}
          >
            {confirmLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  ) : (
    <ActionConfirmPopover
      open={open}
      anchorRef={anchorRef}
      title={title}
      description={description}
      cancelLabel={t("common:cancel")}
      confirmLabel={confirmLabel}
      confirmAriaLabel={confirmAriaLabel}
      confirmTestId={confirmTestId}
      testId="sprites-destroy-confirmation-popover"
      onOpenChange={onOpenChange}
      onCancel={onCancel}
      onConfirm={onConfirm}
    />
  );

  return (
    <MobileActionConfirmation
      open={open}
      targetKey={names.join("\u0000")}
      title={title}
      subject={isBulk ? undefined : names[0]}
      description={description}
      cancelLabel={t("common:cancel")}
      confirmLabel={confirmLabel}
      confirmAriaLabel={confirmAriaLabel}
      confirmTestId={confirmTestId}
      testId="sprites-destroy-mobile-confirmation"
      cancelFirst
      variant="destructive"
      onOpenChange={onOpenChange}
      onCancel={onCancel}
      onConfirm={onConfirm}
      fallback={fallback}
    />
  );
}
