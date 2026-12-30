import type { WorkspaceAppPreferences } from "@/lib/types/http";
import { linkToTaskOverview } from "@/lib/links";
import type { ConfigurableShortcutId } from "@/lib/keyboard/shortcut-overrides";
import {
  APPEARANCE_SETTINGS_HREF,
  GENERAL_SETTINGS_TARGETS,
} from "@/lib/settings-discovery/catalog/preferences";

const KANBAN_APP = {
  id: "kanban",
  labelKey: "kanban:kanban",
  start: {
    kind: "kanban",
    path: "/",
    href: (workspaceId?: string) => linkToTaskOverview({ workspaceId }),
  },
  destinationIds: ["tasks", "threads"],
  sidebarNodeIds: ["new-task"],
  settings: [{ href: APPEARANCE_SETTINGS_HREF, targetId: GENERAL_SETTINGS_TARGETS.startupPage }],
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

// Office keeps its existing navigation until it joins the app registry.
export function isKanbanOff(
  workspace: WorkspaceAppContext | undefined,
  officeEnabled: boolean,
): boolean {
  return Boolean(
    workspace &&
    !(officeEnabled && workspace.office_workflow_id) &&
    workspace.app_preferences?.enabled?.kanban === false,
  );
}
