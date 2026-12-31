import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import type { AgentUpdateStatus } from "@/lib/api";
import type { AgentDiscovery } from "@/lib/types/http";
import { AgentRuntimeInfo } from "./agent-runtime-summary";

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

function openRuntimeDetails(
  agent: AgentDiscovery,
  status: AgentUpdateStatus,
  displayName = "Codex",
) {
  const anchor = document.createElement("button");
  document.body.appendChild(anchor);
  render(
    <AgentRuntimeInfo
      agent={agent}
      displayName={displayName}
      status={status}
      open
      onOpenChange={() => undefined}
      anchorRef={{ current: anchor }}
      onCloseAutoFocus={() => undefined}
    />,
  );
}

// @covers AC-AGENTS-CODEX-SETTINGS-001.1
describe("Codex ACP bridge identity", () => {
  it("shows effective bridge details alongside local CLI diagnostics", () => {
    openRuntimeDetails(CODEX_AGENT, CODEX_STATUS);
    const summary = screen.getByTestId("session-runtime-codex-acp");
    expect(summary.textContent).toContain("ACP bridge · 2.14.0");
    expect(summary.textContent).toContain("Managed by Kandev");
    expect(summary.textContent).toContain(CODEX_PACKAGE);

    const diagnostics = screen.getByTestId("agent-diagnostics-codex-acp");
    expect(diagnostics.textContent).not.toContain(CODEX_PACKAGE);
    expect(diagnostics.textContent).toContain("/usr/local/bin/codex");
    expect(screen.getByTestId("cli-version-codex-acp").textContent).toContain(
      "version command timed out",
    );
  });

  it("shows the bridge package when no host CLI evidence exists", () => {
    openRuntimeDetails(
      {
        name: "codex-acp",
        supports_mcp: true,
        installation_paths: ["codex"],
        available: true,
        matched_path: null,
      },
      CODEX_STATUS,
    );
    expect(screen.getByTestId("session-runtime-package-codex-acp").textContent).toBe(CODEX_PACKAGE);
    expect(screen.queryByTestId("agent-diagnostics-codex-acp")).toBeNull();
  });

  it("keeps a missing effective version unknown", () => {
    openRuntimeDetails(CODEX_AGENT, { ...CODEX_STATUS, effective_version: "" });
    expect(screen.getByTestId("session-runtime-codex-acp").textContent).toContain(
      "ACP bridge · Unknown version",
    );
  });

  it("never labels an external Codex run as the managed ACP bridge", () => {
    openRuntimeDetails(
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
    expect(summary.textContent).toContain("Native CLI");
    expect(summary.textContent).not.toContain("ACP bridge");
    expect(screen.queryByTestId("session-runtime-package-codex-acp")).toBeNull();
  });

  it("keeps the package line for other managed runtimes", () => {
    openRuntimeDetails(
      { ...CODEX_AGENT, name: "claude-acp" },
      { ...CODEX_STATUS, agent_name: "claude-acp", package: "@example/claude" },
      "Claude",
    );
    const summary = screen.getByTestId("session-runtime-claude-acp");
    expect(summary.textContent).toContain("@example/claude · 2.14.0");
    expect(summary.textContent).not.toContain("ACP bridge");
    expect(screen.queryByTestId("session-runtime-package-claude-acp")).not.toBeNull();
  });
});
