import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WORKSPACE_APPS } from "@/lib/navigation/workspace-apps";
import type { AppState } from "@/lib/state/store";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";
import {
  SettingsWorkspaceCatalogue,
  type SettingsWorkspaceCatalogueStatus,
} from "./settings-workspace-catalogue";
import { WorkspaceAppSettingsPage } from "./workspace-app-settings-page";
import { SettingsSaveProvider } from "./settings-save-provider";

const state = vi.hoisted(() => ({
  workspaces: { activeId: "design", items: [] as WorkspaceItem[] },
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (store: AppState) => unknown) => selector(state as AppState),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => false }));

const TEAM = "Design";
const WORKSPACE_URL = "/settings/workspaces/design";
const RECOVERY = "Manage apps in workspace settings";
const WORKSPACE: WorkspaceItem = {
  id: "design",
  name: TEAM,
  owner_id: "owner",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  scopes: ["workspace.read"],
};

function appPage(status: SettingsWorkspaceCatalogueStatus, retry = vi.fn()) {
  return (
    <SettingsSaveProvider>
      <SettingsWorkspaceCatalogue.Provider value={{ status, retry }}>
        <WorkspaceAppSettingsPage app={WORKSPACE_APPS[0]} />
      </SettingsWorkspaceCatalogue.Provider>
    </SettingsSaveProvider>
  );
}

afterEach(() => {
  cleanup();
  state.workspaces.items = [];
});

describe("workspace app settings", () => {
  it("shows links for a read-only workspace and removes them when access is revoked", () => {
    state.workspaces.items = [WORKSPACE];
    const { rerender } = render(appPage("ready"));
    expect(screen.getByText("Used in")).toBeTruthy();
    expect(screen.getByRole("link", { name: TEAM }).getAttribute("href")).toBe(WORKSPACE_URL);
    expect(screen.getByRole("link", { name: `Workflows in ${TEAM}` }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}/workflows`,
    );
    expect(screen.queryByRole("switch")).toBeNull();
    state.workspaces.items = [];
    rerender(appPage("ready"));
    expect(screen.queryByRole("link", { name: TEAM })).toBeNull();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      "/settings/workspaces",
    );
  });

  it("links to core workspace recovery when the app is off everywhere", () => {
    state.workspaces.items = [{ ...WORKSPACE, app_preferences: { enabled: { kanban: false } } }];
    render(appPage("ready"));
    expect(
      screen.getByRole("heading", { name: "Kanban is off in all your workspaces" }),
    ).toBeTruthy();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}#workspace-apps`,
    );
  });

  it("retains the page title and recovery link when loading fails, then offers retry", () => {
    state.workspaces.items = [WORKSPACE];
    const retry = vi.fn();
    render(appPage("error", retry));
    expect(screen.getByRole("heading", { name: "Kanban", exact: true })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "This page couldn't load" })).toBeTruthy();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}#workspace-apps`,
    );
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();
  });
});
