"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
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
      bodyClassName="flex min-h-0 flex-col overflow-hidden p-0"
    >
      {onBack && (
        <div className="pb-3">
          <button
            type="button"
            onClick={onBack}
            className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted-foreground hover:text-foreground"
            data-testid={`agent-update-back-${agentName}`}
          >
            {backLabel ?? t("agents:runtimeUpdateBackToAll")}
          </button>
        </div>
      )}
      {body}
    </SettingsDialog>
  );
}
