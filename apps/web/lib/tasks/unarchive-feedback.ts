import type { UnarchiveTaskResponse } from "@/lib/api/domains/kanban-api";
import { t } from "@/lib/i18n";

export type UnarchiveToastPayload = {
  title: string;
  description: string;
  variant?: "success";
  duration?: number;
};

const warningToastDurationMs = 10_000;

const branchStatusOrder = ["changed", "missing", "unknown"] as const;
type WarningBranchStatus = (typeof branchStatusOrder)[number];

function displayBranch(branch: string, repository: string | undefined, includeRepository: boolean) {
  return includeRepository && repository ? `${repository}: ${branch}` : branch;
}

function branchWarning(branches: string[], status: WarningBranchStatus): string {
  const visible = branches.slice(0, 3);
  const remaining = branches.length - visible.length;
  const names =
    visible.join(", ") +
    (remaining > 0 ? ` ${t("tasks:unarchiveMoreBranches", { count: remaining })}` : "");

  if (status === "changed") return t("tasks:unarchivedBranchesChanged", { branches: names });
  if (status === "missing") return t("tasks:unarchivedBranchesNotFound", { branches: names });
  return t("tasks:unarchivedBranchesUnchecked", { branches: names });
}

export function unarchiveToastPayload(result: UnarchiveTaskResponse): UnarchiveToastPayload {
  const recovery = result.recovery ?? [];
  const restoredSubtasks = Math.max(0, (result.unarchived_ids?.length ?? 0) - 1);
  const title =
    restoredSubtasks > 0
      ? t("tasks:taskAndSubtasksUnarchived", { count: restoredSubtasks })
      : t("tasks:taskUnarchived");
  const warnings: string[] = [];

  if (result.follow_up_incomplete) {
    warnings.push(t("tasks:unarchiveRelatedDataNotRestored"));
  }
  if ((result.workspace_recovery ?? []).some((workspace) => workspace.status === "failed")) {
    warnings.push(t("tasks:unarchiveWorkspaceFilesNotRestored"));
  }

  const includeRepository = new Set(recovery.map((item) => item.repository_id)).size > 1;
  for (const status of branchStatusOrder) {
    const branches = recovery
      .filter((item) => item.status === status)
      .map((item) =>
        displayBranch(item.branch, item.repository_name ?? item.repository_id, includeRepository),
      );
    if (branches.length > 0) warnings.push(branchWarning(branches, status));
  }

  if (warnings.length > 0) {
    return { title, description: warnings.join("\n"), duration: warningToastDurationMs };
  }

  return {
    title,
    description: t("tasks:unarchivedTaskRestored"),
    variant: "success",
  };
}
