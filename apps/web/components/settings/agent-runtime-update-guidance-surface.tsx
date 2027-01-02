"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { DialogBackButton } from "./dialog-back-button";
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
      headerStart={
        <DialogBackButton
          label={t("agents:runtimeUpdateBackToAll")}
          onClick={onBack}
          testId="runtime-guidance-back"
        />
      }
      bodyClassName="min-h-0 overflow-y-auto"
      footer={
        <>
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
        <p className="px-4 py-4 text-sm text-muted-foreground">
          {t("agents:runtimeFocusUnavailable")}
        </p>
      )}
    </SettingsDialog>
  );
}
