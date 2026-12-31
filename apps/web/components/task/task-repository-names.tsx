"use client";

import type { ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import { ContextMenuSeparator } from "./task-action-sheet-items";

function RepositoryNameList({ names }: { names: string[] }) {
  return (
    <ul className="flex flex-col gap-0.5">
      {names.map((name, index) => (
        // Two linked repositories can share a name.
        <li key={`${name}-${index}`} className="break-words">
          {name}
        </li>
      ))}
    </ul>
  );
}

/**
 * One repository name and the number of others. The name shortens before the
 * count does. Hover, focus and screen readers get every name.
 */
export function RepositoryCountLabel({
  names,
  shownName,
  className,
  ...props
}: ComponentProps<"span"> & { names: string[]; shownName?: string }) {
  const name = shownName && names.includes(shownName) ? shownName : names[0];
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span {...props} className={cn("flex min-w-0 items-center gap-1", className)}>
          <span aria-hidden="true" className="min-w-0 truncate">
            {name}
          </span>
          <span aria-hidden="true" data-testid="task-repository-count" className="shrink-0">
            +{names.length - 1}
          </span>
          <span className="sr-only">{names.join(", ")}</span>
        </span>
      </TooltipTrigger>
      <TooltipContent side="bottom" align="start">
        <RepositoryNameList names={names} />
      </TooltipContent>
    </Tooltip>
  );
}

/** Lists a row's counted repositories in its menu on screens without hover. */
export function TaskMenuRepositories({ names }: { names?: string[] }) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  if (!names || (isFinePointer && !isMobile)) return null;
  return (
    <>
      <div data-testid="task-menu-repositories" className="px-2 py-1.5 text-xs">
        <div className="mb-0.5 text-muted-foreground">{t("sidebar:repositories")}</div>
        <RepositoryNameList names={names} />
      </div>
      <ContextMenuSeparator />
    </>
  );
}
