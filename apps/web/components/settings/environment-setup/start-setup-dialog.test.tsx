/* eslint-disable max-lines-per-function, sonarjs/no-duplicate-string -- scenario tests share one dialog fixture. */
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const apiMocks = vi.hoisted(() => ({
  evaluate: vi.fn(),
}));
const AGENT_PROFILES = vi.hoisted(() => [
  {
    id: "agent-claude",
    label: "Claude Code",
    agent_id: "claude",
    agent_name: "Claude",
    cli_passthrough: false,
    enabled: true,
  },
  {
    id: "agent-codex",
    label: "Codex",
    agent_id: "codex",
    agent_name: "Codex",
    cli_passthrough: false,
    enabled: true,
  },
]);

vi.mock("@/lib/api/domains/environment-setup-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/domains/environment-setup-api")>();
  return { ...actual, evaluateEnvironmentSetupReadiness: apiMocks.evaluate };
});
vi.mock("@/components/routing/app-link", () => ({
  default: ({ href, children, ...props }: { href: string; children: React.ReactNode }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: () => true,
}));
vi.mock("@/components/task-create-dialog-options", () => ({
  useAgentProfileOptions: (profiles: Array<{ id: string; label: string }>) =>
    profiles.map(({ id, label }) => ({ value: id, label, renderLabel: () => label })),
}));
vi.mock("./environment-setup-options", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./environment-setup-options")>();
  const workspace = { id: "ws-1", name: "Product" };
  const repository = {
    id: "repo-1",
    workspace_id: "ws-1",
    name: "kandev",
    default_branch: "main",
  };
  const secondRepository = {
    id: "repo-2",
    workspace_id: "ws-1",
    name: "docs-site",
    default_branch: "main",
  };
  return {
    ...actual,
    useEnvironmentSetupWorkspaces: () => [workspace],
    useWorkspaceRepositories: () => ({
      repositories: [repository, secondRepository],
      loading: false,
    }),
    useWorkflowAgentNames: () => ({ "agent-codex": ["Feature"] }),
    useAgentProfileOptions: () => AGENT_PROFILES,
  };
});
import { StartSetupDialog } from "./start-setup-dialog";

function readyResponse(agentId: string) {
  return {
    blocked: false,
    agents: [
      {
        agent_profile_id: agentId,
        agent_name: agentId,
        state: "ready",
        blocked: false,
        warn: false,
      },
    ],
  };
}

async function pickRepositories() {
  fireEvent.click(await screen.findByTestId("environment-setup-repository-select"));
  fireEvent.click(await screen.findByTestId("environment-setup-repository-repo-1"));
  fireEvent.click(await screen.findByTestId("environment-setup-repository-repo-2"));
}

beforeEach(() => {
  vi.clearAllMocks();
  apiMocks.evaluate.mockImplementation(
    async (_profileId: string, input: { agent_profile_id: string }) =>
      readyResponse(input.agent_profile_id),
  );
});
afterEach(cleanup);

describe("StartSetupDialog", () => {
  it("groups workflow agents and keeps secondary options under More options", async () => {
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        onStart={vi.fn(async () => ({}))}
      />,
    );

    fireEvent.click(screen.getByTestId("environment-setup-agent-select"));
    expect(await screen.findByText("Used in your workflows")).toBeTruthy();
    expect(screen.getByText("Other agents")).toBeTruthy();
    expect(screen.queryByText(/From workflow/)).toBeNull();

    fireEvent.click(screen.getByTestId("environment-setup-more-options"));
    expect(screen.getByTestId("environment-setup-extra-instructions")).toBeTruthy();
  });

  it("starts a setup task with selected repositories, agent and test agents", async () => {
    const onStart = vi.fn(async () => ({}));
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        onStart={onStart}
      />,
    );
    expect(screen.queryByTestId("environment-setup-workspace")).toBeNull();
    await pickRepositories();
    fireEvent.click(screen.getByTestId("environment-setup-agents-to-test"));
    fireEvent.click(await screen.findByTestId("environment-setup-test-agent-agent-claude"));
    fireEvent.click(screen.getByTestId("environment-setup-more-options"));
    fireEvent.change(screen.getByTestId("environment-setup-extra-instructions"), {
      target: { value: "Use pnpm" },
    });
    const submit = screen.getByTestId("environment-setup-start-submit") as HTMLButtonElement;
    await waitFor(() => expect(submit.disabled).toBe(false));
    fireEvent.click(submit);
    await waitFor(() => expect(onStart).toHaveBeenCalledTimes(1));
    expect(onStart).toHaveBeenCalledWith({
      workspace_id: "ws-1",
      repositories: [
        { repository_id: "repo-1", base_branch: "main" },
        { repository_id: "repo-2", base_branch: "main" },
      ],
      agent_profile_id: "agent-codex",
      agent_profile_ids: ["agent-claude"],
      extra_instructions: "Use pnpm",
      replace: false,
    });
  });

  it("blocks starting when the setup agent has no credentials and links credentials", async () => {
    apiMocks.evaluate.mockImplementation(
      async (_profileId: string, input: { agent_profile_id: string }) => ({
        blocked: input.agent_profile_id === "agent-codex",
        agents: [
          {
            agent_profile_id: input.agent_profile_id,
            agent_name: "Codex",
            state: input.agent_profile_id === "agent-codex" ? "missing_credentials" : "ready",
            blocked: input.agent_profile_id === "agent-codex",
            warn: false,
          },
        ],
      }),
    );
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        onStart={vi.fn()}
      />,
    );
    await pickRepositories();
    const error = await screen.findByTestId("environment-setup-agent-credentials-error");
    expect(error.textContent).toContain("Codex");
    expect(screen.getByTestId("environment-setup-start-submit").hasAttribute("disabled")).toBe(
      true,
    );
    expect(
      screen
        .getAllByRole("link", { name: "Add credentials" })
        .some((link) =>
          link
            .getAttribute("href")
            ?.includes(
              "/settings/executors/profile-1#setting-executor-profile-profile-1-remote-credentials",
            ),
        ),
    ).toBe(true);
  });

  it("keeps the setup agent unchecked until readiness resolves", async () => {
    const pending: Array<() => void> = [];
    apiMocks.evaluate.mockImplementation(
      (_profileId: string, input: { agent_profile_id: string }) =>
        new Promise((resolve) => {
          pending.push(() => resolve(readyResponse(input.agent_profile_id)));
        }),
    );
    const onStart = vi.fn(async () => ({}));
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        onStart={onStart}
      />,
    );
    await pickRepositories();
    const submit = screen.getByTestId("environment-setup-start-submit") as HTMLButtonElement;
    await waitFor(() => expect(pending.length).toBeGreaterThan(0));
    expect(submit.disabled).toBe(true);
    expect(screen.getByText("Checking credentials...")).toBeTruthy();
    expect(screen.queryByText("Credentials ready")).toBeNull();
    pending.forEach((resolve) => resolve());
    await waitFor(() => expect(screen.getByText("Credentials ready")).toBeTruthy());
    await waitFor(() => expect(submit.disabled).toBe(false));
  });

  it("retries a failed readiness check before enabling setup", async () => {
    let calls = 0;
    apiMocks.evaluate.mockImplementation(
      async (_profileId: string, input: { agent_profile_id: string }) => {
        calls += 1;
        if (calls === 1) throw new Error("readiness unavailable");
        return readyResponse(input.agent_profile_id);
      },
    );
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        onStart={vi.fn(async () => ({}))}
      />,
    );
    await pickRepositories();
    const error = await screen.findByTestId("environment-setup-agent-credentials-error");
    expect(error.textContent).toContain("Could not check credentials");
    const submit = screen.getByTestId("environment-setup-start-submit") as HTMLButtonElement;
    expect(submit.disabled).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Check again" }));
    await waitFor(() => expect(screen.getByText("Credentials ready")).toBeTruthy());
    await waitFor(() => expect(submit.disabled).toBe(false));
  });

  it("offers the active setup task and requires confirmation to replace it", async () => {
    const onStart = vi.fn(async () => ({}));
    const onCancelRun = vi.fn(async () => ({}));
    render(
      <StartSetupDialog
        open
        onOpenChange={vi.fn()}
        profileId="profile-1"
        profileName="Cloud dev"
        activeRun={{
          id: "run-1",
          executor_profile_id: "profile-1",
          workspace_id: "ws-1",
          task_id: "task-setup",
          session_id: "session-1",
          agent_profile_ids: [],
          status: "active",
          created_at: "2026-12-20T10:00:00Z",
          updated_at: "2026-12-20T10:00:00Z",
        }}
        onStart={onStart}
        onCancelRun={onCancelRun}
      />,
    );
    expect(await screen.findByTestId("environment-setup-active-run-notice")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Open active setup" }).getAttribute("href")).toBe(
      "/t/task-setup",
    );
    await pickRepositories();
    const submit = screen.getByTestId("environment-setup-start-submit") as HTMLButtonElement;
    await waitFor(() => expect(submit.disabled).toBe(true));
    fireEvent.click(
      within(screen.getByTestId("environment-setup-active-run-notice")).getByRole("button", {
        name: "Replace active setup",
      }),
    );
    await waitFor(() => expect(submit.disabled).toBe(false));
    fireEvent.click(submit);
    await waitFor(() =>
      expect(onStart).toHaveBeenCalledWith(expect.objectContaining({ replace: true })),
    );
  });
});
