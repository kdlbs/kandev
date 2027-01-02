"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { DialogBackButton } from "./dialog-back-button";
import { SettingsDialog } from "./settings-dialog";

export function AgentRuntimeUpdateSurface({
  agentName,
  displayName,
  isMobile,
  open,
  onOpenChange,
  body,
  footer,
  managedFallback,
  onBack,
  backLabel,
}: {
  agentName: string;
  displayName: string;
  isMobile: boolean;
  open: boolean;
  onOpenChange: (nextOpen: boolean) => void;
  body: ReactNode;
  footer: (mobile?: boolean) => ReactNode;
  managedFallback?: boolean;
  onBack?: () => void;
  backLabel?: string;
}) {
  const { t } = useTranslation();
  const description = managedFallback
    ? t("agents:runtimeFallbackReview")
    : t("agents:runtimeUpdateSessionsNote");
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("agents:updateAgent", { name: displayName })}
      description={description}
      contentTestId={`agent-update-${isMobile ? "drawer" : "dialog"}-${agentName}`}
      footer={footer(isMobile)}
      headerStart={
        onBack && (
          <DialogBackButton
            label={backLabel ?? t("agents:runtimeUpdateBackToAll")}
            onClick={onBack}
            testId={`agent-update-back-${agentName}`}
          />
        )
      }
      bodyClassName="flex min-h-0 flex-col overflow-hidden p-0"
    >
      {body}
    </SettingsDialog>
  );
}
