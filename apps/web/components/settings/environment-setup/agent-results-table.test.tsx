import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { EnvironmentSetupAgentResult } from "@/lib/api/domains/environment-setup-api";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      agentProfiles: {
        items: [
          { id: "agent-good", agent_id: "claude", label: "Claude Code" },
          { id: "agent-bad", agent_id: "codex", label: "Codex" },
          { id: "agent-custom", agent_id: "custom", label: "Custom CLI" },
        ],
      },
    }),
}));
vi.mock("@/components/routing/app-link", () => ({
  default: ({ href, children, ...props }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));

import { AgentResultsTable } from "./agent-results-table";

function result(overrides: Partial<EnvironmentSetupAgentResult>): EnvironmentSetupAgentResult {
  return {
    executor_profile_id: "profile-1",
    agent_profile_id: "agent-good",
    installed: "passed",
    signed_in: "passed",
    prompted: "passed",
    unsupported: false,
    config_fingerprint: "fp",
    checked_at: "2026-12-21T10:00:00Z",
    ...overrides,
  };
}

afterEach(cleanup);

describe("AgentResultsTable", () => {
  it("renders passed, failed and unsupported agents with their own actions", () => {
    const onTestAgain = vi.fn();
    render(
      <AgentResultsTable
        results={[
          result({}),
          result({
            agent_profile_id: "agent-bad",
            signed_in: "failed",
            prompted: "not_run",
            message: "login required",
          }),
          result({
            agent_profile_id: "agent-custom",
            installed: "not_run",
            signed_in: "not_run",
            prompted: "not_run",
            unsupported: true,
            message: "no unattended prompt support",
          }),
        ]}
        onTestAgain={onTestAgain}
      />,
    );
    expect(screen.getAllByText("Claude Code").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Codex").length).toBeGreaterThan(0);
    expect(screen.getAllByText("login required").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Needs attention: a test level failed").length).toBeGreaterThan(0);
    expect(screen.getByText("Cannot be tested automatically")).toBeTruthy();
    expect(screen.getByText("no unattended prompt support")).toBeTruthy();
    expect(screen.getAllByTestId("environment-setup-agent-add-credentials").length).toBeGreaterThan(
      0,
    );
    expect(screen.queryByTestId("environment-setup-test-agent-agent-custom")).toBeNull();

    fireEvent.click(screen.getAllByTestId("environment-setup-test-agent-agent-bad")[0]);
    expect(onTestAgain).toHaveBeenCalledWith("agent-bad");
    expect(screen.getByText(/small amount of the agent/)).toBeTruthy();
  });

  it("offers Test agents for the selected list", () => {
    const onTestAll = vi.fn();
    render(<AgentResultsTable results={[result({})]} onTestAll={onTestAll} />);
    fireEvent.click(screen.getByTestId("environment-setup-test-all-agents"));
    expect(onTestAll).toHaveBeenCalledTimes(1);
  });

  it("renders an empty state before any agent was checked", () => {
    render(<AgentResultsTable results={[]} />);
    expect(screen.getByText(/No agent results yet/)).toBeTruthy();
  });
});
