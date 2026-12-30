const HOST_SETUP_AGENT_NAMES = new Set(["claude-acp", "codex-acp", "codex-app-server"]);

export function isHostSetupAgent(name: string): boolean {
  return HOST_SETUP_AGENT_NAMES.has(name);
}
