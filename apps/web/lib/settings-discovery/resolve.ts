import {
  enabledWorkspaceAppSettings,
  hasEnabledKanban,
  hasWorkspaceAppSettings,
  workspaceAppsSettingsHref,
  WORKSPACE_APPS_SETTINGS_TARGET,
} from "@/lib/navigation/workspace-apps";
import type {
  ResolvedSettingsDiscoveryItem,
  SettingsDiscoveryContext,
  SettingsDiscoveryDefinition,
} from "./types";
import { SETTINGS_DISCOVERY_DEFINITIONS } from "./catalog";
import { SETTINGS_DISCOVERY_GROUPS } from "./catalog/groups";
import { INTEGRATION_SETTINGS_TARGETS, WORKSPACE_INTEGRATIONS } from "./catalog/integrations";
import {
  agentProfileDiscoveryTarget,
  executorProfileDiscoveryTarget,
  workspaceDiscoveryTarget,
} from "./dynamic-targets";
import { executorProfileSettingsPath } from "../settings/executor-settings-routes";
import { canConfigureWorkspace, hasScope, SCOPE } from "@/lib/types/team-access";
import type { PluginRecord } from "@/lib/types/plugins";
import { pluginShortcutTargetId } from "./plugin-targets";

function workspaceSubpages(coordinatorEnabled: boolean): Array<[string, string]> {
  const subpages: Array<[string, string]> = [
    ["repositories", "sidebar:repositories"],
    ["workflows", "workflows:workflows"],
    ["automations", "common:automations"],
    ["integrations", "common:integrations"],
    ["secrets", "settings:secrets"],
  ];
  if (coordinatorEnabled) {
    subpages.push(["coordinators", "coordinator:coordinators"]);
  }
  return subpages;
}

function workspaceDefinitions(
  workspaces: SettingsDiscoveryContext["workspaces"],
  coordinatorEnabled: boolean,
  officeEnabled: boolean,
  workbenchEnabled: boolean,
): SettingsDiscoveryDefinition[] {
  const entries: SettingsDiscoveryDefinition[] = [];
  for (const [workspaceIndex, workspace] of workspaces.entries()) {
    const workspaceId = `workspace:${workspace.id}`;
    const href = `/settings/workspaces/${encodeURIComponent(workspace.id)}`;
    const order = 10_000 + workspaceIndex * 100;
    entries.push({
      id: workspaceId,
      kind: "page",
      label: workspace.name,
      parentId: "workspaces",
      groupId: "workspaces",
      href,
      order,
    });
    for (const [index, [suffix, labelKey]] of [
      ["name", "workspaces:name"],
      ["default-executor", "workspaces:defaultExecutor"],
      ["default-agent-profile", "workspaces:defaultAgentProfile"],
    ].entries()) {
      entries.push({
        id: `${workspaceId}:${suffix}`,
        kind: "control",
        labelKey,
        parentId: workspaceId,
        groupId: "workspaces",
        href,
        targetId: workspaceDiscoveryTarget(
          workspace.id,
          suffix as "name" | "default-executor" | "default-agent-profile",
        ),
        order: order + index + 1,
      });
    }
    if (workbenchEnabled && hasWorkspaceAppSettings(workspace, officeEnabled)) {
      entries.push({
        id: `${workspaceId}:apps`,
        kind: "section",
        labelKey: "settings:workspaceAppsTitle",
        parentId: workspaceId,
        groupId: "workspaces",
        href,
        targetId: WORKSPACE_APPS_SETTINGS_TARGET,
        order: order + 4,
      });
    }
    for (const [index, [suffix, labelKey]] of workspaceSubpages(coordinatorEnabled).entries()) {
      entries.push({
        id: `${workspaceId}:${suffix}`,
        kind: "page",
        labelKey,
        parentId: workspaceId,
        groupId: "workspaces",
        href: `${href}/${suffix}`,
        order: order + index + 10,
      });
    }
    // One entry per integration service so search reads "<workspace> › Integrations › Jira".
    for (const [index, [slug, label]] of WORKSPACE_INTEGRATIONS.entries()) {
      const integrationId = `${workspaceId}:integration-${slug}`;
      const integrationHref = `${href}/integrations/${slug}`;
      entries.push({
        id: integrationId,
        kind: "page",
        label,
        parentId: `${workspaceId}:integrations`,
        groupId: "workspaces",
        href: integrationHref,
        order: order + index + 20,
      });
      entries.push({
        id: `${integrationId}-connection`,
        kind: "section",
        labelKey: "settings:connection",
        parentId: integrationId,
        groupId: "workspaces",
        href: integrationHref,
        targetId: INTEGRATION_SETTINGS_TARGETS[slug],
        order: order + index + 21,
      });
    }
  }
  return entries;
}

function agentProfileDefinitions(
  agents: SettingsDiscoveryContext["agents"],
): SettingsDiscoveryDefinition[] {
  const entries: SettingsDiscoveryDefinition[] = [];
  for (const [agentIndex, agent] of agents.entries()) {
    for (const [profileIndex, profile] of agent.profiles.entries()) {
      const profileId = `agent-profile:${profile.id}`;
      const href = `/settings/agents/${encodeURIComponent(agent.name)}/profiles/${encodeURIComponent(profile.id)}`;
      const order = 20_000 + agentIndex * 100 + profileIndex * 10;
      entries.push({
        id: profileId,
        kind: "page",
        label: `${profile.agentDisplayName || agent.name} • ${profile.name}`,
        parentId: "agents",
        groupId: "agents",
        href,
        order,
      });
      for (const [index, [suffix, labelKey]] of [
        ["profile-settings", "agents:profileSettings"],
        ["cli-flags", "agents:agentCliFlags"],
        ["environment-variables", "executors:environmentVariables"],
        ["command-preview", "agents:commandPreview"],
      ].entries()) {
        entries.push({
          id: `${profileId}:${suffix}`,
          kind: "section",
          labelKey,
          parentId: profileId,
          groupId: "agents",
          href,
          targetId: agentProfileDiscoveryTarget(
            profile.id,
            suffix as
              | "profile-settings"
              | "cli-flags"
              | "environment-variables"
              | "command-preview",
          ),
          order: order + index + 1,
        });
      }
    }
  }
  return entries;
}

function executorProfileDefinitions(
  executors: SettingsDiscoveryContext["executors"],
): SettingsDiscoveryDefinition[] {
  const entries: SettingsDiscoveryDefinition[] = [];
  for (const [executorIndex, executor] of executors.entries()) {
    for (const [profileIndex, profile] of (executor.profiles ?? []).entries()) {
      const profileId = `executor-profile:${profile.id}`;
      const href = executorProfileSettingsPath(profile.id);
      const order = 30_000 + executorIndex * 100 + profileIndex * 10;
      entries.push({
        id: profileId,
        kind: "page",
        label: profile.name,
        parentId: "executors",
        groupId: "agents",
        href,
        order,
      });
      for (const [index, [suffix, labelKey]] of [
        ["profile-details", "executors:profileDetails"],
        ["environment-variables", "executors:environmentVariables"],
        ["prepare-script", "executors:prepareScript"],
        ["mcp-policy", "executors:mcpPolicy"],
      ].entries()) {
        entries.push({
          id: `${profileId}:${suffix}`,
          kind: "section",
          labelKey,
          parentId: profileId,
          groupId: "agents",
          href,
          targetId: executorProfileDiscoveryTarget(
            profile.id,
            suffix as "profile-details" | "environment-variables" | "prepare-script" | "mcp-policy",
          ),
          order: order + index + 1,
        });
      }
    }
  }
  return entries;
}

function pluginDefinitions(plugins: PluginRecord[]): SettingsDiscoveryDefinition[] {
  const entries: SettingsDiscoveryDefinition[] = [];
  for (const [pluginIndex, plugin] of plugins.entries()) {
    const pluginEntryId = `plugin:${plugin.id}`;
    const href = `/settings/plugins/${encodeURIComponent(plugin.id)}`;
    const order = 40_000 + pluginIndex * 100;
    entries.push({
      id: pluginEntryId,
      kind: "page",
      label: plugin.display_name,
      aliases: plugin.description ? [plugin.description] : undefined,
      groupId: "plugins",
      href,
      order,
    });
    for (const [index, keybinding] of (plugin.ui?.keybindings ?? []).entries()) {
      entries.push({
        id: `${pluginEntryId}:shortcut:${keybinding.id}`,
        kind: "section",
        label: keybinding.description,
        aliases: [keybinding.id, keybinding.default],
        parentId: pluginEntryId,
        groupId: "plugins",
        href,
        targetId: pluginShortcutTargetId(plugin.id, keybinding.id),
        order: order + index + 1,
      });
    }
  }
  return entries;
}

function dynamicDefinitions(context: SettingsDiscoveryContext): SettingsDiscoveryDefinition[] {
  return [
    ...workspaceDefinitions(
      context.workspaces,
      context.coordinatorEnabled ?? false,
      context.officeEnabled ?? false,
      context.workbenchEnabled ?? false,
    ),
    ...agentProfileDefinitions(context.agents),
    ...executorProfileDefinitions(context.executors),
    ...pluginDefinitions(context.plugins ?? []),
  ];
}

function discoveryHref(entry: Pick<SettingsDiscoveryDefinition, "href" | "targetId">): string {
  return entry.targetId ? `${entry.href}#${encodeURIComponent(entry.targetId)}` : entry.href;
}

function appDefinitions(
  context: SettingsDiscoveryContext,
  definitions: SettingsDiscoveryDefinition[],
): SettingsDiscoveryDefinition[] {
  if (!context.workbenchEnabled) return definitions;
  const links = new Map<string, string[]>();
  const addAliases = (href: string, ...aliases: string[]) =>
    links.set(href, [...(links.get(href) ?? []), ...aliases]);
  const pages = enabledWorkspaceAppSettings(context.workspaces, context.officeEnabled ?? false).map(
    ({ app, workspaces }, order): SettingsDiscoveryDefinition => {
      const title = context.t(app.labelKey);
      for (const setting of app.settings) addAliases(discoveryHref(setting), title);
      for (const workspace of workspaces) {
        if (canConfigureWorkspace(workspace.scopes)) {
          addAliases(
            workspaceAppsSettingsHref(workspace.id),
            title,
            context.t("settings:appManageApps"),
            context.t("settings:appManageAppsIn", { workspace: workspace.name }),
          );
        }
        if (workspace.scopes && !hasScope(workspace.scopes, SCOPE.workspaceRead)) continue;
        for (const { href, accessibleLabelKey } of app.workspaceSettings) {
          addAliases(
            href(workspace.id),
            title,
            context.t(accessibleLabelKey, { workspace: workspace.name }),
          );
        }
      }
      return {
        id: `app:${app.id}`,
        kind: "page",
        groupId: "apps",
        href: app.settingsHref,
        labelKey: app.labelKey,
        order,
      };
    },
  );
  const linkedDefinitions = definitions.map((entry) => {
    const aliases = links.get(discoveryHref(entry));
    return aliases ? { ...entry, aliases: [...(entry.aliases ?? []), ...aliases] } : entry;
  });
  return [...linkedDefinitions, ...pages];
}

function isVisible(entry: SettingsDiscoveryDefinition, context: SettingsDiscoveryContext) {
  if (entry.id === "appearance-startup-page") {
    return (
      !context.workbenchEnabled ||
      hasEnabledKanban(context.workspaces, context.officeEnabled ?? false)
    );
  }
  if (entry.requires === "office") return context.officeEnabled ?? false;
  if (entry.requires === "account") return context.showAccount;
  if (entry.requires === "users") return context.showUsers;
  if (entry.requires === "sshConnections") return context.showSSHConnections === true;
  if (entry.requires === "executor-policy") return context.canManageExecutorPolicy === true;
  if (entry.requires === "organizations") return context.showOrganizations;
  if (entry.requires === "sso") return context.showSSO === true;
  if (entry.requires === "workspace") return context.workspaces.length > 0;
  return true;
}

function aliasesFor(entry: SettingsDiscoveryDefinition, context: SettingsDiscoveryContext) {
  const aliases = [...(entry.aliases ?? [])];
  if (entry.aliasesKey) {
    aliases.push(...context.t(entry.aliasesKey).split(","));
  }
  return aliases.map((alias) => alias.trim()).filter(Boolean);
}

export function resolveSettingsDiscovery(
  context: SettingsDiscoveryContext,
): ResolvedSettingsDiscoveryItem[] {
  const definitions = appDefinitions(context, [
    ...SETTINGS_DISCOVERY_DEFINITIONS,
    ...dynamicDefinitions(context),
  ]).filter((entry) => isVisible(entry, context));
  const byId = new Map(definitions.map((entry) => [entry.id, entry]));
  const groups = new Map(SETTINGS_DISCOVERY_GROUPS.map((group) => [group.id, group]));
  const labelFor = (entry: SettingsDiscoveryDefinition) =>
    entry.label ?? context.t(entry.labelKey ?? entry.id);

  return definitions.map((entry) => {
    const breadcrumb: string[] = [];
    let parent = entry.parentId ? byId.get(entry.parentId) : undefined;
    while (parent) {
      breadcrumb.unshift(labelFor(parent));
      parent = parent.parentId ? byId.get(parent.parentId) : undefined;
    }
    const group = groups.get(entry.groupId);
    const href = discoveryHref(entry);
    return {
      id: entry.id,
      kind: entry.kind,
      label: labelFor(entry),
      aliases: aliasesFor(entry, context),
      breadcrumb,
      groupId: entry.groupId,
      groupLabel: context.t(group?.labelKey ?? entry.groupId),
      href,
      targetId: entry.targetId,
      order: (group?.order ?? 99) * 100_000 + entry.order,
    };
  });
}
