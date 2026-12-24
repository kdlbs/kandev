"use client";

import { memo, useId, useState } from "react";
import { IconAlertCircle, IconAlertTriangle, IconInfoCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { SessionNotice } from "@/lib/types/http";
import { isCopilotConnectorWarning } from "@/lib/session-notices";
import { cn } from "@/lib/utils";

type NoticePresentation = Pick<
  SessionNotice,
  "condition" | "severity" | "title" | "description"
> & { agent_type?: string };

function ConnectorWarning() {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const details = useId();
  return (
    <div
      data-testid="copilot-connector-warning"
      data-severity="warning"
      role="status"
      className="w-full min-w-0 text-xs leading-5 text-muted-foreground"
    >
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={details}
        onClick={() => setExpanded((open) => !open)}
        className="flex w-full min-w-0 cursor-pointer items-center gap-3 rounded py-1 pr-4 text-left hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]"
      >
        <span className="flex w-7 shrink-0 justify-center max-md:w-11 [@media(pointer:coarse)]:w-11">
          <IconAlertTriangle className="size-4" aria-hidden="true" />
        </span>
        <span className="min-w-0 flex-1 break-words">{t("task:copilotConnectorSummary")}</span>
        <span className="max-w-2/5 break-words text-right">
          {expanded ? t("task:hideDetails") : t("task:showDetails")}
        </span>
      </button>
      <div
        id={details}
        hidden={!expanded}
        className="mt-1 ml-10 space-y-1 border-l-2 pl-3 break-words max-md:ml-14 [@media(pointer:coarse)]:ml-14"
      >
        <p>{t("task:copilotConnectorDetails")}</p>
        <p>{t("task:copilotConnectorUnknown")}</p>
      </div>
    </div>
  );
}

export const SessionNoticeMessage = memo(function SessionNoticeMessage(notice: NoticePresentation) {
  const { t } = useTranslation();
  if (isCopilotConnectorWarning(notice)) return <ConnectorWarning />;
  const { condition, description, severity, title } = notice;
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
