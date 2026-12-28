import { SSH_CONNECTIONS_SETTINGS_HREF } from "@/lib/settings/ssh-connection-settings-routes";
import { REMOTE_MACHINES_SETTINGS_HREF } from "@/lib/settings/remote-machine-settings-routes";
import type { SettingsDiscoveryDefinition } from "../types";
import { GENERAL_SETTINGS_TARGETS } from "./preferences";

export const EXECUTORS_SETTINGS_HREF = "/settings/executors";

export const EXECUTOR_POLICY_SETTINGS_HREF = `${EXECUTORS_SETTINGS_HREF}/executor-policy`;

export const EXECUTOR_DISCOVERY_DEFINITIONS: SettingsDiscoveryDefinition[] = [
  {
    id: "ssh-connections",
    kind: "page",
    labelKey: "settings:sshManager.title",
    groupId: "agents",
    href: SSH_CONNECTIONS_SETTINGS_HREF,
    parentId: "executors",
    order: 401,
    requires: "sshConnections",
  },
  {
    id: "remote-machines",
    kind: "page",
    labelKey: "executors:remoteMachinesTitle",
    groupId: "agents",
    href: REMOTE_MACHINES_SETTINGS_HREF,
    parentId: "executors",
    order: 402,
    requires: "remoteMachines",
  },
  {
    id: "executors",
    kind: "page",
    labelKey: "common:executors",
    aliasesKey: "common:commandExecutorsSettingsKeywords",
    groupId: "agents",
    href: EXECUTORS_SETTINGS_HREF,
    order: 400,
  },
  {
    id: "executor-policy",
    kind: "page",
    labelKey: "system:executorPolicyTitle",
    parentId: "executors",
    groupId: "agents",
    href: EXECUTOR_POLICY_SETTINGS_HREF,
    requires: "executor-policy",
    order: 405,
  },
  // Sprites.dev config lives on the Executors page: it configures that backend.
  {
    id: "sprites-connection",
    kind: "section",
    labelKey: "settings:connection",
    parentId: "executors",
    groupId: "agents",
    href: EXECUTORS_SETTINGS_HREF,
    targetId: GENERAL_SETTINGS_TARGETS.spritesConnection,
    order: 410,
  },
  {
    id: "sprites-instances",
    kind: "section",
    labelKey: "settings:runningSprites",
    parentId: "executors",
    groupId: "agents",
    href: EXECUTORS_SETTINGS_HREF,
    targetId: GENERAL_SETTINGS_TARGETS.spritesInstances,
    order: 411,
  },
];
