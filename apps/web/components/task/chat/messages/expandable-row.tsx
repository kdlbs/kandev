"use client";

import { ReactNode, memo, useCallback } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";

type ExpandableRowProps = {
  /** The icon to display (will transition to chevron on hover when expandable) */
  icon: ReactNode;
  keepStatusIcon?: boolean;
  /** Header content displayed next to the icon */
  header: ReactNode;
  /** Whether there is expandable content */
  hasExpandableContent: boolean;
  /** Current expanded state */
  isExpanded: boolean;
  /** Callback when toggled */
  onToggle: (event: React.MouseEvent<HTMLElement>) => void;
  /** Expanded content (rendered outside clickable area) */
  children?: ReactNode;
};

export const ExpandableRow = memo(function ExpandableRow({
  icon,
  keepStatusIcon,
  header,
  hasExpandableContent,
  isExpanded,
  onToggle,
  children,
}: ExpandableRowProps) {
  const { t } = useTranslation();
  const handleClick = useCallback(
    (event: React.MouseEvent<HTMLElement>) => {
      if (hasExpandableContent) onToggle(event);
    },
    [hasExpandableContent, onToggle],
  );
  const handleToggleButton = useCallback(
    (event: React.MouseEvent<HTMLButtonElement>) => {
      event.stopPropagation();
      handleClick(event);
    },
    [handleClick],
  );
  const toggleLabel = isExpanded ? t("task:hideDetails") : t("task:showDetails");

  return (
    <div className="w-full" data-testid="expandable-row">
      {/* Header row: disclosure button is a separate keyboard and touch target. */}
      <div
        className={cn(
          "group/activity flex items-center gap-2 w-full rounded py-1 transition-colors",
          hasExpandableContent && "cursor-pointer",
        )}
        onClick={handleClick}
      >
        {hasExpandableContent ? (
          <button
            type="button"
            aria-expanded={isExpanded}
            aria-label={toggleLabel}
            title={toggleLabel}
            onClick={handleToggleButton}
            className="relative flex h-5 w-4 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:h-11 max-md:w-11 max-md:-mx-3.5 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11 [@media(pointer:coarse)]:-mx-3.5"
          >
            {keepStatusIcon ? (
              <span className="flex size-4 items-center justify-center" aria-hidden>
                {icon}
              </span>
            ) : (
              <ActivityIcon expanded={isExpanded}>{icon}</ActivityIcon>
            )}
          </button>
        ) : (
          <div className="flex-shrink-0 relative w-4 h-4">{icon}</div>
        )}

        {/* Header content */}
        <div className="flex-1 min-w-0">{header}</div>
      </div>

      {/* Expanded content - outside clickable area */}
      {isExpanded && hasExpandableContent && children && (
        <div className="mt-2 ml-7">{children}</div>
      )}
    </div>
  );
});

export function ActivityIcon({
  expanded,
  children,
  className,
}: {
  expanded: boolean;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      aria-hidden
      className={cn("relative flex size-4 shrink-0 items-center justify-center", className)}
    >
      {expanded ? (
        <IconChevronDown className="size-4" />
      ) : (
        <>
          <span className="flex items-center justify-center motion-safe:transition-opacity group-hover/activity:opacity-0 group-focus-within/activity:opacity-0 max-md:opacity-0 [@media(pointer:coarse)]:opacity-0">
            {children}
          </span>
          <IconChevronRight className="absolute inset-0 size-4 opacity-0 motion-safe:transition-opacity group-hover/activity:opacity-100 group-focus-within/activity:opacity-100 max-md:opacity-100 [@media(pointer:coarse)]:opacity-100" />
        </>
      )}
    </span>
  );
}
