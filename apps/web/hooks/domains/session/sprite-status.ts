import type { RemoteExecutorStatusData } from "./remote-executor-status-resource";

export function spriteState(status: RemoteExecutorStatusData | null) {
  if (status?.shutdown_confirmed) return "stopped";
  if (status?.remote_status_error) return "unknown";
  switch (status?.remote_state?.toLowerCase()) {
    case "warm":
      return "standby";
    case "cold":
      return "sleeping";
    case "running":
      return status?.is_agent_running === false ? "disconnected" : "running";
    case "stopped":
      return "stopped";
    default:
      return "unknown";
  }
}

export const spriteLabels = {
  sleeping: "task:spriteSleeping",
  standby: "task:spriteStandby",
  disconnected: "task:recoveryConnectionDisconnected",
  running: "task:sessionStatusRunning",
  stopped: "task:recoveryConnectionStopped",
  unknown: "task:unknown",
} as const;
