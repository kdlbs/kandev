import { describe, expect, it } from "vitest";
import { isCopilotConnectorWarning } from "./session-notices";

// @covers AC-AGENTS-ACP-SESSION-EVENTS-003.14
describe("isCopilotConnectorWarning", () => {
  const notice = {
    agent_type: "copilot-acp",
    severity: "warning" as const,
    title:
      "Connected Connectors could not be loaded; existing local and self-hosted MCP servers remain available.",
  };

  it("recognizes live and reloaded notices without connector details", () => {
    expect(isCopilotConnectorWarning(notice)).toBe(true);
    expect(isCopilotConnectorWarning({ ...notice, condition: "", description: "" })).toBe(true);
  });

  it.each([
    { agent_type: "claude-acp" },
    { severity: "error" as const },
    { condition: "managed_plugins" },
    { description: "Connector X is unavailable" },
    { title: `${notice.title} Sign in again.` },
  ])("preserves ordinary presentation for %j", (change) => {
    expect(isCopilotConnectorWarning({ ...notice, ...change })).toBe(false);
  });
});
