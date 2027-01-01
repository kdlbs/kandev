"use client";

import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";

type LLMProxyConflictConfirmationProps = {
  open: boolean;
  targetKey?: string;
  title: string;
  description: string;
  confirmLabel: string;
  onCancel: () => void;
  onConfirm: () => void;
};

/** Shared confirmation for auth-mode, legacy, and proxy binding conflicts. */
export function LLMProxyConflictConfirmation({
  open,
  title,
  description,
  confirmLabel,
  onCancel,
  onConfirm,
}: LLMProxyConflictConfirmationProps) {
  return (
    <SettingsConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
      title={title}
      description={description}
      confirmLabel={confirmLabel}
      onConfirm={onConfirm}
      contentTestId="llm-proxy-conflict-confirmation"
      confirmTestId="llm-proxy-conflict-confirm"
    />
  );
}
