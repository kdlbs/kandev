"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import type { TaskEnvironmentConflictOrigin } from "@/lib/types/task-environment";

// i18n-exempt: fixed mask glyphs, the accessible name is translated.
export const MASK = "••••••";

type EnvironmentRowProps = {
  name: string;
  detail?: ReactNode;
  badges?: ReactNode;
  value?: ReactNode;
  actions?: ReactNode;
  testId?: string;
};

/** One environment entry: name, origin detail, state badges, masked value, actions. */
export function EnvironmentRow({
  name,
  detail,
  badges,
  value,
  actions,
  testId,
}: EnvironmentRowProps) {
  return (
    <div
      className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-md border border-border/60 px-2 py-1.5 pointer-coarse:min-h-11"
      data-testid={testId}
    >
      <code className="min-w-0 break-all font-mono text-xs font-medium">{name}</code>
      {detail && <span className="min-w-0 text-xs text-muted-foreground">{detail}</span>}
      {badges}
      <span className="ml-auto flex items-center gap-1">
        {value}
        {actions}
      </span>
    </div>
  );
}

export function MaskedValue() {
  const { t } = useTranslation();
  return (
    <span
      className="font-mono text-xs text-muted-foreground"
      aria-label={t("task:envPanelMaskedValue")}
    >
      {MASK}
    </span>
  );
}

function useOriginLabel() {
  const { t } = useTranslation();
  return (origin: TaskEnvironmentConflictOrigin) => {
    if (origin.kind === "repository") {
      return t("task:envPanelOriginRepository", { name: origin.name ?? "" });
    }
    if (origin.kind === "executor_profile") return t("task:envPanelOriginExecutorProfile");
    if (origin.kind === "agent_profile") return t("task:envPanelOriginAgentProfile");
    return t("task:envPanelOriginOther");
  };
}

/** Text conflict mark naming every source that defines the key. */
export function ConflictBadge({ origins }: { origins: TaskEnvironmentConflictOrigin[] }) {
  const { t } = useTranslation();
  const label = useOriginLabel();
  return (
    <Badge variant="destructive" title={t("task:envPanelConflictNotice")}>
      {t("task:envPanelConflict", { origins: origins.map(label).join(", ") })}
    </Badge>
  );
}
