"use client";

import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@kandev/ui/lib/utils";
import type { FormattedStatValue } from "./stats-format";

/** `inert` is for rows whose own control already names the exact values. */
export function StatValue({
  value,
  className,
  inert = false,
}: {
  value: FormattedStatValue;
  className?: string;
  inert?: boolean;
}) {
  if (value.short === value.exact) return <span className={className}>{value.exact}</span>;
  if (inert) {
    return (
      <abbr aria-label={value.exact} title={value.exact} className={cn("no-underline", className)}>
        {value.short}
      </abbr>
    );
  }

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <abbr
          tabIndex={0}
          aria-label={value.exact}
          title={value.exact}
          className={cn("cursor-help no-underline", className)}
        >
          {value.short}
        </abbr>
      </TooltipTrigger>
      <TooltipContent>{value.exact}</TooltipContent>
    </Tooltip>
  );
}
