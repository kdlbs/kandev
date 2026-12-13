"use client";

import { memo } from "react";
import { IconAlertCircle, IconAlertTriangle, IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { SessionNotice } from "@/lib/types/http";
import { cn } from "@/lib/utils";

type NoticePresentation = Pick<SessionNotice, "condition" | "severity" | "title" | "description">;

export const SessionNoticeMessage = memo(function SessionNoticeMessage({
  condition,
  description,
  severity,
  title,
}: NoticePresentation) {
  const { t } = useTranslation();
  const managedPlugins = condition === "managed_plugins";
  const skillBudget = condition === "skill_budget";
  const presentation = noticePresentation(severity, managedPlugins || skillBudget);
  let testId = "session-notice";
  let label = title;
  if (managedPlugins) {
    testId = "copilot-managed-plugins-warning";
    label = t("task:copilotManagedPluginsWarning");
  } else if (skillBudget) {
    testId = "copilot-skill-budget-warning";
    label = t("task:copilotSkillBudgetWarningLabel");
  }
  const Icon = presentation.icon;

  return (
    <div
      className="w-full text-muted-foreground"
      data-testid={testId}
      data-severity={severity}
      role="status"
      aria-live="polite"
    >
      <div className="flex min-w-0 items-start gap-2">
        <Icon className={cn("mt-0.5 size-4 shrink-0", presentation.iconClass)} aria-hidden="true" />
        <div className="min-w-0 flex-1">
          <p
            className={cn(
              "whitespace-pre-wrap break-words text-xs leading-5",
              description && "font-medium",
            )}
          >
            {label}
          </p>
          {description && (
            <p className="mt-0.5 whitespace-pre-wrap break-words text-xs leading-5">
              {description}
            </p>
          )}
        </div>
      </div>
    </div>
  );
});

function noticePresentation(severity: SessionNotice["severity"], copilotCondition: boolean) {
  if (copilotCondition) return { icon: IconInfoCircle };
  if (severity === "error") return { icon: IconAlertCircle, iconClass: "text-destructive" };
  if (severity === "warning") {
    return { icon: IconAlertTriangle, iconClass: "text-amber-700 dark:text-amber-300" };
  }
  return { icon: IconInfoCircle };
}
