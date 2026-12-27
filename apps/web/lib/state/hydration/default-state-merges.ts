import { normalizeAgentProfiles } from "@/lib/api/domains/agent-profile-normalize";
import { hydrateSelectorProfileOptions } from "@/lib/settings/agent-profile-selector-order";
import type { DefaultState } from "../default-state";
import type { HydrationState } from "../store";
import { authoritativeSessionIdsAfterHydration } from "../slices/session/authoritative-sessions";

export function mergeHydratedTaskSessionsState(
  defaults: Pick<
    DefaultState,
    "taskSessions" | "taskSessionsByTask" | "pendingActionProjectionsBySessionId"
  >,
  initialState: HydrationState,
): Pick<
  DefaultState,
  "taskSessions" | "taskSessionsByTask" | "pendingActionProjectionsBySessionId"
> {
  return {
    taskSessions: {
      ...defaults.taskSessions,
      ...initialState.taskSessions,
      authoritativeBySessionId: authoritativeSessionIdsAfterHydration(
        initialState,
        defaults.taskSessions.authoritativeBySessionId,
      ),
    },
    taskSessionsByTask: {
      ...defaults.taskSessionsByTask,
      ...initialState.taskSessionsByTask,
      itemsByTaskId: {
        ...defaults.taskSessionsByTask.itemsByTaskId,
        ...initialState.taskSessionsByTask?.itemsByTaskId,
      },
      loadingByTaskId: {
        ...defaults.taskSessionsByTask.loadingByTaskId,
        ...initialState.taskSessionsByTask?.loadingByTaskId,
      },
      loadedByTaskId: {
        ...defaults.taskSessionsByTask.loadedByTaskId,
        ...initialState.taskSessionsByTask?.loadedByTaskId,
      },
      errorByTaskId: {
        ...defaults.taskSessionsByTask.errorByTaskId,
        ...initialState.taskSessionsByTask?.errorByTaskId,
      },
    },
    pendingActionProjectionsBySessionId: {
      ...defaults.pendingActionProjectionsBySessionId,
      ...initialState.pendingActionProjectionsBySessionId,
    },
  };
}

export function mergeHydratedSettingsAgents(
  defaults: DefaultState["settingsAgents"],
  incoming: HydrationState["settingsAgents"],
): DefaultState["settingsAgents"] {
  if (!incoming) return defaults;
  return {
    ...defaults,
    ...incoming,
    items: incoming.items.map(normalizeAgentProfiles),
  };
}

export function mergeHydratedAgentProfiles(
  defaults: DefaultState["agentProfiles"],
  initialState: HydrationState,
): DefaultState["agentProfiles"] {
  const incoming = { ...defaults, ...initialState.agentProfiles };
  const agents = initialState.settingsAgents?.items ?? [];
  return {
    ...incoming,
    items: hydrateSelectorProfileOptions(incoming.items, agents),
  };
}
