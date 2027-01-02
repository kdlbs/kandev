import type { AvailableAgent } from "@/lib/types/http-agents";

// advertisedModelIDs returns the currently advertised model IDs for an agent
// from the host-utility probe cache (empty when the probe has not landed).
export function advertisedModelIDs(availableAgents: AvailableAgent[], agentName: string): string[] {
  const agent = availableAgents.find((a) => a.name === agentName);
  return agent?.model_config?.available_models?.map((m) => m.id) ?? [];
}
