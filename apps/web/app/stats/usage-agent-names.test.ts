import { describe, expect, it } from "vitest";
import { canonicalUsageAgentId, usageAgentFilterValue, usageAgentLabel } from "./usage-agent-names";

describe("usage agent names", () => {
  it("removes only a known connection suffix and resolves installed display names", () => {
    const agents = [{ name: "codex", display_name: "Codex CLI" }];

    expect(canonicalUsageAgentId("codex-acp")).toBe("codex");
    expect(canonicalUsageAgentId("codex-app-server")).toBe("codex");
    expect(canonicalUsageAgentId("my-acp-agent")).toBe("my-acp-agent");
    expect(usageAgentLabel("codex-acp", agents, (key) => key)).toBe("Codex CLI");
  });

  it("keeps removed agents readable and localizes unknown agents", () => {
    expect(usageAgentLabel("codex-app-server", [], (key) => key)).toBe("Codex");
    expect(usageAgentLabel("claude-acp", [], (key) => key)).toBe("Claude");
    expect(usageAgentLabel("deleted-agent-app-server", [], (key) => key)).toBe("deleted-agent");
    expect(usageAgentLabel("", [], (key) => key)).toBe("common:unknown");
    expect(usageAgentFilterValue("")).toBe("unknown");
  });
});
