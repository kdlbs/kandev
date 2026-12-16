import type { WebSocketClient } from "@/lib/ws/client";

export type RefreshEventSource = Pick<WebSocketClient, "on">;

export type RefreshTargets = { executorProfileId?: string; agentProfileId?: string };

const RELOAD_DELAY_MS = 300;

function payloadId(payload: unknown): string | undefined {
  const value = payload as { id?: string; profile?: { id?: string } } | null;
  return value?.id ?? value?.profile?.id;
}

/**
 * Reloads the panel after profile events that name the session's profiles and
 * after any secret change, once per burst. Returns the unsubscribe function.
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
  const executor = forProfile(targets.executorProfileId);
  const agent = forProfile(targets.agentProfileId);
  const unsubscribes = [
    client.on("executor.profile.updated", executor),
    client.on("executor.profile.deleted", executor),
    client.on("agent.profile.updated", agent),
    client.on("agent.profile.deleted", agent),
    client.on("secret.changed", schedule),
  ];
  return () => {
    if (timer) clearTimeout(timer);
    for (const unsubscribe of unsubscribes) unsubscribe();
  };
}

export type EnvironmentReloadInputs = {
  sessionState?: string;
  taskEnvironmentId: string | null;
  /** Set when a reset deleted the session's environment, including one from another tab. */
  resetEnvironmentId?: string;
};

/**
 * Env files and the reset-needed check belong to the session's current
 * environment, so they reload when its state, identity, or reset marker changes.
 */
export function environmentReloadKey(inputs: EnvironmentReloadInputs): string {
  return [inputs.sessionState, inputs.taskEnvironmentId, inputs.resetEnvironmentId]
    .map((part) => part ?? "")
    .join(":");
}
