"use client";
import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { ActionConfirmPopover } from "@/components/confirmation/action-confirm-popover";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import { settingsActionClassName } from "./settings-control";

/**
 * A settings action button that asks for confirmation first: a phone sheet on
 * touch layouts and an anchored popover elsewhere.
 */
export function SettingsActionConfirmation({
  label,
  title,
  description,
  target,
  busy,
  onConfirm,
  onDismiss,
  destructive = false,
  className,
  testId,
  confirmTestId,
}: {
  label: string;
  title: string;
  description: ReactNode;
  target: string;
  busy: boolean;
  onConfirm: () => Promise<unknown>;
  onDismiss?: () => void;
  destructive?: boolean;
  className?: string;
  testId?: string;
  confirmTestId?: string;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  const actions = {
    open,
    title,
    description,
    onOpenChange: (nextOpen: boolean) => {
      setOpen(nextOpen);
      if (!nextOpen) onDismiss?.();
    },
    cancelLabel: t("common:cancel"),
    confirmLabel: label,
    confirmDisabled: busy,
    confirmTestId,
    onConfirm: () => {
      void onConfirm().catch(() => undefined);
    },
  };
  return (
    <>
      <Button
        ref={ref}
        type="button"
        className={settingsActionClassName(className)}
        data-testid={testId}
        variant={destructive ? "destructive" : "outline"}
        disabled={busy}
        onClick={() => setOpen(true)}
      >
        {label}
      </Button>
      <MobileActionConfirmation
        {...actions}
        targetKey={target}
        focusReturnRef={ref}
        variant={destructive ? "destructive" : "default"}
        fallback={<ActionConfirmPopover {...actions} anchorRef={ref} />}
      />
    </>
  );
}
