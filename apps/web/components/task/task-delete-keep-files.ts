import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";
export { resolveTaskDeleteKeepFilesState } from "@/lib/task-delete-keep-files";

export type KeepFilesExplanationKey =
  | "task:deleteKeepFilesInfoHost"
  | "task:deleteKeepFilesInfoHostContainer"
  | "task:deleteKeepFilesInfoRemote"
  | "task:deleteKeepFilesInfoBulk";

export function getKeepFilesExplanation(
  isBulkOperation: boolean,
  scope?: TaskDeletePreflightScope,
): { key: KeepFilesExplanationKey; executor?: string } | null {
  if (isBulkOperation) return { key: "task:deleteKeepFilesInfoBulk" };
  const task = scope?.task;
  if (!task) return null;

  const keys = {
    host: "task:deleteKeepFilesInfoHost",
    host_container: "task:deleteKeepFilesInfoHostContainer",
    remote: "task:deleteKeepFilesInfoRemote",
  } as const;
  const key = task.location ? keys[task.location] : undefined;
  if (!key) return null;
  return {
    key,
    ...(task.location === "remote"
      ? { executor: task.executor_name.trim() || task.executor_type.trim() }
      : {}),
  };
}
