"use client";

import { useId } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import {
  IconBrain,
  IconFolderOpen,
  IconPencil,
  IconSearch,
  IconTerminal2,
  IconTools,
} from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import type { Message } from "@/lib/types/http";
import { ActivityIcon } from "./expandable-row";

const activityIcons = {
  tool_execute: IconTerminal2,
  tool_read: IconFolderOpen,
  tool_search: IconSearch,
  tool_edit: IconPencil,
  thinking: IconBrain,
};

export function TurnGroupHeader({
  isExpanded,
  count,
  kind,
  cancelled,
  description,
  detail,
  showIndicator,
  elapsed,
  onToggle,
}: {
  isExpanded: boolean;
  count?: number;
  kind?: Message["type"];
  cancelled: boolean;
  description: string;
  detail?: string;
  showIndicator: boolean;
  elapsed?: React.ReactNode;
  onToggle: (event: React.MouseEvent<HTMLButtonElement>) => void;
}) {
  const { t } = useTranslation();
  const descriptionId = useId();
  let liveStatus = "";
  if (showIndicator) {
    liveStatus = description;
    if (kind === "thinking") liveStatus = t("task:working");
  }
  const Icon =
    kind && Object.hasOwn(activityIcons, kind)
      ? activityIcons[kind as keyof typeof activityIcons]
      : IconTools;
  return (
    <div
      className="relative isolate flex w-full items-center gap-1"
      data-testid="activity-header-row"
    >
      <button
        type="button"
        data-testid="activity-toggle"
        aria-label={t("task:activity")}
        aria-describedby={descriptionId}
        aria-expanded={isExpanded}
        onClick={onToggle}
        className={cn(
          "group/activity flex min-w-0 items-center gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 text-left py-1.5 rounded cursor-pointer text-muted-foreground hover:text-foreground focus-visible:text-foreground motion-safe:transition-colors",
          // Beside the timer the button hugs its text; the pseudo-element keeps the full row active.
          elapsed ? "pr-1 before:absolute before:inset-0 before:-z-10" : "w-full",
        )}
      >
        <ActivityIcon expanded={isExpanded}>
          <Icon className="size-4" />
        </ActivityIcon>
        {count !== undefined && (
          <span data-testid="activity-operation-count" className="shrink-0 tabular-nums text-xs">
            {count}
          </span>
        )}
        {showIndicator && (
          <span
            data-testid="activity-active-indicator"
            aria-hidden="true"
            className="flex size-4 shrink-0 items-center justify-center"
          >
            <GridSpinner className="text-muted-foreground" />
          </span>
        )}
        <span
          id={descriptionId}
          data-testid="activity-description"
          className="min-w-0 truncate"
          title={description}
        >
          {description}
        </span>
        {detail && (
          <code className="min-w-0 truncate text-xs text-muted-foreground/80">{detail}</code>
        )}
        {cancelled && (
          <span className="shrink-0 whitespace-nowrap text-xs">{t("task:statusCancelled")}</span>
        )}
      </button>
      {elapsed && <span className="pointer-events-none flex shrink-0">{elapsed}</span>}
      <span
        role={showIndicator ? "status" : undefined}
        aria-live={showIndicator ? "polite" : "off"}
        aria-atomic={showIndicator ? "true" : undefined}
        data-testid="activity-live-status"
        className="sr-only"
      >
        {liveStatus}
      </span>
    </div>
  );
}
