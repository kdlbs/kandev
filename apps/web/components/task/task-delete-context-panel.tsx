import type { ReactNode } from "react";
import { Badge } from "@kandev/ui/badge";
import type {
  TaskDeletePreflightScope,
  TaskDeletePreflightTaskScope,
} from "@/lib/api/domains/kanban-api";
import { useTranslation } from "react-i18next";

type TaskDeleteContextPanelProps = {
  scope?: TaskDeletePreflightScope;
  loading: boolean;
  hasMultipleRoots: boolean;
  keepFiles: boolean;
};

export function TaskDeleteContextPanel({
  scope,
  loading,
  hasMultipleRoots,
  keepFiles,
}: TaskDeleteContextPanelProps) {
  const { t } = useTranslation();
  if (hasMultipleRoots || scope?.task === null) return null;
  if (!scope?.task) return loading ? <ContextPlaceholder /> : null;

  const task = scope.task;
  const executorRow = renderExecutor(
    task,
    t("task:deleteContextRunsOn"),
    t("task:deleteContextThisMachine"),
    t("task:deleteContextContainerLocation"),
    t("task:deleteContextRemote"),
  );
  if (
    !executorRow &&
    task.folders.length === 0 &&
    (task.worktree_removed_folders?.length ?? 0) === 0 &&
    task.repositories.length === 0
  ) {
    return null;
  }

  return (
    <section
      aria-label={t("task:deleteContextPanelLabel")}
      data-testid="task-delete-context-panel"
      className="min-w-0 space-y-2 rounded-md border bg-muted/20 p-3"
    >
      {executorRow}
      <FolderContextRow task={task} keepFiles={keepFiles} />
      <RepositoryContextRow task={task} />
    </section>
  );
}

function FolderContextRow({
  task,
  keepFiles,
}: {
  task: TaskDeletePreflightTaskScope;
  keepFiles: boolean;
}) {
  const { t } = useTranslation();
  const folders = [
    ...task.folders.map((folder) => ({ folder, removedWithWorktree: false })),
    ...(task.worktree_removed_folders ?? []).map((folder) => ({
      folder,
      removedWithWorktree: true,
    })),
  ];
  if (folders.length === 0) return null;

  return (
    <ContextRow label={t("task:deleteContextFiles")}>
      <ul className="space-y-0.5">
        {folders.map(({ folder, removedWithWorktree }) => (
          <li
            key={folder.local_path}
            title={folder.local_path}
            className="break-all font-mono text-xs"
          >
            {folder.local_path}
            {removedWithWorktree && !keepFiles ? (
              <span className="ml-2 font-sans text-muted-foreground">
                {t("task:deleteContextRemovedWithWorktree")}
              </span>
            ) : null}
          </li>
        ))}
      </ul>
    </ContextRow>
  );
}

function RepositoryContextRow({ task }: { task: TaskDeletePreflightTaskScope }) {
  const { t } = useTranslation();
  if (task.repositories.length === 0) return null;

  return (
    <ContextRow label={t("task:deleteContextRepository")}>
      <ul className="space-y-0.5">
        {task.repositories.map((repository, index) => (
          <li
            key={`${repository.name ?? ""}:${repository.branch ?? ""}:${index}`}
            className="break-all"
          >
            {repository.name ? <span>{repository.name}</span> : null}
            {repository.branch ? (
              <span className={repository.name ? "ml-2 text-muted-foreground" : undefined}>
                {repository.branch}
              </span>
            ) : null}
          </li>
        ))}
      </ul>
    </ContextRow>
  );
}

function renderExecutor(
  task: TaskDeletePreflightTaskScope,
  runsOnLabel: string,
  hostLocation: string,
  containerLocation: string,
  remoteLabel: string,
) {
  const executorName = task.executor_name.trim() || task.executor_type.trim();
  if (!executorName || !task.location) return null;
  let location: string | undefined;
  if (task.location === "host") location = hostLocation;
  if (task.location === "host_container") location = containerLocation;

  return (
    <ContextRow label={runsOnLabel}>
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        <span className="min-w-0 break-words">{executorName}</span>
        {location ? (
          <>
            <span aria-hidden="true" className="text-muted-foreground">
              ·
            </span>
            <span className="text-muted-foreground">{location}</span>
          </>
        ) : null}
        {task.location === "remote" ? <Badge variant="secondary">{remoteLabel}</Badge> : null}
      </div>
    </ContextRow>
  );
}

function ContextRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid min-w-0 gap-1 sm:grid-cols-[7rem_minmax(0,1fr)] sm:items-start sm:gap-3">
      <div className="text-xs font-medium text-muted-foreground">{label}</div>
      <div className="min-w-0 text-sm">{children}</div>
    </div>
  );
}

function ContextPlaceholder() {
  const { t } = useTranslation();
  return (
    <div
      role="status"
      aria-label={t("task:deleteContextLoading")}
      data-testid="task-delete-context-loading"
      className="space-y-2 rounded-md border bg-muted/20 p-3"
    >
      <div className="h-3 w-2/5 animate-pulse rounded bg-muted" />
      <div className="h-3 w-3/4 animate-pulse rounded bg-muted" />
    </div>
  );
}
