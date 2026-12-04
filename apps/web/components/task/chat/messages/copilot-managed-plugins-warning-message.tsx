"use client";

import { IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { memo } from "react";

export const CopilotManagedPluginsWarningMessage = memo(
  function CopilotManagedPluginsWarningMessage() {
    const { t } = useTranslation();
    return (
      <div
        className="w-full text-muted-foreground"
        data-testid="copilot-managed-plugins-warning"
        role="status"
        aria-live="polite"
      >
        <div className="flex min-w-0 items-start gap-2">
          <IconInfoCircle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <p className="min-w-0 flex-1 text-xs leading-5">
            {t("task:copilotManagedPluginsWarning")}
          </p>
        </div>
      </div>
    );
  },
);
