"use client";

import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@kandev/ui/lib/utils";
import type { FormattedStatValue } from "./stats-format";

export function StatValue({ value, className }: { value: FormattedStatValue; className?: string }) {
  if (value.short === value.exact) return <span className={className}>{value.exact}</span>;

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
