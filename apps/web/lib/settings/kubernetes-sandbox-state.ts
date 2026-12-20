const SANDBOX_STATE_LABEL_KEYS: Record<string, string> = {
  running: "executors:kubernetesSessionRunning",
  pausing: "executors:kubernetesSandboxPausing",
  paused: "executors:kubernetesSandboxPaused",
  starting: "executors:kubernetesSessionStarting",
  terminating: "executors:kubernetesRetentionTerminating",
  missing: "executors:kubernetesRetentionMissing",
};

export function sandboxStateLabel(value: string | undefined, t: (key: string) => string): string {
  return t(SANDBOX_STATE_LABEL_KEYS[value ?? ""] ?? "executors:kubernetesStatusUnknown");
}
