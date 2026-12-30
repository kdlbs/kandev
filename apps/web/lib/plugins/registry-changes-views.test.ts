import { afterEach, describe, expect, it, vi } from "vitest";
import type { PluginRegistry as PublicPluginRegistry } from "@kdlbs/plugin-sdk";
import { pluginRegistry } from "./registry";

const PRIMARY_PLUGIN_ID = "plugin-a";
const SECONDARY_PLUGIN_ID = "plugin-b";

// @covers AC-PLUGINS-CHANGES-VIEWS-001.1
describe("pluginRegistry Changes views", () => {
  afterEach(() => {
    pluginRegistry.unregisterPlugin(PRIMARY_PLUGIN_ID);
    pluginRegistry.unregisterPlugin(SECONDARY_PLUGIN_ID);
  });

  const view = {
    id: "by-folder",
    label: "By folder",
    version: 1,
    render: () => ({ kind: "native" }) as const,
  } as const;

  it("publishes stable owner-scoped views and notifies once per change", () => {
    const changed = vi.fn();
    const unsubscribe = pluginRegistry.subscribe(changed);
    try {
      const owner = pluginRegistry.forPlugin(PRIMARY_PLUGIN_ID);
      const other = pluginRegistry.forPlugin(SECONDARY_PLUGIN_ID);
      const candidate = { ...view, id: "by-status", pluginId: SECONDARY_PLUGIN_ID };
      other.registerChangesView!(view);
      owner.registerChangesView!(candidate);
      candidate.id = "mutated";
      owner.registerChangesView!(view);
      const published = pluginRegistry.getChangesViews();
      expect(published).toEqual([
        { ...view, pluginId: PRIMARY_PLUGIN_ID },
        { ...view, pluginId: PRIMARY_PLUGIN_ID, id: "by-status" },
        { ...view, pluginId: SECONDARY_PLUGIN_ID },
      ]);
      expect(() => owner.registerChangesView!(view)).toThrow(/duplicate/i);
      expect(pluginRegistry.getChangesViews()[0]).toBe(published[0]);
      expect(changed).toHaveBeenCalledTimes(3);
      pluginRegistry.unregisterPlugin(PRIMARY_PLUGIN_ID);
      expect(pluginRegistry.getChangesViews()).toEqual([published[2]]);
      expect(changed).toHaveBeenCalledTimes(4);
    } finally {
      unsubscribe();
    }
  });

  it("rejects malformed descriptors before publication", () => {
    const scoped = pluginRegistry.forPlugin(PRIMARY_PLUGIN_ID);
    const before = pluginRegistry.getVersion();
    for (const invalid of [
      { id: "" },
      { id: "not safe" },
      { id: 1 },
      { label: " " },
      { version: 2 },
      { render: null },
    ]) {
      expect(() => scoped.registerChangesView!({ ...view, ...invalid } as typeof view)).toThrow(
        /invalid/i,
      );
    }
    expect(pluginRegistry.getChangesViews()).toEqual([]);
    expect(pluginRegistry.getVersion()).toBe(before);
  });

  it("detects optional Changes view support", () => {
    function initialize(registry: Pick<PublicPluginRegistry, "registerChangesView">) {
      registry.registerChangesView?.({
        version: 1,
        id: "native",
        label: "Native",
        render: () => ({ kind: "native" }),
      });
    }

    initialize({});
    const owner = "sdk-changes";
    try {
      initialize(pluginRegistry.forPlugin(owner));
      expect(pluginRegistry.getChangesViews()).toMatchObject([{ pluginId: owner, id: "native" }]);
    } finally {
      pluginRegistry.unregisterPlugin(owner);
    }
  });
});
