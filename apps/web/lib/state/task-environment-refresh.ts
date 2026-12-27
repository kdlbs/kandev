import type { WebSocketClient } from "@/lib/ws/client";

export type RefreshEventSource = Pick<WebSocketClient, "on">;

export type RefreshTargets = {
  /** A reload result or a newly started agent for this session changes its applied environment. */
  sessionId?: string;
  workspaceId?: string;
  repositoryIds?: string[];
  executorProfileId?: string;
  agentProfileId?: string;
};

const RELOAD_DELAY_MS = 300;

function payloadRecord(payload: unknown): Record<string, unknown> | null {
  return payload && typeof payload === "object" && !Array.isArray(payload)
    ? (payload as Record<string, unknown>)
    : null;
}

function payloadId(payload: unknown): string | undefined {
  const value = payloadRecord(payload);
  const profile = payloadRecord(value?.profile);
  return (value?.id as string | undefined) ?? (profile?.id as string | undefined);
}

/**
 * Coalesces authorized profile, attached repository, and secret notifications.
 * Secret notifications either carry a matching workspace_id or are a
 * workspace-less owner-routed Global/single-user signal.
 */
export function subscribeEnvironmentRefresh(
  client: RefreshEventSource,
  targets: RefreshTargets,
  reload: () => void,
): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const schedule = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => {
      timer = undefined;
      reload();
    }, RELOAD_DELAY_MS);
  };
  const forProfile = (id: string | undefined) => (message: { payload: unknown }) => {
    if (id && payloadId(message.payload) === id) schedule();
  };
  const forRepository = (message: { payload: unknown }) => {
    const payload = payloadRecord(message.payload);
    const repositoryId = payload?.id;
    const workspaceId = payload?.workspace_id;
    if (
      typeof repositoryId === "string" &&
      typeof workspaceId === "string" &&
      workspaceId === targets.workspaceId &&
      targets.repositoryIds?.includes(repositoryId)
    ) {
      schedule();
    }
  };
  const forSecret = (message: { payload: unknown }) => {
    const payload = payloadRecord(message.payload);
    if (!payload) return;
    const keys = Object.keys(payload);
    if (keys.length === 0) {
      schedule();
      return;
    }
    if (keys.length !== 1 || keys[0] !== "workspace_id") return;
    const workspaceId = payload.workspace_id;
    if (typeof workspaceId !== "string" || workspaceId.length === 0) return;
    if (workspaceId !== targets.workspaceId) return;
    schedule();
  };
  const forReload = (message: { payload: unknown }) => {
    const payload = payloadRecord(message.payload);
    const finished = payload?.state === "succeeded" || payload?.state === "failed";
    if (finished && targets.sessionId && payload?.session_id === targets.sessionId) schedule();
  };
  const forStarted = (message: { payload: unknown }) => {
    const payload = payloadRecord(message.payload);
    if (!targets.sessionId || payload?.session_id !== targets.sessionId) return;
    if (payload.old_state === "STARTING" && payload.new_state !== "STARTING") schedule();
  };
  const executor = forProfile(targets.executorProfileId);
  const agent = forProfile(targets.agentProfileId);
  const unsubscribes = [
    client.on("repository.updated", forRepository),
    client.on("executor.profile.updated", executor),
    client.on("executor.profile.deleted", executor),
    client.on("agent.profile.updated", agent),
    client.on("agent.profile.deleted", agent),
    client.on("secret.changed", forSecret),
    client.on("session.environment_reload", forReload),
    client.on("session.state_changed", forStarted),
  ];
  return () => {
    if (timer) clearTimeout(timer);
    for (const unsubscribe of unsubscribes) unsubscribe();
  };
}

export type EnvironmentReloadInputs = {
  sessionState?: string;
  taskEnvironmentId: string | null;
};

/** Conflict metadata belongs to the session's current environment and state. */
export function environmentReloadKey(inputs: EnvironmentReloadInputs): string {
  return [inputs.sessionState, inputs.taskEnvironmentId].map((part) => part ?? "").join(":");
}
