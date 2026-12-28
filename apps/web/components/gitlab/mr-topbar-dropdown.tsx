"use client";

import Link from "@/components/routing/app-link";
import { IconExternalLink, IconGitMerge, IconPlus, IconUnlink } from "@tabler/icons-react";
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import type { TaskMR } from "@/lib/types/gitlab";
import { MRAutomationControls } from "./mr-automation-controls";

function MRDropdownActions({
  taskId,
  mr,
  onUnlink,
}: {
  taskId: string;
  mr: TaskMR;
  onUnlink: (associationId: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <DropdownMenuItem asChild className="cursor-pointer">
        <Link href={mr.mr_url} target="_blank" rel="noopener noreferrer">
          <IconExternalLink className="h-4 w-4" /> {t("gitlab:openInGitlab")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuItem
        className="cursor-pointer text-destructive focus:text-destructive"
        onSelect={() => onUnlink(mr.id)}
      >
        <IconUnlink className="h-4 w-4" />
        {t("gitlab:unlink")}
        {mr.mr_iid}
      </DropdownMenuItem>
      {/* The automation switches are per-MR, so each linked MR gets its
          own group here rather than one shared group for the task. */}
      <DropdownMenuSeparator />
      <MRAutomationControls taskId={taskId} mr={mr} />
    </>
  );
}

export function MRDropdownList({
  taskId,
  mrs,
  canLink,
  onOpenReview,
  onUnlink,
  onLink,
  onReviewSelected,
  reviewOnly = false,
}: {
  taskId: string;
  mrs: TaskMR[];
  canLink: boolean;
  onOpenReview: (mr: TaskMR) => void;
  onUnlink: (associationId: string) => void;
  onLink: () => void;
  /** Called after a review selection so a hosting menu can close. */
  onReviewSelected?: () => void;
  /** The hover popover owns the per-MR actions, so only list the reviews. */
  reviewOnly?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenuContent align="end" className="w-72">
      {mrs.map((mr) => (
        <div key={mr.id}>
          <DropdownMenuItem
            className="cursor-pointer"
            onSelect={() => {
              onOpenReview(mr);
              onReviewSelected?.();
            }}
          >
            <IconGitMerge className="h-4 w-4" />
            <span className="min-w-0 truncate">
              {t("gitlab:review")} {mr.project_path}!{mr.mr_iid}
            </span>
          </DropdownMenuItem>
          {reviewOnly ? null : <MRDropdownActions taskId={taskId} mr={mr} onUnlink={onUnlink} />}
        </div>
      ))}
      {canLink ? (
        <>
          <DropdownMenuSeparator />
          <DropdownMenuItem className="cursor-pointer" onSelect={onLink}>
            <IconPlus className="h-4 w-4" />
            {t("gitlab:linkAnotherMergeRequest")}
          </DropdownMenuItem>
        </>
      ) : null}
    </DropdownMenuContent>
  );
}
