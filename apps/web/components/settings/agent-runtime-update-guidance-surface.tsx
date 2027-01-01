"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "./settings-dialog";
import { settingsActionClassName } from "./settings-control";
import type { AgentUpdateStatus } from "@/lib/api";
import { RuntimePolicyDetail } from "./agent-runtime-policies";

/** Read-only detail for an externally managed, unsupported, or vanished runtime. */
export function RuntimeUpdateGuidanceSurface({
  agentName,
  displayName,
  status,
  isMobile,
  onBack,
  onClose,
}: {
  agentName: string;
  displayName: string;
  status?: AgentUpdateStatus;
  isMobile: boolean;
  onBack: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={displayName}
      description={t("agents:runtimeManagerDescription")}
      contentTestId={`runtime-guidance-${isMobile ? "drawer" : "dialog"}-${agentName}`}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={onBack}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="runtime-guidance-back"
          >
            {t("agents:runtimeUpdateBackToAll")}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:close")}
          </Button>
        </>
      }
    >
      {status ? (
        <RuntimePolicyDetail status={status} />
      ) : (
        <p className="text-sm text-muted-foreground">{t("agents:runtimeFocusUnavailable")}</p>
      )}
    </SettingsDialog>
  );
}
