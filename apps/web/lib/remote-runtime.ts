const REMOTE_EXECUTION_RUNTIMES = new Set([
  "sprites",
  "ssh",
  "remote_docker",
  "k8s",
  "plugin_remote",
]);

export function isRemoteExecutionRuntime(runtime: string | null | undefined): boolean {
  return Boolean(runtime && REMOTE_EXECUTION_RUNTIMES.has(runtime));
}
