import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery } from "@/lib/types/http";
import { AgentRuntimeSummary } from "./agent-runtime-summary";

afterEach(cleanup);

const CODEX_PACKAGE = "@agentclientprotocol/codex-acp";

const CODEX_AGENT: AgentDiscovery = {
  name: "codex-acp",
  supports_mcp: true,
  installation_paths: ["codex"],
  available: true,
  matched_path: "/usr/local/bin/codex",
  cli_version_error: "version command timed out",
};

const CODEX_STATUS: AgentUpdateStatus = {
  agent_name: "codex-acp",
  display_name: "Codex",
  runtime_id: `npm:${CODEX_PACKAGE}`,
  owner: "kandev",
  mechanism: "npm_candidate",
  management: "managed",
  package: CODEX_PACKAGE,
  source: CODEX_PACKAGE,
  available: true,
  enabled: true,
  update_mode: "pinned",
  default_version: "2.14.0",
  effective_version: "2.14.0",
  current_version: "2.13.0",
  latest_version: "2.14.0",
  auto_update: false,
  auto_update_supported: true,
  check_state: "up_to_date",
};

function renderSummary(agent: AgentDiscovery, status?: AgentUpdateStatus) {
  return render(<AgentRuntimeSummary agent={agent} displayName="Codex" status={status} />);
}

// @covers AC-AGENTS-CODEX-SETTINGS-001.1
describe("Codex ACP bridge identity", () => {
  it("names the effective bridge version and ownership, with the package in Diagnostics", () => {
    renderSummary(CODEX_AGENT, CODEX_STATUS);
    const summary = screen.getByTestId("session-runtime-codex-acp");
    expect(summary.textContent).toContain("ACP bridge · 2.14.0");
    expect(summary.textContent).toContain("Managed by Kandev");
    expect(summary.textContent).not.toContain(CODEX_PACKAGE);

    const diagnostics = screen.getByTestId("agent-diagnostics-codex-acp");
    expect(diagnostics.hasAttribute("open")).toBe(false);
    expect(diagnostics.textContent).toContain(`Package: ${CODEX_PACKAGE}`);
    expect(diagnostics.textContent).toContain("Detected local CLI: /usr/local/bin/codex");
    expect(screen.getByTestId("cli-version-codex-acp").textContent).toContain(
      "version command timed out",
    );
  });

  it("keeps the package in Diagnostics when no host CLI evidence exists", () => {
    renderSummary(
      {
        name: "codex-acp",
        supports_mcp: true,
        installation_paths: ["codex"],
        available: true,
        matched_path: null,
      },
      CODEX_STATUS,
    );
    const diagnostics = screen.getByTestId("agent-diagnostics-codex-acp");
    expect(diagnostics.textContent).toContain(`Package: ${CODEX_PACKAGE}`);
    expect(diagnostics.textContent).not.toContain("Detected local CLI");
    expect(screen.queryByTestId("cli-version-codex-acp")).toBeNull();
  });

  it("keeps a missing effective version unknown", () => {
    renderSummary(CODEX_AGENT, { ...CODEX_STATUS, effective_version: "" });
    expect(screen.getByTestId("session-runtime-codex-acp").textContent).toContain(
      "ACP bridge · Unknown version",
    );
  });

  it("never labels an external Codex run as the managed ACP bridge", () => {
    renderSummary(
      { ...CODEX_AGENT, matched_path: null },
      {
        ...CODEX_STATUS,
        source: "native",
        owner: "external",
        mechanism: "native",
        management: "manual",
        managed_fallback: true,
      },
    );
    const summary = screen.getByTestId("session-runtime-codex-acp");
    expect(summary.textContent).toContain("Session runtime: Native CLI");
    expect(summary.textContent).not.toContain("ACP bridge");
    expect(screen.getByTestId("agent-diagnostics-codex-acp").textContent).not.toContain(
      CODEX_PACKAGE,
    );
  });

  it("keeps the package line for other managed runtimes", () => {
    render(
      <AgentRuntimeSummary
        agent={{ ...CODEX_AGENT, name: "claude-acp" }}
        displayName="Claude"
        status={{ ...CODEX_STATUS, agent_name: "claude-acp", package: "@example/claude" }}
      />,
    );
    const summary = screen.getByTestId("session-runtime-claude-acp");
    expect(summary.textContent).toContain("@example/claude · 2.14.0");
    expect(summary.textContent).not.toContain("ACP bridge");
    expect(screen.queryByTestId("session-runtime-package-claude-acp")).not.toBeNull();
  });
});
