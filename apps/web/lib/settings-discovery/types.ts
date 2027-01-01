export type SettingsDiscoveryKind = "page" | "section" | "control";

import type { WorkspaceAppPreferences } from "@/lib/types/http";
import type { PluginRecord } from "@/lib/types/plugins";

export type SettingsDiscoveryDefinition = {
  id: string;
  kind: SettingsDiscoveryKind;
  labelKey?: string;
  label?: string;
  aliasesKey?: string;
  /** Untranslated descriptive text, such as a plugin's manifest description. */
  aliases?: string[];
  parentId?: string;
  groupId: string;
  href: string;
  targetId?: string;
  order: number;
  requires?:
    | "account"
    | "users"
    | "workspace"
    | "organizations"
    | "sshConnections"
    | "office"
    | "executor-policy"
    | "sso";
};

export type SettingsDiscoveryGroupDefinition = {
  id: string;
  labelKey: string;
  order: number;
};

export type ResolvedSettingsDiscoveryItem = {
  id: string;
  kind: SettingsDiscoveryKind;
  label: string;
  aliases: string[];
  breadcrumb: string[];
  groupId: string;
  groupLabel: string;
  href: string;
  targetId?: string;
  order: number;
};

export type SettingsDiscoveryContext = {
  t: (key: string, values?: { workspace: string }) => string;
  showAccount: boolean;
  showUsers: boolean;
  showOrganizations: boolean;
  showSSO?: boolean;
  canManageExecutorPolicy?: boolean;
  /** Gates the per-workspace Coordinators entry. Defaults to false (flag off). */
  coordinatorEnabled?: boolean;
  showSSHConnections?: boolean;
  officeEnabled?: boolean;
  /** Gates workspace app entries. Defaults to false (flag off). */
  workbenchEnabled?: boolean;
  workspaces: Array<{
    id: string;
    name: string;
    scopes?: readonly string[];
    app_preferences?: WorkspaceAppPreferences | null;
    office_workflow_id?: string | null;
  }>;
  /** Installed plugin records the viewer can open under Settings > Plugins. */
  plugins?: PluginRecord[];
  agents: Array<{
    name: string;
    profiles: Array<{ id: string; name: string; agentDisplayName?: string }>;
  }>;
  executors: Array<{
    type: string;
    profiles?: Array<{ id: string; name: string }>;
  }>;
};
