import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { AvailableAgent } from "@/lib/types/http";
import { StepAgents } from "./step-agents";

const setup = vi.hoisted(() => ({
  installJobs: {} as Record<string, unknown>,
  initiatedInstallJobIds: {} as Record<string, string>,
  checks: {},
  install: vi.fn(),
  checkSignIn: vi.fn(),
}));

vi.mock("@/hooks/domains/settings/use-agent-setup", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useAgentSetup: () => setup,
}));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => true }));
vi.mock("@/components/onboarding/onboarding-agent-row", () => ({
  OnboardingAgentRow: ({ agent }: { agent: AvailableAgent }) => (
    <div data-testid={`ready-list-${agent.name}`} />
  ),
}));
vi.mock("@/components/onboarding/onboarding-install-section", () => ({
  OnboardingInstallSection: ({ agents }: { agents: AvailableAgent[] }) =>
    agents.map((agent) => <div key={agent.name} data-testid={`install-list-${agent.name}`} />),
}));

function installed(checkedAt?: string) {
  return {
    name: "claude-acp",
    display_name: "Claude",
    available: true,
    host_setup: { state: "ready", checked_at: checkedAt },
    model_config: { status: "ok", available_models: [] },
  } as unknown as AvailableAgent;
}

function renderStep(agent: AvailableAgent) {
  setup.initiatedInstallJobIds = { "claude-acp": "job-1" };
  setup.installJobs = {
    "claude-acp": { job_id: "job-1", status: "succeeded", finished_at: "2026-11-01T00:00:00Z" },
  };
  render(
    <StepAgents
      availableAgents={[agent]}
      tools={[]}
      agentSettings={{}}
      loading={false}
      onUpdateSetting={vi.fn()}
    />,
  );
}

afterEach(cleanup);

describe("StepAgents install started in this visit", () => {
  it("stays in the install section until the first check lands", () => {
    renderStep(installed("2026-10-01T00:00:00Z"));

    expect(screen.getByTestId("install-list-claude-acp")).toBeTruthy();
    expect(screen.queryByTestId("ready-list-claude-acp")).toBeNull();
  });

  it("joins the agent list once that check lands", () => {
    renderStep(installed("2026-12-01T00:00:00Z"));

    expect(screen.getByTestId("ready-list-claude-acp")).toBeTruthy();
    expect(screen.queryByTestId("install-list-claude-acp")).toBeNull();
  });
});
