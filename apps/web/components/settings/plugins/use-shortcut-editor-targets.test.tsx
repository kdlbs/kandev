import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { PluginRecord } from "@/lib/types/plugins";
import { useShortcutEditorTargets } from "./use-shortcut-editor-targets";

const PLUGIN = {
  id: "voice",
  ui: {
    keybindings: [
      { id: "toggle", default: "mod+u", description: "Toggle" },
      { id: "broken", default: "banana", description: "Broken" },
    ],
  },
} as unknown as PluginRecord;

function mountPoint(owner: string) {
  const wrapper = document.createElement("div");
  wrapper.setAttribute("data-plugin-personal-owner", owner);
  const node = document.createElement("div");
  wrapper.append(node);
  return node;
}

afterEach(() => cleanup());

describe("useShortcutEditorTargets", () => {
  it("offers a stable mount only for bindings the host can edit", () => {
    const { result, rerender } = renderHook(
      ({ plugin }) => useShortcutEditorTargets("voice", plugin),
      {
        initialProps: { plugin: PLUGIN },
      },
    );
    const first = result.current.shortcutEditor("toggle");
    expect(first).not.toBeNull();
    expect(result.current.shortcutEditor("unknown")).toBeNull();
    expect(result.current.shortcutEditor("broken")).toBeNull();

    rerender({ plugin: { ...PLUGIN } });
    expect(result.current.shortcutEditor("toggle")?.ref).toBe(first?.ref);
  });

  it("tracks mount points and ignores one outside the plugin's own contribution", () => {
    const { result } = renderHook(() => useShortcutEditorTargets("voice", PLUGIN));
    const ref = result.current.shortcutEditor("toggle")!.ref;
    const own = mountPoint("voice");

    act(() => ref(own));
    expect(result.current.targets.get("toggle")).toBe(own);
    act(() => ref(mountPoint("another")));
    expect(result.current.targets.size).toBe(0);
    act(() => ref(own));
    act(() => ref(null));
    expect(result.current.targets.size).toBe(0);
  });
});
