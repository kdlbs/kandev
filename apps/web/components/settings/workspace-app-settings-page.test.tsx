import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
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
    expect(screen.getByRole("heading", { name: "Workspaces" })).toBeTruthy();
    expect(screen.getByText(TEAM)).toBeTruthy();
    expect(screen.queryByRole("link", { name: TEAM })).toBeNull();
    expect(screen.queryByRole("link", { name: "Manage apps" })).toBeNull();
    expect(screen.getByRole("link", { name: `Workflows in ${TEAM}` }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}/workflows`,
    );
    expect(screen.queryByRole("switch")).toBeNull();
    state.workspaces.items = [];
    rerender(appPage("ready"));
    expect(screen.queryByText(TEAM)).toBeNull();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      "/settings/workspaces",
    );
  });

  it("puts the current workspace first, sorts the rest, and links to canonical settings", () => {
    state.workspaces.items = [
      { ...WORKSPACE, id: "zulu", name: "Zulu" },
      { ...WORKSPACE, id: "alpha", name: "Alpha" },
      { ...WORKSPACE, scopes: ["workspace.read", "workspace.configure"] },
    ];
    render(appPage("ready"));
    const rows = screen.getAllByTestId("app-settings-workspace-row");
    expect(
      rows.map((row) => within(row).getByTestId("app-settings-workspace-name").textContent),
    ).toEqual([TEAM, "Alpha", "Zulu"]);
    expect(within(rows[0]).getByRole("link", { name: "Manage apps" }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}#workspace-apps`,
    );
    expect(screen.getByText("Boards, lists and threads for your tasks")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Preferences" })).toBeTruthy();
    expect(screen.getByRole("link", { name: /Startup Page/i }).getAttribute("href")).toBe(
      "/settings/preferences/appearance#setting-startup-page",
    );
    expect(
      screen.getByText("Choose a startup destination. Select Threads to use it for Home too."),
    ).toBeTruthy();
  });

  it("links to core workspace recovery when the app is off everywhere", () => {
    state.workspaces.items = [{ ...WORKSPACE, app_preferences: { enabled: { kanban: false } } }];
    render(appPage("ready"));
    expect(screen.getByText("Kanban is off in all your workspaces")).toBeTruthy();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}#workspace-apps`,
    );
  });

  it("retains the page title and offers only retry when loading fails", () => {
    state.workspaces.items = [WORKSPACE];
    const retry = vi.fn();
    render(appPage("error", retry));
    expect(screen.getByRole("heading", { name: /^Kanban$/ })).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toBe("This page couldn't load");
    expect(screen.queryByRole("link", { name: RECOVERY })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();
  });
});
