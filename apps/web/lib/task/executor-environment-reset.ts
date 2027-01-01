import type { TaskEnvironment } from "@/lib/api/domains/task-environment-api";

export function shouldShowResetEnvironmentAction(env: TaskEnvironment | null): boolean {
  return !env || env.executor_type !== "k8s" || env.status === "failed";
}
