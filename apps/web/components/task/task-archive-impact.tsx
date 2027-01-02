import type { ArchivePreflightResult } from "@/hooks/use-archive-preflight";
import { useTranslation } from "react-i18next";

export function TaskArchiveImpact({
  preflight,
  showBlockedSubtasks,
}: {
  preflight: ArchivePreflightResult;
  showBlockedSubtasks: boolean;
}) {
  const { t } = useTranslation();
  if (preflight.status !== "resolved") return null;

  const { repositories, blocked_subtasks } = preflight.data;
  const showBlockedSubtaskDetails = showBlockedSubtasks && blocked_subtasks > 0;
  if (repositories.length === 0 && !showBlockedSubtaskDetails) return null;

  return (
    <div data-testid="task-archive-impact" className="min-w-0 space-y-2">
      {repositories.length > 0 && (
        <div className="min-w-0 rounded-md bg-muted/50 px-3 py-2">
          <p className="font-medium">{t("task:archiveImpactTitle")}</p>
          <ul className="min-w-0 break-words">
            {repositories.map((repository, index) => {
              const label = repository.branch
                ? `${repository.name} (${repository.branch})`
                : repository.name;
              return (
                <li key={`${repository.repository_id}:${repository.branch ?? ""}:${index}`}>
                  {repository.state === "unknown"
                    ? t("task:archiveImpactUnknown", { repository: label })
                    : t("task:archiveImpactFiles", {
                        repository: label,
                        count: repository.changed_files,
                      })}
                </li>
              );
            })}
          </ul>
        </div>
      )}
      {showBlockedSubtaskDetails && (
        <p className="min-w-0 break-words rounded-md bg-muted/50 px-3 py-2">
          {t("task:archiveBlockedSubtasks", { count: blocked_subtasks })}
        </p>
      )}
    </div>
  );
}
