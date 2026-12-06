import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SettingsTargetProvider } from "@/components/settings/settings-target-provider";
import { ApiTokens } from "./api-tokens";

const WORKSPACE_NAME = vi.hoisted(() => "Homelab");
const TOKEN_CREATED_AT = "2026-01-01T00:00:00Z";
const EXTERNAL_AGENT_OPTION = "External agent";
const MANAGE_ACCESS_OPTION = "Manage Kandev";
const CONFIGURE_EXECUTION_GRANT = "Configure agent execution";
const PERMANENT_DELETION_GRANT = "Permanent deletion";
const ALL_WORKSPACES_OPTION = "All workspaces I can access";
const EMPTY_TOKENS_TEST_ID = "api-tokens-empty";
const NO_WORKSPACES_TEST_ID = "api-tokens-no-workspaces";
const TOKEN_TEST_IDS = {
  create: "api-tokens-create",
  type: "api-tokens-type",
  name: "api-tokens-name",
  access: "api-tokens-access",
  workspaceMode: "api-tokens-workspace-mode",
  submit: "api-tokens-mint-submit",
  error: "api-tokens-mint-error",
  tasksGrant: "api-tokens-management-tasks",
  sessionsGrant: "api-tokens-management-sessions",
  workspacesGrant: "api-tokens-management-workspaces",
  profilesGrant: "api-tokens-management-agent-profiles",
  configureExecution: "api-tokens-management-configure-execution",
  delete: "api-tokens-management-delete",
};

const api = vi.hoisted(() => ({
  listTokens: vi.fn(),
  mintToken: vi.fn(),
  mintExternalAgentToken: vi.fn(),
  revokeToken: vi.fn(),
}));
vi.mock("@/lib/api/domains/auth-api", () => api);

const store = vi.hoisted(() => ({
  auth: { mode: "enabled", user: { role: "member" } },
  workspaces: {
    items: [
      { id: "ws-1", name: "Homelab" },
      { id: "ws-2", name: "Lab" },
    ],
  },
}));
vi.mock("@/components/state-provider", () => ({
  useOptionalAppStore: (selector: (state: typeof store) => unknown) => selector(store),
}));

function renderTokens() {
  render(
    <SettingsTargetProvider>
      <SettingsSaveProvider>
        <TooltipProvider>
          <ApiTokens />
        </TooltipProvider>
      </SettingsSaveProvider>
    </SettingsTargetProvider>,
  );
}

async function chooseExternalAgent() {
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.create));
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.type));
  fireEvent.click(await screen.findByRole("option", { name: EXTERNAL_AGENT_OPTION }));
  await screen.findByTestId(TOKEN_TEST_IDS.workspaceMode);
}

beforeEach(async () => {
  store.auth.mode = "enabled";
  store.auth.user.role = "member";
  store.workspaces.items = [
    { id: "ws-1", name: "Homelab" },
    { id: "ws-2", name: "Lab" },
  ];
  api.listTokens.mockResolvedValue({ tokens: [] });
  api.mintToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `pat-${name}`,
    record: { id: name, user_id: "user", name, created_at: TOKEN_CREATED_AT },
  }));
  api.mintExternalAgentToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `agent-${name}`,
    record: {
      id: name,
      user_id: "user",
      name,
      kind: "external_agent",
      created_at: TOKEN_CREATED_AT,
      workspace_id: "ws-1",
      workspace_name: WORKSPACE_NAME,
      access: "create",
      status: "active",
    },
  }));
  renderTokens();
  await screen.findByTestId(EMPTY_TOKENS_TEST_ID);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

// @covers AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.5
describe("external agent token creation", () => {
  it("selects a workspace and access level and shows the automation notice", async () => {
    await chooseExternalAgent();
    expect(screen.queryByTestId(TOKEN_TEST_IDS.type)).not.toBeNull();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), { target: { value: "Task triage" } });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: "Submit tasks" }));
    expect(await screen.findByTestId("api-tokens-automation-notice")).not.toBeNull();
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Task triage",
        workspace_id: "ws-1",
        access: "create",
      }),
    );
    expect(((await screen.findByTestId("api-tokens-raw-value")) as HTMLInputElement).value).toBe(
      "agent-Task triage",
    );
  });

  it("creates an all-accessible management token with explicitly chosen opt-ins", async () => {
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: "Release helper" },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));

    expect(
      (screen.getByRole("checkbox", { name: "Tasks" }) as HTMLButtonElement).dataset.state,
    ).toBe("checked");
    expect(
      (screen.getByRole("checkbox", { name: CONFIGURE_EXECUTION_GRANT }) as HTMLButtonElement)
        .dataset.state,
    ).toBe("unchecked");
    expect(
      (screen.getByRole("checkbox", { name: PERMANENT_DELETION_GRANT }) as HTMLButtonElement)
        .dataset.state,
    ).toBe("unchecked");

    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));
    fireEvent.click(screen.getByRole("checkbox", { name: CONFIGURE_EXECUTION_GRANT }));
    fireEvent.click(screen.getByRole("checkbox", { name: PERMANENT_DELETION_GRANT }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Release helper",
        workspace_scope: { mode: "all_accessible" },
        access: "manage",
        management_grants: [
          "tasks",
          "sessions",
          "workspaces",
          "agent_profiles",
          "configure_execution",
          "delete",
        ],
      }),
    );
    expect(((await screen.findByTestId("api-tokens-raw-value")) as HTMLInputElement).value).toBe(
      "agent-Release helper",
    );
  });

  it("keeps the selected grant draft after a mint failure", async () => {
    api.mintExternalAgentToken.mockRejectedValueOnce(new Error("temporary failure"));
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: "Retry helper" },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));
    fireEvent.click(screen.getByRole("checkbox", { name: CONFIGURE_EXECUTION_GRANT }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    expect(await screen.findByTestId(TOKEN_TEST_IDS.error)).not.toBeNull();
    expect((screen.getByTestId(TOKEN_TEST_IDS.name) as HTMLInputElement).value).toBe(
      "Retry helper",
    );
    expect((screen.getByTestId(TOKEN_TEST_IDS.access) as HTMLButtonElement).textContent).toBe(
      MANAGE_ACCESS_OPTION,
    );
    expect(
      (screen.getByRole("checkbox", { name: CONFIGURE_EXECUTION_GRANT }) as HTMLButtonElement)
        .dataset.state,
    ).toBe("checked");
    expect(screen.getByTestId(TOKEN_TEST_IDS.submit).hasAttribute("disabled")).toBe(false);
  });

  it("requires at least one selected workspace before issuing a scoped token", async () => {
    await chooseExternalAgent();
    fireEvent.click(screen.getByRole("checkbox", { name: WORKSPACE_NAME }));

    expect(await screen.findByTestId("api-tokens-workspace-error")).not.toBeNull();
    expect(screen.getByTestId(TOKEN_TEST_IDS.submit).hasAttribute("disabled")).toBe(true);
    expect(api.mintExternalAgentToken).not.toHaveBeenCalled();
  });
});

describe("external management tokens without workspaces", () => {
  it("allows a member to mint a workspace-management token with no current workspaces", async () => {
    cleanup();
    store.workspaces.items = [];
    renderTokens();
    await screen.findByTestId(EMPTY_TOKENS_TEST_ID);
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: "Workspace bootstrap" },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.tasksGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.sessionsGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.profilesGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));

    expect(screen.queryByTestId(NO_WORKSPACES_TEST_ID)).toBeNull();
    expect(screen.getByTestId(TOKEN_TEST_IDS.submit).hasAttribute("disabled")).toBe(false);
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Workspace bootstrap",
        workspace_scope: { mode: "all_accessible" },
        access: "manage",
        management_grants: ["workspaces"],
      }),
    );
  });

  it("keeps zero-workspace profile-only minting restricted to admins", async () => {
    cleanup();
    store.workspaces.items = [];
    renderTokens();
    await screen.findByTestId(EMPTY_TOKENS_TEST_ID);
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: "Profile editor" },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.tasksGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.sessionsGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspacesGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));

    expect(screen.getByTestId(NO_WORKSPACES_TEST_ID)).not.toBeNull();
    expect(screen.getByTestId(TOKEN_TEST_IDS.submit).hasAttribute("disabled")).toBe(true);
    expect(api.mintExternalAgentToken).not.toHaveBeenCalled();

    cleanup();
    store.auth.user.role = "admin";
    renderTokens();
    await screen.findByTestId(EMPTY_TOKENS_TEST_ID);
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: "Global profile editor" },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.tasksGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.sessionsGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspacesGrant));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));

    expect(screen.queryByTestId(NO_WORKSPACES_TEST_ID)).toBeNull();
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Global profile editor",
        workspace_scope: { mode: "all_accessible" },
        access: "manage",
        management_grants: ["agent_profiles"],
      }),
    );
  });
});

describe("API token existing behavior", () => {
  it("keeps the personal access default for existing flows", async () => {
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.create));
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), { target: { value: "Script" } });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
    await waitFor(() => expect(api.mintToken).toHaveBeenCalledWith({ name: "Script" }));
    expect(api.mintExternalAgentToken).not.toHaveBeenCalled();
  });

  it("shows the enablement prompt when authentication is disabled", async () => {
    store.auth.mode = "disabled";
    cleanup();
    renderTokens();
    expect(await screen.findByTestId("api-tokens-disabled")).not.toBeNull();
    expect(screen.queryByTestId("api-tokens-card")).not.toBeNull();
    expect(screen.queryByTestId(TOKEN_TEST_IDS.create)).toBeNull();
  });
});

describe("external token list", () => {
  it("renders workspace, access, and status for external rows", async () => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "expired",
          user_id: "user",
          name: "Old runner",
          kind: "external_agent",
          created_at: TOKEN_CREATED_AT,
          workspace_id: "ws-1",
          workspace_name: WORKSPACE_NAME,
          access: "create_and_start",
          status: "expired",
          expires_at: "2026-02-01T00:00:00Z",
        },
      ],
    });
    renderTokens();
    const row = await screen.findByTestId("api-tokens-row");
    expect(row.textContent).toContain(WORKSPACE_NAME);
    expect(row.textContent).toContain("Submit tasks and request launch");
    expect(await screen.findByTestId("api-tokens-status")).not.toBeNull();
    expect(screen.getByTestId("api-tokens-revoke")).not.toBeNull();
  });

  // @covers AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.5
  it("shows visible selected workspaces, issued grants, and read-only access after permission loss", async () => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "managed",
          user_id: "user",
          name: "Release helper",
          kind: "external_agent",
          created_at: TOKEN_CREATED_AT,
          workspace_name: "Old hidden workspace name",
          access: "manage",
          workspace_scope: { mode: "selected", workspace_ids: ["ws-1", "private-ws"] },
          workspace_names: [WORKSPACE_NAME],
          unavailable_workspace_count: 1,
          management_grants: ["tasks", "delete"],
          can_manage: false,
          status: "active",
          expires_at: "2026-02-01T00:00:00Z",
        },
      ],
    });
    renderTokens();

    const row = await screen.findByTestId("api-tokens-row");
    expect(row.textContent).toContain(WORKSPACE_NAME);
    expect(screen.getByTestId("api-tokens-unavailable-workspaces").textContent).toContain("1");
    expect(row.textContent).toContain(MANAGE_ACCESS_OPTION);
    expect(row.textContent).toContain("Tasks");
    expect(row.textContent).toContain(PERMANENT_DELETION_GRANT);
    expect(row.textContent).toContain("Read-only access");
    expect(row.textContent).not.toContain("private-ws");
    expect(row.textContent).not.toContain("Old hidden workspace name");
    expect(screen.getByTestId("api-tokens-revoke")).not.toBeNull();
  });

  it("hides a legacy workspace name when the workspace is unavailable", async () => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "unavailable",
          user_id: "user",
          name: "Old helper",
          kind: "external_agent",
          created_at: TOKEN_CREATED_AT,
          workspace_name: "Hidden workspace",
          access: "read",
          status: "workspace_unavailable",
        },
      ],
    });
    renderTokens();

    const row = await screen.findByTestId("api-tokens-row");
    expect(row.textContent).toContain("Workspace unavailable");
    expect(row.textContent).not.toContain("Hidden workspace");
  });
});

describe("inactive management tokens", () => {
  it.each([
    { status: "expired", names: [WORKSPACE_NAME] },
    { status: "workspace_unavailable", names: [] },
  ])("omits the read-only label for a $status management token", async ({ status, names }) => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "inactive",
          user_id: "user",
          name: "Managed token",
          kind: "external_agent",
          created_at: TOKEN_CREATED_AT,
          access: "manage",
          workspace_scope: { mode: "selected", workspace_ids: ["ws-1"] },
          workspace_names: names,
          unavailable_workspace_count: 1 - names.length,
          management_grants: ["tasks"],
          can_manage: false,
          status,
        },
      ],
    });
    renderTokens();

    expect(await screen.findByTestId("api-tokens-status")).not.toBeNull();
    expect(screen.queryByTestId("api-tokens-read-only-access")).toBeNull();
  });
});
