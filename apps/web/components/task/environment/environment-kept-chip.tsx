"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useAppStore } from "@/components/state-provider";
import { useKeepOldValues } from "@/hooks/domains/session/use-keep-old-values";
import { cn } from "@/lib/utils";
import { isEnvironmentKept } from "./environment-pending";

/** Chat toolbar icon for a pending change whose old values the user kept; it brings the warning back. */
export function EnvironmentKeptChip({ sessionId }: { sessionId: string | null }) {
  const { t } = useTranslation();
  const kept = useAppStore((state) =>
    sessionId ? isEnvironmentKept(state.environmentFreshnessBySession[sessionId]) : false,
  );
  const { saving, restore } = useKeepOldValues(sessionId);
  if (!kept) return null;
  const label = t("task:envKeptIconLabel");
  return (
    <button
      type="button"
      data-testid="env-kept-chip"
      aria-label={label}
      title={label}
      disabled={saving}
      onClick={() => void restore()}
      className={controlSizingClassName(
        "icon",
        cn(
          "flex shrink-0 items-center justify-center rounded text-warning cursor-pointer",
          "hover:bg-warning/10 disabled:cursor-default disabled:opacity-60",
        ),
      )}
    >
      <IconAlertTriangle className="size-3.5" aria-hidden />
    </button>
  );
}
