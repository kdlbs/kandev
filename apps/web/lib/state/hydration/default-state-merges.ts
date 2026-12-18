import { normalizeAgentProfiles } from "@/lib/api/domains/agent-profile-normalize";
import { hydrateSelectorProfileOptions } from "@/lib/settings/agent-profile-selector-order";
import type { DefaultState } from "../default-state";
import type { HydrationState } from "../store";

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
