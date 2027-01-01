"use client";

import { useRef, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";
import type { LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";

type LLMProxyHandleRevokeConfirmationProps = {
  open: boolean;
  handle: LLMProxySecretHandle | null;
  targetKey: string;
  errorMessage: string | null;
  busy: boolean;
  triggerRef: RefObject<HTMLElement | null>;
  onCancel: () => void;
  onConfirm: () => Promise<void>;
};

/** Confirms a revoke with the handle name and its effect on future requests. */
export function LLMProxyHandleRevokeConfirmation({
  open,
  handle,
  errorMessage,
  busy,
  triggerRef,
  onCancel,
  onConfirm,
}: LLMProxyHandleRevokeConfirmationProps) {
  const { t } = useTranslation();
  const confirming = useRef(false);
  const title = t("settings:llmProxyHandlesRevokeTitle");
  const description = t("settings:llmProxyHandlesRevokeDescription");
  const confirm = async () => {
    if (confirming.current) return;
    confirming.current = true;
    try {
      await onConfirm();
    } finally {
      confirming.current = false;
    }
  };
  return (
    <SettingsConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !busy) onCancel();
      }}
      title={title}
      description={description}
      itemName={handle?.name}
      destructive
      pending={busy}
      confirmLabel={t("settings:llmProxyHandlesRevokeConfirm")}
      onConfirm={confirm}
      contentTestId="llm-proxy-handle-revoke-confirmation"
      confirmTestId="llm-proxy-handle-revoke-confirm"
      getReturnFocus={() => triggerRef.current}
      error={
        errorMessage ? (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage}
          </p>
        ) : undefined
      }
    />
  );
}
