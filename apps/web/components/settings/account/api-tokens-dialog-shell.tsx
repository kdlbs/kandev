"use client";

import type { ReactNode, RefObject } from "react";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsOperationError } from "@/components/settings/settings-error";

export function TokenDialogShell({
  open,
  onOpenChange,
  focusReturnRef,
  title,
  description,
  error,
  busy,
  body,
  footer,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
  focusReturnRef: RefObject<HTMLElement | null>;
  title: string;
  description: string;
  error: string | null;
  busy: boolean;
  body: ReactNode;
  footer: ReactNode;
}) {
  return (
    <SettingsDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && busy) return;
        onOpenChange(next);
      }}
      disableClose={busy}
      title={title}
      description={description}
      contentTestId="api-tokens-mint-dialog"
      bodyTestId="api-tokens-mint-scroll-body"
      getReturnFocus={() => focusReturnRef.current}
      error={
        error ? (
          <div data-testid="api-tokens-mint-error">
            <SettingsOperationError title={error} />
          </div>
        ) : undefined
      }
      footer={footer}
    >
      {body}
    </SettingsDialog>
  );
}
