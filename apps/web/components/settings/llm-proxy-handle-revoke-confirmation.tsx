"use client";

import { useRef, useState, type RefObject } from "react";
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

/** One retryable desktop confirmation at a time, including duplicate clicks. */
function useDesktopRevokeSubmit(onConfirm: () => Promise<void>) {
  const submitRef = useRef(false);
  const [pending, setPending] = useState(false);
  const run = () => {
    if (submitRef.current) return;
    submitRef.current = true;
    setPending(true);
    void onConfirm()
      .catch(() => undefined)
      .finally(() => {
        submitRef.current = false;
        setPending(false);
      });
  };
  return { pending, run };
}

/** Confirms a revoke with the handle name and its effect on future requests. */
export function LLMProxyHandleRevokeConfirmation({
  open,
  handle,
  targetKey,
  errorMessage,
  busy,
  triggerRef,
  onCancel,
  onConfirm,
}: LLMProxyHandleRevokeConfirmationProps) {
  const { t } = useTranslation();
  const desktop = useDesktopRevokeSubmit(onConfirm);
  const title = t("settings:llmProxyHandlesRevokeTitle");
  const description = t("settings:llmProxyHandlesRevokeDescription");
  const cancelLabel = t("settings:cancel");
  const confirmLabel = t("settings:llmProxyHandlesRevokeConfirm");
  const close = (next: boolean) => {
    if (!next && !busy && !desktop.pending) onCancel();
  };
  const restoreFocus = () => triggerRef.current?.focus({ preventScroll: true });
  const mobileDescription = (
    <>
      <span className="block">{description}</span>
      {errorMessage && (
        <span role="alert" className="mt-2 block text-destructive">
          {errorMessage}
        </span>
      )}
    </>
  );

  return (
    <MobileActionConfirmation
      open={open}
      targetKey={targetKey}
      useMobileSurfaceForCoarsePointer
      variant="destructive"
      title={title}
      subject={handle?.name}
      description={mobileDescription}
      cancelLabel={cancelLabel}
      confirmLabel={confirmLabel}
      confirmTestId="llm-proxy-handle-revoke-confirm"
      testId="llm-proxy-handle-revoke-confirmation"
      disabled={busy}
      confirmDisabled={!handle}
      completionPolicy="await-with-retry"
      focusReturnRef={triggerRef}
      onOpenChange={close}
      onCancel={onCancel}
      onConfirm={onConfirm}
      fallback={
        <Dialog open={open} onOpenChange={close}>
          <DialogContent
            data-testid="llm-proxy-handle-revoke-confirmation"
            onCloseAutoFocus={(event) => {
              if (!triggerRef.current) return;
              event.preventDefault();
              restoreFocus();
            }}
          >
            <DialogHeader className="pr-8">
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>{description}</DialogDescription>
            </DialogHeader>
            {handle && (
              <p className="wrap-anywhere text-sm font-medium text-foreground">{handle.name}</p>
            )}
            {errorMessage && (
              <p role="alert" className="text-sm text-destructive">
                {errorMessage}
              </p>
            )}
            <DialogFooter>
              <Button variant="outline" onClick={onCancel} disabled={busy || desktop.pending}>
                {cancelLabel}
              </Button>
              <Button
                variant="destructive"
                data-testid="llm-proxy-handle-revoke-confirm"
                disabled={busy || desktop.pending || !handle}
                onClick={desktop.run}
              >
                {confirmLabel}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      }
    />
  );
}
