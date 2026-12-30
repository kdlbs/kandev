"use client";

import { IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { ConfigureSessionOperation } from "@/lib/types/workflow-actions";
import type { SessionConfigCarryWarning } from "@/lib/workflows/session-config-carry-analysis";
import { settingsActionClassName } from "./settings-control";

export function SessionConfigCarryWarningPanel({
  warnings,
  onChoose,
  readOnly,
  disabled = false,
}: {
  warnings: SessionConfigCarryWarning[];
  onChoose: (warning: SessionConfigCarryWarning, operation: ConfigureSessionOperation) => void;
  readOnly: boolean;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const actionClassName = settingsActionClassName("cursor-pointer");
  return (
    <div
      className="space-y-2 rounded-md border border-border/70 bg-muted/20 p-3"
      data-testid="session-config-carry-warning"
    >
      <div className="flex items-start gap-2 text-xs">
        <IconInfoCircle className="size-4 shrink-0 text-muted-foreground" />
        <span>{t("workflows:sessionConfigCarryForwardWarning")}</span>
      </div>
      <div className="space-y-2">
        {warnings.map((warning) => (
          <div
            key={`${warning.agentName}-${warning.sourceStepId}`}
            className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between"
          >
            <span className="min-w-0 text-xs text-muted-foreground">
              {/* Resolved here rather than in the analyzer so the sentence
                  follows a locale switch; the step and agent names are data. */}
              {t("workflows:sessionConfigCarryForwardWarningMessage", {
                stepName: warning.sourceStepName,
                agentName: warning.agentName,
              })}
            </span>
            <div className="flex min-w-0 flex-wrap gap-1.5 sm:justify-end">
              <Button
                type="button"
                size="sm"
                variant="outline"
                className={actionClassName}
                disabled={readOnly || disabled}
                onClick={() => onChoose(warning, "keep")}
              >
                {t("workflows:sessionConfigKeep")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className={actionClassName}
                disabled={readOnly || disabled}
                onClick={() => onChoose(warning, "restore_original")}
              >
                {t("workflows:sessionConfigRestore")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className={actionClassName}
                disabled={readOnly || disabled}
                onClick={() => onChoose(warning, "restore_user_settings")}
              >
                {t("workflows:sessionConfigRestoreUserSettings")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className={actionClassName}
                disabled={readOnly || disabled}
                onClick={() => onChoose(warning, "set")}
              >
                {t("workflows:sessionConfigSetNew")}
              </Button>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
