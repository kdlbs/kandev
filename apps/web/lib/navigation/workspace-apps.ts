import type { WorkspaceAppPreferences } from "@/lib/types/http";
import { IconLayoutKanban } from "@tabler/icons-react";
import { linkToTaskOverview } from "@/lib/links";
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

export const WORKSPACE_APPS = [KANBAN_APP] as const;
export type WorkspaceApp = (typeof WORKSPACE_APPS)[number];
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
    const enabled =
      eligible && (workspace.app_preferences?.enabled?.[app.id] ?? app.defaultEnabled);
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

export function enabledWorkspaceAppSettings<Workspace extends WorkspaceAppContext>(
  workspaces: readonly Workspace[],
  officeEnabled: boolean,
) {
  return WORKSPACE_APPS.map((app) => ({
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

// Office keeps its existing navigation until it joins the app registry.
export function isKanbanOff(
  workspace: WorkspaceAppContext | undefined,
  officeEnabled: boolean,
): boolean {
  const preferences = workspace?.app_preferences;
  if (!workspace || !preferences?.enabled) return false;
  const [kanban] = resolveWorkspaceApps(workspace, officeEnabled);
  return Boolean(
    kanban?.eligible && !selectWorkspaceHomeApp([kanban], preferences.home, kanban.id),
  );
}
