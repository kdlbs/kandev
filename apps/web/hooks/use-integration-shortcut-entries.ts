"use client";

import { useTranslation } from "react-i18next";
import { usePluginRegistry } from "@/lib/plugins/registry";
import { useNavIntegrationPolicy } from "@/hooks/use-nav-availability";
import { buildIntegrationShortcutEntries } from "@/lib/keyboard/integration-shortcuts";
import { eligiblePluginNavItems } from "@/lib/navigation/plugin-destinations";
import type { PluginRecord } from "@/lib/types/plugins";

export function useIntegrationShortcutEntries(plugins: PluginRecord[] = []) {
  const { t } = useTranslation();
  const registry = usePluginRegistry();
  const { hideDisabled, scopedWorkspaceId } = useNavIntegrationPolicy();
  const items = eligiblePluginNavItems(registry.getNavRegistrations(), {
    hideDisabled,
    workspaceId: scopedWorkspaceId,
    getIntegrationOwner: (integrationId) => registry.getIntegrationSetting(integrationId)?.pluginId,
    getIntegrationEnabled: (integrationId, workspaceId) =>
      registry.getIntegrationEnabled(integrationId, workspaceId),
  });
  return buildIntegrationShortcutEntries(items, plugins, t);
}
