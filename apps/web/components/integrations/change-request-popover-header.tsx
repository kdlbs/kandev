"use client";

import { IconExternalLink } from "@tabler/icons-react";
import { buttonVariants } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import {
  ChangeRequestActionsMenu,
  ChangeRequestContextMenu,
  type ChangeRequestLink,
  type ChangeRequestUnlinkAction,
} from "./change-request-link-menu";

type HeaderTestIds = { title?: string; link?: string; menu?: string };

function HeaderTitle({
  title,
  onOpenDetails,
  openDetailsLabel,
  testId,
}: {
  title: string;
  onOpenDetails?: () => void;
  openDetailsLabel?: string;
  testId: string;
}) {
  const className = "block min-w-0 max-w-full truncate text-sm font-medium";
  if (!onOpenDetails) {
    return (
      <span data-testid={testId} className={className} title={title}>
        {title}
      </span>
    );
  }
  return (
    <button
      type="button"
      data-testid={testId}
      className={cn(className, "cursor-pointer text-left hover:underline")}
      title={title}
      aria-label={openDetailsLabel}
      onClick={onOpenDetails}
    >
      {title}
    </button>
  );
}

export function ChangeRequestPopoverHeader({
  title,
  byline,
  link,
  unlink,
  externalLabel,
  onOpenDetails,
  openDetailsLabel,
  testIds,
}: {
  title: string;
  byline?: string;
  link: ChangeRequestLink;
  unlink?: ChangeRequestUnlinkAction;
  /** Accessible name and tooltip of the icon link. */
  externalLabel: string;
  onOpenDetails?: () => void;
  openDetailsLabel?: string;
  testIds?: HeaderTestIds;
}) {
  return (
    <ChangeRequestContextMenu link={link} unlink={unlink}>
      <div
        data-testid="pr-popover-header"
        className="flex h-14 shrink-0 items-center justify-between gap-2 border-b border-border/50 pb-2 [@media(pointer:coarse)]:h-16 max-md:h-16"
      >
        <div className="min-w-0 flex-1">
          <HeaderTitle
            title={title}
            onOpenDetails={onOpenDetails}
            openDetailsLabel={openDetailsLabel}
            testId={testIds?.title ?? "pr-popover-title"}
          />
          {byline ? (
            <div
              data-testid="pr-popover-author"
              className="mt-0.5 truncate text-[11px] text-muted-foreground"
            >
              {byline}
            </div>
          ) : null}
        </div>
        <div className="flex shrink-0 items-center gap-0.5">
          {link.url ? (
            <a
              data-testid={testIds?.link ?? "pr-popover-pr-link"}
              href={link.url}
              target="_blank"
              rel="noopener noreferrer"
              title={externalLabel}
              aria-label={externalLabel}
              className={cn(
                buttonVariants({ variant: "ghost", size: "icon" }),
                "h-7 w-7 text-muted-foreground [@media(pointer:coarse)]:min-h-12 [@media(pointer:coarse)]:min-w-12 max-md:min-h-12 max-md:min-w-12",
              )}
              onClick={(event) => event.stopPropagation()}
            >
              <IconExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="sr-only">{externalLabel}</span>
            </a>
          ) : null}
          <ChangeRequestActionsMenu link={link} unlink={unlink} testId={testIds?.menu} />
        </div>
      </div>
    </ChangeRequestContextMenu>
  );
}
