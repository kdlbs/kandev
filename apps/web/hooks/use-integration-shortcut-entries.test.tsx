import { renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const policy = vi.hoisted(() => ({
  hideDisabled: false,
  scopedWorkspaceId: "workspace-1" as string | null,
}));

vi.mock("@/hooks/use-nav-availability", () => ({
  useNavIntegrationPolicy: () => ({ ...policy }),
}));

import { pluginDestinationId } from "@/lib/navigation/plugin-destinations";
import { pluginRegistry } from "@/lib/plugins/registry";
import { useIntegrationShortcutEntries } from "./use-integration-shortcut-entries";

const PLUGIN_ID = "shortcut-plugin";
const INTEGRATION_ID = "tracker";
const SHORTCUT_ID = `integration:${pluginDestinationId(PLUGIN_ID, INTEGRATION_ID)}`;

function registerLinkedIntegration() {
  pluginRegistry.forPlugin(PLUGIN_ID).registerIntegrationSettings({
    id: INTEGRATION_ID,
    label: "Tracker",
    description: "Fixture integration",
    Component: () => null,
  });
  pluginRegistry.forPlugin(PLUGIN_ID).registerNavItem({
    id: INTEGRATION_ID,
    label: "Tracker",
    path: "/plugins/tracker",
    section: "integrations",
    integrationId: INTEGRATION_ID,
  });
}

function shortcutIds(entries: ReturnType<typeof useIntegrationShortcutEntries>): string[] {
  return entries.map((entry) => entry.id);
}

beforeEach(() => {
  policy.hideDisabled = false;
  policy.scopedWorkspaceId = "workspace-1";
});

afterEach(() => {
  pluginRegistry.unregisterPlugin(PLUGIN_ID);
});

describe("useIntegrationShortcutEntries", () => {
  it("omits a linked integration while the active workspace reports disabled", () => {
    registerLinkedIntegration();
    pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "workspace-1", false);
    policy.hideDisabled = true;

    const { result, rerender } = renderHook(() => useIntegrationShortcutEntries());

    expect(shortcutIds(result.current)).not.toContain(SHORTCUT_ID);

    policy.hideDisabled = false;
    rerender();

    expect(shortcutIds(result.current)).toContain(SHORTCUT_ID);
  });

  it("keeps a disabled link while its workspace state is unknown", () => {
    registerLinkedIntegration();
    pluginRegistry.setIntegrationEnabled(PLUGIN_ID, INTEGRATION_ID, "workspace-2", false);
    policy.hideDisabled = true;

    const { result } = renderHook(() => useIntegrationShortcutEntries());

    expect(shortcutIds(result.current)).toContain(SHORTCUT_ID);
  });
});
