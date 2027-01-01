import type { TFunction } from "i18next";
import type { ChangeRequestLink } from "@/components/integrations/change-request-link-menu";
import type { TaskPR } from "@/lib/types/github";

export function prLink(pr: TaskPR, t: TFunction): ChangeRequestLink {
  const repo = pr.owner ? `${pr.owner}/${pr.repo}` : pr.repo;
  return {
    url: pr.pr_url,
    openLabel: t("github:openOnGithub"),
    actionsLabel: t("github:prActions"),
    unlinkLabel: t("github:removeFromTask", { repo, prnumber: pr.pr_number }),
  };
}
