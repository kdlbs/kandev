import type { PluginRecord } from "@/lib/types/plugins";

/**
 * Stable Settings discovery target for one declared plugin shortcut. The row
 * editor, the plugin's scoped shortcut link, and settings search all resolve
 * the same binding identity through this builder.
 */
export function pluginShortcutTargetId(pluginId: string, keybindingId: string): string {
  return `plugin-shortcut:${pluginId}:${keybindingId}`;
}

export function pluginShortcutHref(pluginId: string, keybindingId: string): string {
  return `/settings/plugins/${encodeURIComponent(pluginId)}#${encodeURIComponent(
    pluginShortcutTargetId(pluginId, keybindingId),
  )}`;
}

/** Returns a link only for a binding the plugin actually declares. */
export function declaredPluginShortcutHref(
  plugin: Pick<PluginRecord, "id" | "ui">,
  bindingId: string,
): string | null {
  const declared = plugin.ui?.keybindings?.some((binding) => binding.id === bindingId);
  return declared ? pluginShortcutHref(plugin.id, bindingId) : null;
}
