import { describe, expect, it } from "vitest";
import { IconBuilding } from "@tabler/icons-react";
import { resolveSettingsDiscovery } from "@/lib/settings-discovery/resolve";
import { resolveHomeHref, resolveWorkspacePickerHome, workspaceHomeHref } from "./workspace-home";
import {
  isKanbanOff,
  isOfficeOff,
  resolveWorkspaceApps,
  selectWorkspaceHomeApp,
} from "./workspace-apps";

const OFFICE_BINDING = "office-flow";

// @covers AC-UI-WORKSPACE-APPS-001.1, AC-UI-WORKSPACE-APPS-001.2
describe("workspace app projection", () => {
  it.each([
    [null, true, undefined, true, true],
    ["office", true, undefined, false, false],
    ["office", false, undefined, true, true],
    [null, false, { enabled: { kanban: false, future: true }, home: "future" }, true, false],
    ["office", false, { enabled: { kanban: false } }, true, false],
  ] as const)(
    "resolves binding %s and Office availability %s",
    (binding, office, preferences, eligible, enabled) => {
      expect(
        resolveWorkspaceApps(
          { office_workflow_id: binding, app_preferences: preferences },
          office,
        ).find((app) => app.id === "kanban"),
      ).toMatchObject({ eligible, enabled });
    },
  );
});

it("keeps every Home intent scoped when a workspace turns Kanban off", () => {
  const workspace = { id: "ws/1&x", app_preferences: { enabled: { kanban: false } } };
  const expected = "/?workspaceId=ws%2F1%26x";
  expect(workspaceHomeHref(workspace, "threads")).toBe(expected);
  expect(resolveHomeHref({ workspaceId: workspace.id, kanbanOff: true, intent: "palette" })).toBe(
    expected,
  );
  expect(workspaceHomeHref(workspace, "last_task", "/t/allowed?sessionId=one")).toBe(
    "/t/allowed?sessionId=one",
  );
});

it("selects a saved start page when switching into its workspace", () => {
  const workspace = { id: "ws/1&x" };
  expect(
    resolveWorkspacePickerHome({
      workspace,
      alreadySelected: false,
      officeEnabled: true,
      startupPage: "threads",
      startPageId: "card/a",
    }),
  ).toEqual({ select: true, href: "/pages/card%2Fa?workspaceStart=1" });
  expect(
    resolveWorkspacePickerHome({
      workspace,
      alreadySelected: true,
      officeEnabled: true,
      startupPage: "threads",
      startPageId: "card/a",
    }),
  ).toEqual({ select: true, href: "/pages/card%2Fa?workspaceStart=1" });
});

it("selects an enabled preferred Home, then its default, then registry order", () => {
  const alpha = { id: "alpha", enabled: true };
  const beta = { id: "beta", enabled: true };
  expect(selectWorkspaceHomeApp([alpha, beta], "beta", "alpha")).toBe(beta);
  expect(selectWorkspaceHomeApp([alpha, beta], "missing", "beta")).toBe(beta);
  expect(selectWorkspaceHomeApp([alpha, { ...beta, enabled: false }], "beta", "beta")).toBe(alpha);
});

it("offers the startup setting only while a readable workspace has Kanban enabled", () => {
  const enabled = { id: "enabled", name: "Enabled" };
  const off = { id: "off", name: "Off", app_preferences: { enabled: { kanban: false } } };
  const hasStartupSetting = (
    workspaces: (typeof enabled | typeof off)[],
    workbenchEnabled = true,
  ) =>
    resolveSettingsDiscovery({
      workbenchEnabled,
      t: (key) => key,
      showAccount: false,
      showUsers: false,
      showOrganizations: false,
      agents: [],
      executors: [],
      workspaces,
    }).some((entry) => entry.id === "appearance-startup-page");
  expect(hasStartupSetting([off, enabled])).toBe(true);
  expect(hasStartupSetting([off])).toBe(false);
  expect(hasStartupSetting([])).toBe(false);
  expect(hasStartupSetting([off], false)).toBe(true);
  expect(hasStartupSetting([], false)).toBe(true);
});

it.each([
  [null, true, true, false, "/?home=overview&workspaceId=workspace"],
  [OFFICE_BINDING, true, false, true, "/office?workspaceId=workspace"],
  [OFFICE_BINDING, false, true, false, "/office?workspaceId=workspace"],
] as const)(
  "preserves current Home, workspace Apps and discovery for binding %s and runtime %s",
  (binding, officeEnabled, kanbanSettings, officeSettings, home) => {
    const workspace = { id: "workspace", name: "Workspace", office_workflow_id: binding };
    const discover = (workbenchEnabled: boolean) =>
      resolveSettingsDiscovery({
        workbenchEnabled,
        t: (key) => key,
        showAccount: false,
        showUsers: false,
        showOrganizations: false,
        agents: [],
        executors: [],
        workspaces: [workspace],
        officeEnabled,
      });
    const entries = discover(true);
    expect(discover(false).some(({ id }) => id.startsWith("app:") || id.endsWith(":apps"))).toBe(
      false,
    );
    expect(workspaceHomeHref(workspace, "task_overview", undefined, officeEnabled)).toBe(home);
    expect(entries.some(({ id }) => id === "app:kanban")).toBe(kanbanSettings);
    expect(entries.some(({ id }) => id === "workspace:workspace:apps")).toBe(true);
    expect(entries.some(({ id }) => id === "app:office")).toBe(officeSettings);
  },
);

type SwitchCase = {
  name: string;
  workspace: {
    office_workflow_id?: string | null;
    app_preferences?: { enabled?: Record<string, boolean> } | null;
  };
  officeEnabled: boolean;
  officeOn: boolean;
  kanbanOn: boolean;
  kanbanOff: boolean;
};

const SWITCH_CASES: SwitchCase[] = [
  {
    name: "office on",
    workspace: {
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { office: true } },
    },
    officeEnabled: true,
    officeOn: true,
    kanbanOn: false,
    kanbanOff: false,
  },
  {
    name: "office off",
    workspace: {
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { office: false } },
    },
    officeEnabled: true,
    officeOn: false,
    kanbanOn: false,
    kanbanOff: true,
  },
  {
    name: "office off with runtime absent",
    workspace: {
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { office: false } },
    },
    officeEnabled: false,
    officeOn: false,
    kanbanOn: true,
    kanbanOff: false,
  },
  {
    name: "kanban and office off",
    workspace: {
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { kanban: false, office: false } },
    },
    officeEnabled: true,
    officeOn: false,
    kanbanOn: false,
    kanbanOff: true,
  },
  {
    name: "kanban off",
    workspace: { app_preferences: { enabled: { kanban: false } } },
    officeEnabled: true,
    officeOn: false,
    kanbanOn: false,
    kanbanOff: true,
  },
];

describe("workspace app switches", () => {
  it.each(SWITCH_CASES)(
    "resolves the Office switch and blank Home for $name",
    ({ workspace, officeEnabled, officeOn, kanbanOn, kanbanOff }) => {
      const apps = resolveWorkspaceApps(workspace, officeEnabled);
      expect(apps.find((app) => app.id === "office")?.enabled).toBe(officeOn);
      expect(apps.find((app) => app.id === "kanban")?.enabled).toBe(kanbanOn);
      expect(isKanbanOff(workspace, officeEnabled)).toBe(kanbanOff);
    },
  );

  it("sends an office-off workspace to its Home from Home links and the picker", () => {
    const off = {
      id: "office/1",
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { office: false } },
    };
    expect(isOfficeOff(off, true)).toBe(true);
    expect(isOfficeOff(off, false)).toBe(false);
    expect(workspaceHomeHref(off, "task_overview", undefined, true)).toBe(
      "/?workspaceId=office%2F1",
    );
    expect(
      resolveWorkspacePickerHome({
        workspace: off,
        alreadySelected: false,
        officeEnabled: true,
        startupPage: "threads",
      }),
    ).toEqual({ select: true, href: "/?workspaceId=office%2F1" });
    expect(workspaceHomeHref(off, "task_overview", undefined, false)).toBe(
      "/?home=overview&workspaceId=office%2F1",
    );
  });

  it("leaves a second workspace's apps unaffected when one turns Office off", () => {
    const off = {
      office_workflow_id: OFFICE_BINDING,
      app_preferences: { enabled: { office: false } },
    };
    const other = { office_workflow_id: "other-flow" };
    expect(resolveWorkspaceApps(other, true).find((app) => app.id === "office")?.enabled).toBe(
      true,
    );
    expect(isKanbanOff(other, true)).toBe(false);
    expect(resolveWorkspaceApps(off, true).find((app) => app.id === "office")?.enabled).toBe(false);
    expect(isKanbanOff(off, true)).toBe(true);
  });
});

describe("Office declaration", () => {
  it.each([
    [null, true, false],
    [OFFICE_BINDING, true, true],
    [OFFICE_BINDING, false, false],
    [null, false, false],
  ] as const)("resolves binding %s and runtime %s", (binding, officeEnabled, eligible) => {
    const office = resolveWorkspaceApps({ office_workflow_id: binding }, officeEnabled).find(
      (app) => app.id === "office",
    );
    expect(office).toMatchObject({
      id: "office",
      labelKey: "sidebar:office",
      descriptionKey: "settings:workspaceAppOfficeDescription",
      icon: IconBuilding,
      defaultEnabled: true,
      eligible,
      enabled: eligible,
      settingsHref: "/settings/apps/office",
      settings: [],
      start: { kind: "office", path: "/office" },
    });
    expect(office?.start.href()).toBe("/office");
    expect(office?.start.href("office/1&x")).toBe("/office?workspaceId=office%2F1%26x");
    expect(office?.workspaceSettings.map((entry) => entry.href("office/1&x"))).toEqual([
      "/office/workspace/settings?workspaceId=office%2F1%26x",
      "/office/workspace/routing?workspaceId=office%2F1%26x",
    ]);
  });
});
