"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";

type SecretsShareConfirmationProps = {
  open: boolean;
  org?: boolean;
  targetKey: string;
  triggerRef?: RefObject<HTMLButtonElement | null>;
  onCancel: () => void;
  onConfirm: () => void;
};

export function SecretsShareConfirmation({
  open,
  org = false,
  targetKey,
  triggerRef,
  onCancel,
  onConfirm,
}: SecretsShareConfirmationProps) {
  const { t } = useTranslation();
  const title = t(
    org ? "settings:orgSecretConfirmationTitle" : "settings:shareSecretConfirmationTitle",
  );
  const description = t(
    org ? "settings:orgSecretExposure" : "settings:shareSecretConfirmationDescription",
  );
  const cancel = t("settings:cancel");
  const confirm = t(
    org ? "settings:orgSecretConfirmationConfirm" : "settings:shareSecretConfirmationConfirm",
  );
  const close = (next: boolean) => {
    if (!next) onCancel();
  };
  const restoreFocus = () => triggerRef?.current?.focus({ preventScroll: true });

  return (
    <MobileActionConfirmation
      open={open}
      targetKey={targetKey}
      useMobileSurfaceForCoarsePointer
      variant="default"
      title={title}
      description={description}
      cancelLabel={cancel}
      confirmLabel={confirm}
      confirmTestId="secret-share-confirm"
      testId="secret-share-confirmation"
      focusReturnRef={triggerRef}
      onOpenChange={close}
      onConfirm={() => {
        onConfirm();
        restoreFocus();
      }}
      fallback={
        <Dialog open={open} onOpenChange={close}>
          <DialogContent
            data-testid="secret-share-confirmation"
            onCloseAutoFocus={(event) => {
              if (!triggerRef?.current) return;
              event.preventDefault();
              restoreFocus();
            }}
          >
            <DialogHeader className="pr-8">
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>{description}</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={onCancel}>
                {cancel}
              </Button>
              <Button onClick={onConfirm} data-testid="secret-share-confirm">
                {confirm}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      }
    />
  );
}
