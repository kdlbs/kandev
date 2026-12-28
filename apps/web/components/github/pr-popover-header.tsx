"use client";

import { useTranslation } from "react-i18next";
import type { ChangeRequestUnlinkAction } from "@/components/integrations/change-request-link-menu";
import { ChangeRequestPopoverHeader } from "@/components/integrations/change-request-popover-header";
import type { TaskPR } from "@/lib/types/github";
import { prLink } from "./pr-link";

export function PRPopoverHeader({
  pr,
  onOpenDetailPanel,
  unlink,
}: {
  pr: TaskPR;
  onOpenDetailPanel?: () => void;
  unlink?: ChangeRequestUnlinkAction;
}) {
  const { t } = useTranslation();
  const title = `#${pr.pr_number} ${pr.pr_title || t("github:untitledPr")}`;
  return (
    <ChangeRequestPopoverHeader
      title={title}
      byline={[pr.repo, pr.author_login?.trim()].filter(Boolean).join(" · ")}
      link={prLink(pr, t)}
      unlink={unlink}
      externalLabel={t("github:openPr")}
      onOpenDetails={onOpenDetailPanel}
      openDetailsLabel={t("github:openDetails", { title })}
    />
  );
}
