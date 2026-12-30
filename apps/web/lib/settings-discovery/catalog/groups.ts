import type { SettingsDiscoveryGroupDefinition } from "../types";

export const SETTINGS_DISCOVERY_GROUPS: SettingsDiscoveryGroupDefinition[] = [
  { id: "preferences", labelKey: "settings:preferences", order: 0 },
  { id: "workspaces", labelKey: "settings:workspacesAndAccess", order: 1 },
  { id: "agents", labelKey: "common:agents", order: 2 },
  { id: "plugins", labelKey: "common:plugins", order: 2.5 },
  { id: "access", labelKey: "settings:accessControl", order: 3 },
  { id: "apps", labelKey: "settings:workspaceAppsTitle", order: 3.5 },
  { id: "system", labelKey: "common:system", order: 4 },
];
