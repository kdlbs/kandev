import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import i18n from "i18next";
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
  officeEnabled: false,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (store: AppState) => unknown) => selector(state as unknown as AppState),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (name: string) => name === "office" && state.officeEnabled,
}));

const TEAM = "Design";
const WORKSPACE_URL = "/settings/workspaces/design";
const RECOVERY = "Manage apps";
const MANAGE_DESIGN = "Manage apps in Design";
const WORKSPACE_CONFIGURE = "workspace.configure";
const WORKSPACE: WorkspaceItem = {
  id: "design",
  name: TEAM,
  owner_id: "owner",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  scopes: ["workspace.read"],
};

function appPage(
  status: SettingsWorkspaceCatalogueStatus,
  retry = vi.fn(),
  app: (typeof WORKSPACE_APPS)[number] = WORKSPACE_APPS[0],
) {
  return (
    <SettingsSaveProvider>
      <SettingsWorkspaceCatalogue.Provider value={{ status, retry }}>
        <WorkspaceAppSettingsPage app={app} />
      </SettingsWorkspaceCatalogue.Provider>
    </SettingsSaveProvider>
  );
}

afterEach(async () => {
  cleanup();
  state.workspaces.items = [];
  await i18n.changeLanguage("en");
  state.officeEnabled = false;
});

describe("workspace app settings", () => {
  it.each(["zh-cn", "zh-tw", "zh-hk"])(
    "keeps accessible names in %s consistent with their visible labels",
    async (locale) => {
      await i18n.changeLanguage(locale);
      const values = { workspace: TEAM };
      expect(i18n.t("settings:appManageAppsIn", values)).toContain(
        i18n.t("settings:appManageApps"),
      );
      expect(i18n.t("settings:appWorkflowsIn", values)).toContain(i18n.t("workflows:workflows"));
    },
  );

  it("shows links for a read-only workspace and removes them when access is revoked", () => {
    state.workspaces.items = [WORKSPACE];
    const { rerender } = render(appPage("ready"));
    expect(screen.getByRole("heading", { name: "Workspaces" })).toBeTruthy();
    expect(screen.getByText(TEAM)).toBeTruthy();
    expect(screen.queryByRole("link", { name: TEAM })).toBeNull();
    expect(screen.queryByRole("link", { name: MANAGE_DESIGN })).toBeNull();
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
      { ...WORKSPACE, scopes: ["workspace.read", WORKSPACE_CONFIGURE] },
    ];
    render(appPage("ready"));
    const rows = screen.getAllByTestId("app-settings-workspace-row");
    expect(
      rows.map((row) => within(row).getByTestId("app-settings-workspace-name").textContent),
    ).toEqual([TEAM, "Alpha", "Zulu"]);
    expect(within(rows[0]).getByRole("link", { name: MANAGE_DESIGN }).getAttribute("href")).toBe(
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

  it("prefers an eligible configurable workspace for recovery", () => {
    const off = { ...WORKSPACE, app_preferences: { enabled: { kanban: false } } };
    state.workspaces.items = [off];
    const { rerender } = render(appPage("ready"));
    const recoveryLink = () => screen.getByRole("link", { name: RECOVERY }).getAttribute("href");
    expect(screen.getByText("Kanban is off in all your workspaces")).toBeTruthy();
    expect(recoveryLink()).toBe("/settings/workspaces");

    state.workspaces.items = [off, { ...off, id: "ops", scopes: [WORKSPACE_CONFIGURE] }];
    rerender(appPage("ready"));
    expect(recoveryLink()).toBe("/settings/workspaces/ops#workspace-apps");

    state.workspaces.items = [
      { ...off, id: "ops", scopes: [WORKSPACE_CONFIGURE] },
      {
        ...off,
        scopes: [WORKSPACE_CONFIGURE],
      },
    ];
    rerender(appPage("ready"));
    expect(recoveryLink()).toBe(`${WORKSPACE_URL}#workspace-apps`);
  });

  it("shows a known workspace while the Settings bootstrap refreshes", () => {
    const { rerender } = render(appPage("loading"));
    expect(screen.getByRole("status").textContent).toBe("Loading…");
    state.workspaces.items = [WORKSPACE];
    rerender(appPage("loading"));
    expect(screen.getByRole("heading", { name: "Workspaces" })).toBeTruthy();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("retains the page title and offers only retry when loading fails", () => {
    state.workspaces.items = [WORKSPACE];
    const retry = vi.fn();
    render(appPage("error", retry));
    expect(screen.getByRole("heading", { name: /^Kanban$/ })).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toBe("This page couldn't load");
    expect(screen.queryByRole("link", { name: RECOVERY })).toBeNull();
    const action = screen.getByRole("button", { name: "Try again" });
    action.focus();
    fireEvent.click(action);
    expect(document.activeElement?.textContent).toContain("Kanban");
    expect(retry).toHaveBeenCalledOnce();
  });
});

describe("workspace app settings: Office", () => {
  it("renders the Office app page with workspace links and no Preferences card", () => {
    state.officeEnabled = true;
    const officeWorkspace: WorkspaceItem = {
      ...WORKSPACE,
      office_workflow_id: "wf-office",
      scopes: ["workspace.read", WORKSPACE_CONFIGURE],
    };
    state.workspaces.items = [officeWorkspace];
    render(appPage("ready", vi.fn(), WORKSPACE_APPS[1]));
    expect(screen.getByRole("heading", { name: /^Office$/ })).toBeTruthy();
    expect(screen.getByText("Agents, projects and routines for your workspace")).toBeTruthy();
    expect(
      screen.getByRole("link", { name: `Office settings in ${TEAM}` }).getAttribute("href"),
    ).toBe("/office/workspace/settings?workspaceId=design");
    expect(
      screen.getByRole("link", { name: `Office routing in ${TEAM}` }).getAttribute("href"),
    ).toBe("/office/workspace/routing?workspaceId=design");
    expect(screen.getByRole("link", { name: MANAGE_DESIGN }).getAttribute("href")).toBe(
      `${WORKSPACE_URL}#workspace-apps`,
    );
    expect(screen.queryByRole("heading", { name: "Preferences" })).toBeNull();
  });

  it("shows the off-everywhere recovery link when Office is off in every workspace", () => {
    state.officeEnabled = true;
    state.workspaces.items = [
      {
        ...WORKSPACE,
        office_workflow_id: "wf-office",
        app_preferences: { enabled: { office: false } },
      },
    ];
    render(appPage("ready", vi.fn(), WORKSPACE_APPS[1]));
    expect(screen.getByText("Office is off in all your workspaces")).toBeTruthy();
    expect(screen.getByRole("link", { name: RECOVERY }).getAttribute("href")).toBe(
      "/settings/workspaces",
    );
  });
});
