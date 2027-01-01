import { describe, expect, it } from "vitest";
import { terminalWelcome } from "./terminal-runtime";

describe("terminalWelcome", () => {
  it("wraps the demo shell notice between words for narrow terminals", () => {
    const workspaceWelcome = terminalWelcome("/ws/terminal/workspace/demo");
    expect(workspaceWelcome).toContain("Acme Platform workspace");
    expect(workspaceWelcome).toContain(
      "Browser demo shell. Commands run\r\nagainst simulated workspace data.\r\n\r\n",
    );

    const agentWelcome = terminalWelcome("/ws/terminal/session/demo-session-audit");
    expect(agentWelcome).toContain("Mock agent terminal");
    expect(agentWelcome).toContain(
      "Browser demo shell. Commands run\r\nagainst simulated workspace data.\r\n\r\n",
    );
  });
});
