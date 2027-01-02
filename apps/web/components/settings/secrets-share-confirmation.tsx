"use client";

import type { RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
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
        <SettingsDialog
          open={open}
          onOpenChange={close}
          size="confirm"
          title={title}
          description={description}
          contentTestId="secret-share-confirmation"
          getReturnFocus={() => triggerRef?.current ?? null}
          footer={
            <>
              <Button type="button" variant="outline" onClick={onCancel}>
                {cancel}
              </Button>
              <Button type="button" onClick={onConfirm} data-testid="secret-share-confirm">
                {confirm}
              </Button>
            </>
          }
        >
          <span className="sr-only" aria-hidden="true" />
        </SettingsDialog>
      }
    />
  );
}
