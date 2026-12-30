import { useCallback, useMemo, useRef, useState } from "react";
import { buildPluginShortcutEntries } from "@/lib/keyboard/plugin-shortcuts";
import type { PluginRecord } from "@/lib/types/plugins";

/** True only for a mount point inside this plugin's own personal settings. */
export function isOwnedByPlugin(node: HTMLElement | null, pluginId: string) {
  const owner = node?.closest("[data-plugin-personal-owner]");
  return owner?.getAttribute("data-plugin-personal-owner") === pluginId;
}

type ShortcutEditorMount = { ref: (node: HTMLDivElement | null) => void };

/** Mount points the plugin placed for its own shortcut recorders, by binding id. */
export function useShortcutEditorTargets(pluginId: string, plugin: PluginRecord | null) {
  const [targets, setTargets] = useState<ReadonlyMap<string, HTMLElement>>(new Map());
  const mountsRef = useRef(new Map<string, ShortcutEditorMount>());
  const editableIds = useMemo(
    () =>
      new Set(
        buildPluginShortcutEntries(plugin ? [plugin] : []).flatMap((entry) =>
          entry.source === "plugin" ? [entry.keybindingId] : [],
        ),
      ),
    [plugin],
  );
  const shortcutEditor = useCallback(
    (bindingId: string): ShortcutEditorMount | null => {
      if (!editableIds.has(bindingId)) return null;
      const existing = mountsRef.current.get(bindingId);
      if (existing) return existing;
      // One callback per binding, so React does not remount the recorder when
      // the plugin renders again.
      const mount: ShortcutEditorMount = {
        ref: (node) =>
          setTargets((current) => {
            const next = new Map(current);
            if (node && isOwnedByPlugin(node, pluginId)) next.set(bindingId, node);
            else next.delete(bindingId);
            return next;
          }),
      };
      mountsRef.current.set(bindingId, mount);
      return mount;
    },
    [editableIds, pluginId],
  );
  return { targets, shortcutEditor };
}
