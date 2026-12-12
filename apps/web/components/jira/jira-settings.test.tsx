import { StateProvider } from "@/components/state-provider";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { JiraConfig } from "@/lib/types/jira";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";

const mocks = vi.hoisted(() => ({
  deleteConfig: vi.fn(),
  getConfig: vi.fn(),
  setConfig: vi.fn(),
  testConnection: vi.fn(),
  toast: vi.fn(),
}));

let authority = true;
vi.mock("@/hooks/domains/workspace/use-workspace-resource-management", () => ({
  useWorkspaceResourceManagement: () => ({
    canCreate: authority,
    canManage: (resource?: { can_manage?: boolean }) => authority && resource?.can_manage !== false,
  }),
}));
let finePointer = true;
const DELETE_BUTTON_TEST_ID = "jira-delete-button";
const CONFIRM_POPOVER_TEST_ID = "jira-remove-confirm-popover";

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));
vi.mock("@/hooks/domains/integrations/use-integration-availability", () => ({
  INTEGRATION_STATUS_REFRESH_MS: 100_000,
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: finePointer }),
}));
vi.mock("@/components/jira/jira-enabled-control", () => ({
  JiraEnabledControl: () => null,
}));
vi.mock("@/lib/api/domains/jira-api", () => ({
  deleteJiraConfig: mocks.deleteConfig,
  getJiraConfig: mocks.getConfig,
  setJiraConfig: mocks.setConfig,
  testJiraConnection: mocks.testConnection,
}));

import { JiraConnectionSection } from "./jira-settings";

const config: JiraConfig = {
  workspaceId: "workspace-a",
  siteUrl: "https://acme.atlassian.net",
  email: "alice@example.com",
  authMethod: "api_token",
  instanceType: "cloud",
  defaultProjectKey: "PROJ",
  hasSecret: true,
  lastOk: true,
  createdAt: "2026-07-18T00:00:00Z",
  updatedAt: "2026-07-18T00:00:00Z",
};

function renderSection(authenticated = false) {
  return render(
    <StateProvider
      initialState={
        authenticated
          ? {
              auth: {
                mode: "enabled",
                authenticated: true,
                user: {
                  id: "maintainer",
                  email: "maintainer@example.test",
                  display_name: "Maintainer",
                  role: "member",
                  status: "active",
                },
              },
            }
          : undefined
      }
    >
      <SettingsSaveProvider>
        <JiraConnectionSection workspaceId="workspace-a" />
      </SettingsSaveProvider>
    </StateProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.unstubAllGlobals();
  authority = true;
  finePointer = true;
  mocks.getConfig.mockResolvedValue(config);
  mocks.deleteConfig.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("JiraConnectionSection removal", () => {
  it("uses local fine-pointer confirmation and invokes deletion once", async () => {
    const nativeConfirm = vi.fn(() => false);
    vi.stubGlobal("confirm", nativeConfirm);
    renderSection();

    const removeButton = await screen.findByTestId(DELETE_BUTTON_TEST_ID);
    fireEvent.click(removeButton);

    expect(nativeConfirm).not.toHaveBeenCalled();
    const popover = screen.getByTestId(CONFIRM_POPOVER_TEST_ID);
    expect(mocks.deleteConfig).not.toHaveBeenCalled();
    fireEvent.click(within(popover).getByRole("button", { name: "Cancel" }));
    expect(mocks.deleteConfig).not.toHaveBeenCalled();

    fireEvent.click(removeButton);
    fireEvent.click(
      within(screen.getByTestId(CONFIRM_POPOVER_TEST_ID)).getByTestId("jira-remove-confirm"),
    );
    await waitFor(() => expect(mocks.deleteConfig).toHaveBeenCalledTimes(1));
    expect(mocks.deleteConfig).toHaveBeenCalledWith({ workspaceId: "workspace-a" });
  });

  it("uses touch-sized inline confirmation on coarse pointers", async () => {
    finePointer = false;
    renderSection();

    const removeButton = await screen.findByTestId(DELETE_BUTTON_TEST_ID);
    fireEvent.click(removeButton);
    const inline = screen.getByTestId("jira-remove-inline-confirmation");
    expect(screen.queryByTestId(CONFIRM_POPOVER_TEST_ID)).toBeNull();
    expect(within(inline).getByTestId("jira-remove-confirm").className).toContain("h-11");

    fireEvent.click(within(inline).getByRole("button", { name: "Cancel" }));
    expect(mocks.deleteConfig).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId(DELETE_BUTTON_TEST_ID));
    fireEvent.click(
      within(screen.getByTestId("jira-remove-inline-confirmation")).getByTestId(
        "jira-remove-confirm",
      ),
    );
    await waitFor(() => expect(mocks.deleteConfig).toHaveBeenCalledTimes(1));
  });

  it("clears confirmation when polling removes and later restores the configuration", async () => {
    vi.useFakeTimers();
    mocks.getConfig
      .mockResolvedValueOnce(config)
      .mockResolvedValueOnce(null)
      .mockResolvedValueOnce(config);
    renderSection();

    await act(async () => {
      await Promise.resolve();
    });
    fireEvent.click(screen.getByTestId(DELETE_BUTTON_TEST_ID));
    expect(screen.getByTestId(CONFIRM_POPOVER_TEST_ID)).toBeTruthy();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(100_000);
    });
    expect(screen.queryByTestId(DELETE_BUTTON_TEST_ID)).toBeNull();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(100_000);
    });
    expect(screen.getByTestId(DELETE_BUTTON_TEST_ID)).toBeTruthy();
    expect(screen.queryByTestId(CONFIRM_POPOVER_TEST_ID)).toBeNull();
    expect(mocks.deleteConfig).not.toHaveBeenCalled();
  });
});

describe("maintainer connection controls", () => {
  it.each([false, true])(
    "uses server can_manage=%s for authenticated configuration edits",
    async (canManage) => {
      mocks.getConfig.mockResolvedValue({
        ...config,
        team_managed: canManage,
        can_manage: canManage,
      });
      renderSection(true);
      const remove = await screen.findByTestId(DELETE_BUTTON_TEST_ID);
      await waitFor(() =>
        expect((remove.closest("fieldset") as HTMLFieldSetElement).disabled).toBe(!canManage),
      );
      expect(
        screen.getByText(
          canManage ? "Managed by workspace maintainers." : "Managed by the workspace owner.",
        ),
      ).toBeTruthy();
      expect(mocks.deleteConfig).not.toHaveBeenCalled();
    },
  );
});

it("retains Jira Reset after draft authority is revoked", async () => {
  const view = renderSection();
  const token = await screen.findByTestId("jira-secret-input");
  fireEvent.change(token, { target: { value: "retained-draft" } });
  await screen.findByRole("button", { name: "Save changes" });
  authority = false;
  view.rerender(
    <StateProvider>
      <SettingsSaveProvider>
        <JiraConnectionSection workspaceId="workspace-a" />
      </SettingsSaveProvider>
    </StateProvider>,
  );
  expect(screen.getByRole("button", { name: "Save changes" })).toHaveProperty("disabled", true);
  fireEvent.click(screen.getByRole("button", { name: "Reset" }));
  await waitFor(() => expect(token).toHaveProperty("value", ""));
  expect(mocks.setConfig).not.toHaveBeenCalled();
});
