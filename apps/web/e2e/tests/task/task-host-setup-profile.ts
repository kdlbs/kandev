import type { ApiClient } from "../../helpers/api-client";

export async function createHostSetupProfile(
  apiClient: ApiClient,
  name: string,
  agentName = "claude-acp",
) {
  const [{ agents }, available] = await Promise.all([
    apiClient.listAgents(),
    apiClient.listAvailableAgents(),
  ]);
  const agent = agents.find((candidate) => candidate.name === agentName);
  if (!agent) throw new Error(`${agentName} must be enabled with KANDEV_MOCK_PROVIDERS`);

  const model = available.agents.find((candidate) => candidate.name === agent.name)?.model_config
    .default_model;
  const profile = await apiClient.createAgentProfile(agent.id, name, {
    model: model || "mock-fast",
    cli_passthrough: false,
  });
  return {
    id: profile.id,
    name: profile.name,
    cleanup: () => apiClient.deleteAgentProfile(profile.id, true),
  };
}
