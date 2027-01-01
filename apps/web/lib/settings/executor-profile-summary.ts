import type { ExecutorProfile } from "@/lib/types/http";

const SUMMARY_KEYS: Record<string, string> = {
  local: "executors:profileSummaryLocal",
  worktree: "executors:profileSummaryWorktree",
  local_docker: "executors:profileSummaryDocker",
  remote_docker: "executors:profileSummaryRemoteDocker",
  ssh: "executors:profileSummarySsh",
  k8s: "executors:profileSummaryKubernetes",
};

/**
 * One line on where a profile runs. Sprites profiles name their version and
 * memory, because those are what tell two of them apart.
 */
export function executorProfileSummary(
  type: string,
  profile: Pick<ExecutorProfile, "config">,
  typeLabel: string,
  t: (key: string) => string,
): string {
  if (type !== "sprites") {
    const key = SUMMARY_KEYS[type];
    return key ? t(key) : typeLabel;
  }
  const version2 = profile.config?.sprites_version?.trim() === "2";
  const memory = profile.config?.sprites_max_ram_gb?.trim();
  return [
    typeLabel,
    t(version2 ? "executors:spriteVersion2" : "executors:spriteVersion1"),
    ...(version2 && memory ? [`${memory} GB`] : []),
  ].join(", ");
}
