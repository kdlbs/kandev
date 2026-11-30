"use client";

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

type SecretsShareConfirmationProps = {
  open: boolean;
  isBusy?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
};

/**
 * Confirms a use-policy change to collaborators. The surface is a dialog on
 * fine pointers and a bottom drawer on phones.
 */
export function SecretsShareConfirmation({
  open,
  isBusy,
  onCancel,
  onConfirm,
}: SecretsShareConfirmationProps) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onCancel()}>
      <DialogContent
        className="max-sm:inset-x-0 max-sm:bottom-0 max-sm:top-auto max-sm:max-w-none max-sm:translate-x-0 max-sm:translate-y-0 max-sm:rounded-b-none max-sm:rounded-t-xl"
        data-testid="secret-share-confirmation"
      >
        <DialogHeader>
          <DialogTitle>{t("settings:shareSecretConfirmationTitle")}</DialogTitle>
          <DialogDescription>{t("settings:shareSecretConfirmationDescription")}</DialogDescription>
        </DialogHeader>
        <DialogFooter className="flex-col-reverse gap-2 sm:flex-row">
          <Button
            variant="outline"
            onClick={onCancel}
            disabled={isBusy}
            className="min-h-11 cursor-pointer sm:min-h-9"
          >
            {t("settings:cancel")}
          </Button>
          <Button
            onClick={onConfirm}
            disabled={isBusy}
            className="min-h-11 cursor-pointer sm:min-h-9"
            data-testid="secret-share-confirm"
          >
            {t("settings:shareSecretConfirmationConfirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
