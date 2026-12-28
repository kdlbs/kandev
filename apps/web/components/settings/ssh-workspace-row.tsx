import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import TaskLink from "@/components/routing/task-link";
import type { SSHWorkspace } from "@/lib/types/http-ssh";

export function WorkspaceName({ row }: { row: SSHWorkspace }) {
  const { t, i18n } = useTranslation();
  const cleanup = row.last_cleanup;
  return (
    <div className="min-w-0 space-y-1 break-words [overflow-wrap:anywhere]">
      <p className="font-medium">{row.name}</p>
      <p className="text-xs text-muted-foreground">{row.root}</p>
      <p className="text-xs text-muted-foreground">
        {t("executors:sshWorkspaces_modified", {
          time: new Date(row.modified_at).toLocaleString(i18n.language),
        })}
      </p>
      {row.removal_id && (
        <p className="text-xs text-amber-700 dark:text-amber-400">
          {t("executors:sshWorkspaces_incomplete")}
        </p>
      )}
      {cleanup && (
        <p className="text-xs text-muted-foreground">
          {t("executors:sshWorkspaces_cleanup", {
            outcome: t(`executors:sshWorkspaces_reasons_${cleanup.outcome}`, {
              defaultValue: t("executors:sshWorkspaces_reasons_failed"),
            }),
          })}
          {cleanup.reason && (
            <span>
              {" · "}
              {t(`executors:sshWorkspaces_reasons_${cleanup.reason}`, {
                defaultValue: t("executors:sshWorkspaces_reasons_skipped"),
              })}{" "}
            </span>
          )}
          <time className="block" dateTime={cleanup.at}>
            {new Date(cleanup.at).toLocaleString(i18n.language)}
          </time>
        </p>
      )}
    </div>
  );
}

export function WorkspaceOwner({ row }: { row: SSHWorkspace }) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-1 break-words [overflow-wrap:anywhere]">
      {row.task ? (
        <TaskLink
          taskId={row.task.id}
          className="block underline underline-offset-2 max-md:min-h-11"
        >
          {row.task.title}
        </TaskLink>
      ) : (
        <p>{t("executors:sshWorkspaces_noTask")}</p>
      )}
      <Badge variant="outline">{t(`executors:sshWorkspaces_states_${row.state}`)}</Badge>
      {row.state === "active" && (
        <p className="text-xs text-muted-foreground">{t("executors:sshWorkspaces_archiveFirst")}</p>
      )}
    </div>
  );
}
