"use client";

import { ReactNode, memo, useCallback } from "react";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";

type ExpandableRowProps = {
  /** The icon to display (will transition to chevron on hover when expandable) */
  icon: ReactNode;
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
    <div className="w-full group/expandable">
      {/* Header row: disclosure button is a separate keyboard and touch target. */}
      <div
        className={cn(
          "flex items-center gap-3 w-full rounded px-2 py-1 -mx-2 transition-colors",
          hasExpandableContent && "hover:bg-muted/50 cursor-pointer",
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
            className="relative flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:h-11 max-md:w-11 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
          >
            <span className="absolute inset-0 flex items-center justify-center transition-opacity group-hover/expandable:opacity-0 group-focus-within/expandable:opacity-0 max-md:opacity-0 [@media(pointer:coarse)]:opacity-0">
              {icon}
            </span>
            {isExpanded ? (
              <IconChevronDown className="h-4 w-4 absolute inset-0 m-auto opacity-0 group-hover/expandable:opacity-100 group-focus-within/expandable:opacity-100 max-md:opacity-100 [@media(pointer:coarse)]:opacity-100 transition-opacity" />
            ) : (
              <IconChevronRight className="h-4 w-4 absolute inset-0 m-auto opacity-0 group-hover/expandable:opacity-100 group-focus-within/expandable:opacity-100 max-md:opacity-100 [@media(pointer:coarse)]:opacity-100 transition-opacity" />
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
