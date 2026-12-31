import type { WorkspaceAppPreferences } from "@/lib/types/http";
import { IconBuilding, IconLayoutKanban } from "@tabler/icons-react";
import { linkToOfficeHome, linkToTaskOverview } from "@/lib/links";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import type { ConfigurableShortcutId } from "@/lib/keyboard/shortcut-overrides";
import {
  APPEARANCE_SETTINGS_HREF,
  GENERAL_SETTINGS_TARGETS,
} from "@/lib/settings-discovery/catalog/preferences";

const KANBAN_APP = {
  id: "kanban",
  labelKey: "kanban:kanban",
  descriptionKey: "settings:workspaceAppKanbanDescription",
  icon: IconLayoutKanban,
  start: {
    kind: "kanban",
    path: "/",
    href: (workspaceId?: string) => linkToTaskOverview({ workspaceId }),
  },
  destinationIds: ["tasks", "threads"],
  sidebarNodeIds: ["new-task"],
  settingsHref: "/settings/apps/kanban",
  settings: [
    {
      href: APPEARANCE_SETTINGS_HREF,
      targetId: GENERAL_SETTINGS_TARGETS.startupPage,
      labelKey: "settings:startupPage",
      descriptionKey: "settings:chooseWhatOpensWhenKandevStarts",
    },
  ],
  workspaceSettings: [
    {
      tab: "workflows",
      href: (workspaceId: string) => workspaceSettingsHref(workspaceId, "workflows"),
      labelKey: "workflows:workflows",
      accessibleLabelKey: "settings:appWorkflowsIn",
    },
  ],
  commandIds: [
    "nav-tasks",
    "nav-threads",
    "nav-archived-tasks",
    "task-create",
    "view-kanban",
    "view-pipeline",
    "view-list",
  ],
  shortcutIds: ["NEW_TASK"] satisfies ConfigurableShortcutId[],
  isEligible: ({ inOffice }: { inOffice: boolean }) => !inOffice,
  defaultEnabled: true,
} as const;

function officeWorkspacePageHref(path: string, workspaceId: string): string {
  return `${path}?${new URLSearchParams({ workspaceId }).toString()}`;
}

const OFFICE_APP = {
  id: "office",
  labelKey: "sidebar:office",
  descriptionKey: "settings:workspaceAppOfficeDescription",
  icon: IconBuilding,
  start: {
    kind: "office",
    path: "/office",
    href: (workspaceId?: string) => linkToOfficeHome({ workspaceId }),
  },
  settingsHref: "/settings/apps/office",
  settings: [],
  workspaceSettings: [
    {
      href: (workspaceId: string) =>
        officeWorkspacePageHref("/office/workspace/settings", workspaceId),
      labelKey: "sidebar:preferences",
      accessibleLabelKey: "settings:appOfficeSettingsIn",
    },
    {
      href: (workspaceId: string) =>
        officeWorkspacePageHref("/office/workspace/routing", workspaceId),
      labelKey: "sidebar:routing",
      accessibleLabelKey: "settings:appOfficeRoutingIn",
    },
  ],
  isEligible: ({ inOffice }: { inOffice: boolean }) => inOffice,
  defaultEnabled: true,
} as const;

export const WORKSPACE_APPS = [KANBAN_APP, OFFICE_APP] as const;
export type WorkspaceAppId = (typeof WORKSPACE_APPS)[number]["id"];
export const WORKSPACE_SETTINGS_APPS = [KANBAN_APP, OFFICE_APP] as const;
export type WorkspaceSettingsApp = (typeof WORKSPACE_SETTINGS_APPS)[number];
export const WORKSPACE_APPS_SETTINGS_TARGET = "workspace-apps";

export function workspaceAppsSettingsHref(workspaceId: string): string {
  return `${workspaceSettingsHref(workspaceId, "overview")}#${WORKSPACE_APPS_SETTINGS_TARGET}`;
}

type WorkspaceAppContext = {
  office_workflow_id?: string | null;
  app_preferences?: WorkspaceAppPreferences | null;
};

export function resolveWorkspaceApps(workspace: WorkspaceAppContext, officeEnabled: boolean) {
  const inOffice = officeEnabled && Boolean(workspace.office_workflow_id);
  return WORKSPACE_APPS.map((app) => {
    const eligible = app.isEligible({ inOffice });
    const preference = workspace.app_preferences?.enabled?.[app.id];
    const enabled = eligible && (preference ?? app.defaultEnabled);
    return { ...app, eligible, enabled };
  });
}

export function hasEnabledKanban(
  workspaces: readonly WorkspaceAppContext[],
  officeEnabled: boolean,
) {
  return workspaces.some((workspace) =>
    resolveWorkspaceApps(workspace, officeEnabled).some(
      (app) => app.id === KANBAN_APP.id && app.enabled,
    ),
  );
}

export function hasWorkspaceAppSettings(workspace: WorkspaceAppContext, officeEnabled: boolean) {
  const inOffice = officeEnabled && Boolean(workspace.office_workflow_id);
  return WORKSPACE_SETTINGS_APPS.some((app) => app.isEligible({ inOffice }));
}

export function enabledWorkspaceAppSettings<Workspace extends WorkspaceAppContext>(
  workspaces: readonly Workspace[],
  officeEnabled: boolean,
) {
  return WORKSPACE_SETTINGS_APPS.map((app) => ({
    app,
    workspaces: workspaces.filter((workspace) =>
      resolveWorkspaceApps(workspace, officeEnabled).some(
        (candidate) => candidate.id === app.id && candidate.enabled,
      ),
    ),
  })).filter((app) => app.workspaces.length > 0);
}

export function selectWorkspaceHomeApp<T extends { id: string; enabled: boolean }>(
  apps: readonly T[],
  preferredId: string | undefined,
  defaultId: string,
): T | undefined {
  const enabled = apps.filter((app) => app.enabled);
  return (
    enabled.find((app) => app.id === preferredId) ??
    enabled.find((app) => app.id === defaultId) ??
    enabled[0]
  );
}

// True when an Office-bound workspace switched Office off and the Office
// runtime is available. The install flag wins when the runtime is absent.
export function isOfficeOff(
  workspace: WorkspaceAppContext | undefined,
  officeEnabled: boolean,
): boolean {
  return (
    officeEnabled &&
    Boolean(workspace?.office_workflow_id) &&
    workspace?.app_preferences?.enabled?.office === false
  );
}

// True when the workspace has saved app switches and none of its apps is on.
// A workspace with no saved switches, or whose runtime is unavailable, keeps
// its legacy default route.
export function isKanbanOff(
  workspace: WorkspaceAppContext | undefined,
  officeEnabled: boolean,
): boolean {
  if (!workspace?.app_preferences?.enabled) return false;
  return !resolveWorkspaceApps(workspace, officeEnabled).some((app) => app.enabled);
}
