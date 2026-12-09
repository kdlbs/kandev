"use client";

import { IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { memo } from "react";

export const CopilotSkillBudgetWarningMessage = memo(function CopilotSkillBudgetWarningMessage({
  text,
}: {
  text: string;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="w-full text-muted-foreground"
      data-testid="copilot-skill-budget-warning"
      role="status"
      aria-live="polite"
    >
      <div className="flex min-w-0 items-start gap-2">
        <IconInfoCircle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <p className="text-xs font-medium leading-5">
            {t("task:copilotSkillBudgetWarningLabel")}
          </p>
          <p className="mt-0.5 whitespace-pre-wrap break-words text-xs leading-5">{text}</p>
        </div>
      </div>
    </div>
  );
});
