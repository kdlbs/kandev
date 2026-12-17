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
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";

type LLMProxyConflictConfirmationProps = {
  open: boolean;
  targetKey: string;
  title: string;
  description: string;
  confirmLabel: string;
  onCancel: () => void;
  onConfirm: () => void;
};

/** Shared confirmation for auth-mode, legacy, and proxy binding conflicts. */
export function LLMProxyConflictConfirmation({
  open,
  targetKey,
  title,
  description,
  confirmLabel,
  onCancel,
  onConfirm,
}: LLMProxyConflictConfirmationProps) {
  const { t } = useTranslation();
  return (
    <MobileActionConfirmation
      open={open}
      targetKey={targetKey}
      useMobileSurfaceForCoarsePointer
      title={title}
      description={description}
      cancelLabel={t("common:cancel")}
      confirmLabel={confirmLabel}
      confirmTestId="llm-proxy-conflict-confirm"
      testId="llm-proxy-conflict-confirmation"
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
      onCancel={onCancel}
      onConfirm={onConfirm}
      fallback={
        <Dialog open={open} onOpenChange={(next) => !next && onCancel()}>
          <DialogContent data-testid="llm-proxy-conflict-confirmation">
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>{description}</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={onCancel}>
                {t("common:cancel")}
              </Button>
              <Button onClick={onConfirm} data-testid="llm-proxy-conflict-confirm">
                {confirmLabel}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      }
    />
  );
}
