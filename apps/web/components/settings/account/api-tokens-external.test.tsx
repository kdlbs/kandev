import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SettingsTargetProvider } from "@/components/settings/settings-target-provider";
import { ApiTokens } from "./api-tokens";

const api = vi.hoisted(() => ({
  listTokens: vi.fn(),
  mintToken: vi.fn(),
  mintExternalAgentToken: vi.fn(),
  revokeToken: vi.fn(),
}));
vi.mock("@/lib/api/domains/auth-api", () => api);

const store = vi.hoisted(() => ({
  auth: { mode: "enabled" },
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
  fireEvent.click(screen.getByTestId("api-tokens-create"));
  fireEvent.click(screen.getByTestId("api-tokens-type"));
  fireEvent.click(await screen.findByRole("option", { name: "External agent" }));
  await screen.findByTestId("api-tokens-workspace");
}

beforeEach(async () => {
  store.auth.mode = "enabled";
  api.listTokens.mockResolvedValue({ tokens: [] });
  api.mintToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `pat-${name}`,
    record: { id: name, user_id: "user", name, created_at: "2026-01-01T00:00:00Z" },
  }));
  api.mintExternalAgentToken.mockImplementation(async ({ name }: { name: string }) => ({
    token: `agent-${name}`,
    record: {
      id: name,
      user_id: "user",
      name,
      kind: "external_agent",
      created_at: "2026-01-01T00:00:00Z",
      workspace_id: "ws-1",
      workspace_name: "Homelab",
      access: "create",
      status: "active",
    },
  }));
  renderTokens();
  await screen.findByTestId("api-tokens-empty");
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("external agent token creation", () => {
  it("selects a workspace and access level and shows the automation notice", async () => {
    await chooseExternalAgent();
    expect(screen.queryByTestId("api-tokens-type")).not.toBeNull();
    fireEvent.change(screen.getByTestId("api-tokens-name"), { target: { value: "Dot" } });
    fireEvent.click(screen.getByTestId("api-tokens-access"));
    fireEvent.click(await screen.findByRole("option", { name: "Submit tasks" }));
    expect(await screen.findByTestId("api-tokens-automation-notice")).not.toBeNull();
    fireEvent.click(screen.getByTestId("api-tokens-mint-submit"));
    await waitFor(() =>
      expect(api.mintExternalAgentToken).toHaveBeenCalledWith({
        name: "Dot",
        workspace_id: "ws-1",
        access: "create",
      }),
    );
    expect(((await screen.findByTestId("api-tokens-raw-value")) as HTMLInputElement).value).toBe(
      "agent-Dot",
    );
  });

  it("keeps the personal access default for existing flows", async () => {
    fireEvent.click(screen.getByTestId("api-tokens-create"));
    fireEvent.change(screen.getByTestId("api-tokens-name"), { target: { value: "Script" } });
    fireEvent.click(screen.getByTestId("api-tokens-mint-submit"));
    await waitFor(() => expect(api.mintToken).toHaveBeenCalledWith({ name: "Script" }));
    expect(api.mintExternalAgentToken).not.toHaveBeenCalled();
  });

  it("shows the enablement prompt when authentication is disabled", async () => {
    store.auth.mode = "disabled";
    cleanup();
    renderTokens();
    expect(await screen.findByTestId("api-tokens-disabled")).not.toBeNull();
    expect(screen.queryByTestId("api-tokens-card")).not.toBeNull();
    expect(screen.queryByTestId("api-tokens-create")).toBeNull();
  });

  it("renders workspace, access, and status for external rows", async () => {
    cleanup();
    api.listTokens.mockResolvedValue({
      tokens: [
        {
          id: "expired",
          user_id: "user",
          name: "Dot",
          kind: "external_agent",
          created_at: "2026-01-01T00:00:00Z",
          workspace_id: "ws-1",
          workspace_name: "Homelab",
          access: "create_and_start",
          status: "expired",
          expires_at: "2026-02-01T00:00:00Z",
        },
      ],
    });
    renderTokens();
    const row = await screen.findByTestId("api-tokens-row");
    expect(row.textContent).toContain("Homelab");
    expect(row.textContent).toContain("Submit tasks and request launch");
    expect(await screen.findByTestId("api-tokens-status")).not.toBeNull();
    expect(screen.getByTestId("api-tokens-revoke")).not.toBeNull();
  });
});
