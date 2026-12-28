import type { TFunction } from "i18next";
import type { ChangeRequestLink } from "@/components/integrations/change-request-link-menu";
import type { TaskMR } from "@/lib/types/gitlab";

/** DOM-safe identity: an IID is only unique within its project. */
export function mrKey(mr: TaskMR): string {
  return `${mr.project_path.replace(/[^a-zA-Z0-9_-]/g, "-")}-${mr.mr_iid}`;
}

export function mrLink(mr: TaskMR, t: TFunction): ChangeRequestLink {
  return {
    url: mr.mr_url,
    openLabel: t("gitlab:openInGitlab"),
    actionsLabel: t("gitlab:mrActions"),
    unlinkLabel: t("gitlab:mrPopoverUnlink", { mriid: mr.mr_iid }),
  };
}
