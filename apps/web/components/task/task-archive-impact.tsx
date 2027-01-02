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

  // Popover and inline confirmations render this inside a paragraph, so it uses phrasing content.
  return (
    <span data-testid="task-archive-impact" className="block min-w-0 space-y-2">
      {repositories.length > 0 && (
        <span className="block min-w-0 rounded-md bg-muted px-3 py-2">
          <strong className="block font-semibold text-foreground">
            {t("task:archiveImpactTitle")}
          </strong>
          <span role="list" className="block min-w-0 [overflow-wrap:anywhere]">
            {repositories.map((repository, index) => {
              const label = repository.branch
                ? `${repository.name} (${repository.branch})`
                : repository.name;
              const isUnknown = repository.state === "unknown";
              return (
                <span
                  role="listitem"
                  key={`${repository.repository_id}:${repository.branch ?? ""}:${index}`}
                  className={isUnknown ? "block text-muted-foreground" : "block text-foreground"}
                >
                  {isUnknown
                    ? t("task:archiveImpactUnknown", { repository: label })
                    : t("task:archiveImpactFiles", {
                        repository: label,
                        count: repository.changed_files,
                      })}
                </span>
              );
            })}
          </span>
        </span>
      )}
      {showBlockedSubtaskDetails && (
        <span className="block min-w-0 rounded-md bg-muted px-3 py-2 text-foreground [overflow-wrap:anywhere]">
          {t("task:archiveBlockedSubtasks", { count: blocked_subtasks })}
        </span>
      )}
    </span>
  );
}
