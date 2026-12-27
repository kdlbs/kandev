import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SettingsTargetProvider } from "@/components/settings/settings-target-provider";
import { formatDateTime } from "@/lib/i18n/formats";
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
const EXPIRATION_FIELD = "api-tokens-expiration";
const EXPIRATION_SUMMARY_FIELD = "api-tokens-expiration-summary";
const EXPIRATION_DAYS_FIELD = "api-tokens-expiration-days";
const EXPIRATION_ERROR_FIELD = "api-tokens-expiration-error";
const RESULT_EXPIRATION_FIELD = "api-tokens-result-expiration";
const RAW_VALUE_FIELD = "api-tokens-raw-value";
const PERSONAL_ACCESS_OPTION = "Personal access token";
const NO_EXPIRATION = "No expiration";
const CUSTOM_DAYS = "Custom days";
const ESTIMATED_EXPIRY = "Estimated expiry";
const VALID_UNTIL_REVOKED = "Valid until revoked.";
const RETRY_HELPER = "Retry helper";
const TEST_USER = "user";
const TOKEN_TEST_IDS = {
  create: "api-tokens-create",
  type: "api-tokens-type",
  name: "api-tokens-name",
  access: "api-tokens-access",
  workspaceMode: "api-tokens-workspace-mode",
  submit: "api-tokens-mint-submit",
  error: "api-tokens-mint-error",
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
  workspaces: { items: [] as { id: string; name: string; scopes: string[] }[] },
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
    {
      id: "ws-1",
      name: "Homelab",
      scopes: ["workspace.read", "workspace.manage", "task.write", "session.prompt"],
    },
    { id: "ws-2", name: "Lab", scopes: ["workspace.read"] },
  ];
  api.listTokens.mockResolvedValue({ tokens: [] });
  api.mintToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `pat-${name}`,
    record: { id: name, user_id: TEST_USER, name, created_at: TOKEN_CREATED_AT },
  }));
  api.mintExternalAgentToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `agent-${name}`,
    record: {
      id: name,
      user_id: TEST_USER,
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
        ttl_hours: 720,
      }),
    );
    expect(((await screen.findByTestId(RAW_VALUE_FIELD)) as HTMLInputElement).value).toBe(
      "agent-Task triage",
    );
  });

  it("creates an all-accessible management token with explicitly chosen opt-ins", async () => {
    store.auth.user.role = "admin";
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
        ttl_hours: 720,
      }),
    );
    expect(((await screen.findByTestId(RAW_VALUE_FIELD)) as HTMLInputElement).value).toBe(
      "agent-Release helper",
    );
  });

  it("keeps the selected grant draft after a mint failure", async () => {
    api.mintExternalAgentToken.mockRejectedValueOnce(new Error("temporary failure"));
    await chooseExternalAgent();
    fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
      target: { value: RETRY_HELPER },
    });
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.access));
    fireEvent.click(await screen.findByRole("option", { name: MANAGE_ACCESS_OPTION }));
    fireEvent.click(screen.getByRole("checkbox", { name: CONFIGURE_EXECUTION_GRANT }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    expect(await screen.findByTestId(TOKEN_TEST_IDS.error)).not.toBeNull();
    expect((screen.getByTestId(TOKEN_TEST_IDS.name) as HTMLInputElement).value).toBe(RETRY_HELPER);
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
        ttl_hours: 720,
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
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspacesGrant));

    expect(screen.getByTestId(TOKEN_TEST_IDS.profilesGrant).hasAttribute("disabled")).toBe(true);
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
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspaceMode));
    fireEvent.click(await screen.findByRole("option", { name: ALL_WORKSPACES_OPTION }));
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.workspacesGrant));

    expect(screen.queryByTestId(NO_WORKSPACES_TEST_ID)).toBeNull();
    fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));

    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Global profile editor",
        workspace_scope: { mode: "all_accessible" },
        access: "manage",
        management_grants: ["agent_profiles"],
        ttl_hours: 720,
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
          user_id: TEST_USER,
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
          user_id: TEST_USER,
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
          user_id: TEST_USER,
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
          user_id: TEST_USER,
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

async function chooseExpiration(optionName: string) {
  fireEvent.click(screen.getByTestId(EXPIRATION_FIELD));
  fireEvent.click(await screen.findByRole("option", { name: optionName }));
}

async function chooseTokenType(optionName: string) {
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.type));
  fireEvent.click(await screen.findByRole("option", { name: optionName }));
}

async function assertCustomDaysAndTypeReset() {
  await chooseExternalAgent();
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain("30 days");
  expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toContain(ESTIMATED_EXPIRY);

  await chooseExpiration(CUSTOM_DAYS);
  const days = screen.getByTestId(EXPIRATION_DAYS_FIELD) as HTMLInputElement;
  fireEvent.change(days, { target: { value: "366" } });
  expect(screen.getByTestId(EXPIRATION_ERROR_FIELD).textContent).toBe(
    "Enter a whole number from 1 to 365.",
  );
  expect(screen.getByTestId(TOKEN_TEST_IDS.submit).hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
  expect(api.mintExternalAgentToken).not.toHaveBeenCalled();

  fireEvent.change(days, { target: { value: "14" } });
  expect(screen.queryByTestId(EXPIRATION_ERROR_FIELD)).toBeNull();
  expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toContain(ESTIMATED_EXPIRY);
  await chooseExpiration(NO_EXPIRATION);
  expect(screen.queryByTestId(EXPIRATION_DAYS_FIELD)).toBeNull();
  expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toBe(VALID_UNTIL_REVOKED);
  await chooseExpiration(CUSTOM_DAYS);
  expect((screen.getByTestId(EXPIRATION_DAYS_FIELD) as HTMLInputElement).value).toBe("14");

  await chooseTokenType(PERSONAL_ACCESS_OPTION);
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain(NO_EXPIRATION);
  expect(screen.queryByTestId(EXPIRATION_DAYS_FIELD)).toBeNull();
  await chooseTokenType(EXTERNAL_AGENT_OPTION);
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain("30 days");
  await chooseExpiration(CUSTOM_DAYS);
  expect((screen.getByTestId(EXPIRATION_DAYS_FIELD) as HTMLInputElement).value).toBe("");
}

async function assertRetryKeepsSelection() {
  await chooseExternalAgent();
  fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
    target: { value: RETRY_HELPER },
  });
  await chooseExpiration("7 days");
  api.mintExternalAgentToken.mockRejectedValueOnce(new Error("unsupported lifetime"));
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
  expect(await screen.findByTestId(TOKEN_TEST_IDS.error)).not.toBeNull();
  expect((screen.getByTestId(TOKEN_TEST_IDS.name) as HTMLInputElement).value).toBe(RETRY_HELPER);
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain("7 days");
  expect(api.mintExternalAgentToken).not.toHaveBeenCalledWith(
    expect.objectContaining({ ttl_hours: 720 }),
  );

  const savedExpiry = "2026-02-01T10:00:00Z";
  api.mintExternalAgentToken.mockResolvedValueOnce({
    token: "agent-Retry helper",
    record: {
      id: RETRY_HELPER,
      user_id: TEST_USER,
      name: RETRY_HELPER,
      kind: "external_agent",
      created_at: TOKEN_CREATED_AT,
      expires_at: savedExpiry,
      workspace_id: "ws-1",
      workspace_name: WORKSPACE_NAME,
      access: "read",
      status: "active",
    },
  });
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
  await screen.findByTestId(RAW_VALUE_FIELD);
  expect(api.mintExternalAgentToken).toHaveBeenLastCalledWith({
    name: RETRY_HELPER,
    workspace_id: "ws-1",
    access: "read",
    ttl_hours: 168,
  });
  expect(screen.getByTestId(RESULT_EXPIRATION_FIELD).textContent).toContain(
    formatDateTime(savedExpiry),
  );
}

async function assertExplicitNoExpirationAndDismissalReset() {
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.create));
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain(NO_EXPIRATION);
  await chooseTokenType(EXTERNAL_AGENT_OPTION);
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain("30 days");
  await chooseExpiration(NO_EXPIRATION);
  expect(screen.getByTestId(EXPIRATION_SUMMARY_FIELD).textContent).toBe(VALID_UNTIL_REVOKED);
  fireEvent.change(screen.getByTestId(TOKEN_TEST_IDS.name), {
    target: { value: "Always on" },
  });
  api.mintExternalAgentToken.mockResolvedValueOnce({
    token: "agent-Always on",
    record: {
      id: "Always on",
      user_id: TEST_USER,
      name: "Always on",
      kind: "external_agent",
      created_at: TOKEN_CREATED_AT,
      expires_at: null,
      workspace_id: "ws-1",
      workspace_name: WORKSPACE_NAME,
      access: "read",
      status: "active",
    },
  });
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.submit));
  await screen.findByTestId(RAW_VALUE_FIELD);
  expect(api.mintExternalAgentToken).toHaveBeenLastCalledWith({
    name: "Always on",
    workspace_id: "ws-1",
    access: "read",
    ttl_hours: 0,
  });
  expect(screen.getByTestId(RESULT_EXPIRATION_FIELD).textContent).toBe(NO_EXPIRATION);
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.create));
  await chooseTokenType(EXTERNAL_AGENT_OPTION);
  await chooseExpiration(CUSTOM_DAYS);
  fireEvent.change(screen.getByTestId(EXPIRATION_DAYS_FIELD), {
    target: { value: "30" },
  });
  fireEvent.keyDown(document, { key: "Escape" });
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  fireEvent.click(screen.getByTestId(TOKEN_TEST_IDS.create));
  expect(screen.getByTestId(EXPIRATION_FIELD).textContent).toContain(NO_EXPIRATION);
  expect(screen.queryByTestId(EXPIRATION_DAYS_FIELD)).toBeNull();
}

// @covers AC-AUTH-AUTH-001.18
// @covers AC-AUTH-AUTH-001.19
// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8
describe("external token expiration", () => {
  it("validates custom days and resets on type change", assertCustomDaysAndTypeReset);
  it("preserves the selected lifetime after a rejected submission", assertRetryKeepsSelection);
  it(
    "submits explicit No expiration and resets on dismissal",
    assertExplicitNoExpirationAndDismissalReset,
  );
});
