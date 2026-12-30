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
