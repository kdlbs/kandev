import { useState } from "react";
import { act, cleanup, render, renderHook, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { pluginRegistry } from "@/lib/plugins/registry";
import type { ChangesViewInput, ChangesViewRegistration } from "@/lib/plugins/types";
import { TaskArchivedProvider } from "./task-archived-context";
import { ChangesViewPicker, useChangesViewChoice } from "./changes-view-choice";
import { TaskPanelLayoutProvider } from "./task-panel-context";

const owner = "layers";
const state = {
  features: { workbench: true },
  auth: { mode: "enabled", authenticated: true, user: { id: "alice" } },
  tasks: { activeTaskId: "task" },
  taskOverview: { byId: { task: { workspaceId: "one" } } },
};
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (data: typeof state) => unknown) => select(state),
}));
const files = {
  stagedFiles: [],
  unstagedFiles: [
    {
      path: "file",
      status: "modified" as const,
      staged: false,
      plus: 2,
      minus: 1,
      oldPath: undefined,
    },
  ],
};
const renderGroups = ({ files }: ChangesViewInput) => ({
  kind: "groups" as const,
  groups: [{ id: "g", label: "Group", fileIds: files.map((f) => f.id) }],
});
function publish(render: ChangesViewRegistration["render"] = renderGroups) {
  act(() =>
    pluginRegistry.runAtomicMutation(() => {
      pluginRegistry.unregisterPlugin(owner);
      pluginRegistry.forPlugin(owner).registerChangesView!({
        version: 1,
        id: "layer",
        label: "By layer",
        render,
      });
    }),
  );
}
function useChoice() {
  return useChangesViewChoice(files, undefined, "task-context");
}
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  localStorage.clear();
  pluginRegistry.unregisterPlugin(owner);
  state.features.workbench = true;
  state.auth.user.id = "alice";
  state.taskOverview.byId.task.workspaceId = "one";
});

it.each([false, true])(
  "uses native Changes with the flag %s and applies the saved plugin view only when enabled",
  (enabled) => {
    state.features.workbench = enabled;
    const render = vi.fn(renderGroups);
    publish(render);
    const key = "kandev:changes-view:v1:" + JSON.stringify(["user", "alice", "one"]);
    const selected = JSON.stringify([owner, "layer"]);
    localStorage.setItem(key, selected);

    const { result } = renderHook(useChoice);

    expect(result.current.visible).toBe(enabled);
    expect(result.current.current.registration.id).toBe(enabled ? "layer" : "native");
    if (enabled) expect(result.current.view).toBeDefined();
    else expect(result.current.view).toBeUndefined();
    expect(render).toHaveBeenCalledTimes(enabled ? 1 : 0);
    expect(localStorage.getItem(key)).toBe(selected);
  },
);

// @covers AC-PLUGINS-CHANGES-VIEWS-001.4 AC-PLUGINS-CHANGES-VIEWS-001.6
it("scopes preferences, updates other consumers and reports a failed write", () => {
  publish();
  const a = renderHook(useChoice);
  const b = renderHook(useChoice);
  expect(a.result.current.view).toBeUndefined();
  act(() => a.result.current.select(a.result.current.options[1].key));
  expect(b.result.current.view?.unstaged.get("")?.[0]?.label).toBe("Group");
  state.auth.user.id = "bob";
  a.rerender();
  expect(a.result.current.view).toBeUndefined();
  state.auth.user.id = "alice";
  state.taskOverview.byId.task.workspaceId = "two";
  a.rerender();
  expect(a.result.current.view).toBeUndefined();
  state.taskOverview.byId.task.workspaceId = "one";
  a.rerender();
  expect(a.result.current.view).toBeDefined();
  const storageKey = localStorage.key(0)!;
  const stored = localStorage.getItem(storageKey);
  vi.spyOn(window.localStorage, "removeItem").mockImplementation(() => {
    throw new Error("blocked");
  });
  act(() => a.result.current.select(a.result.current.options[0].key));
  expect(a.result.current.unsaved).toBe(true);
  render(<ChangesViewPicker choice={a.result.current} />);
  expect(screen.getByRole("status").textContent).toBe(
    "This view could not be saved in this browser.",
  );
  expect(a.result.current.view).toBeUndefined();
  expect(localStorage.getItem(storageKey)).toBe(stored);
  vi.restoreAllMocks();
  act(() => window.dispatchEvent(new StorageEvent("storage", { key: storageKey })));
  expect(a.result.current.view).toBeDefined();
  expect(a.result.current.unsaved).toBe(false);
  act(() => a.result.current.select(a.result.current.options[0].key));
  expect(localStorage.getItem(storageKey)).toBeNull();
});

// @covers AC-PLUGINS-CHANGES-VIEWS-001.5 AC-PLUGINS-CHANGES-VIEWS-001.6
it("reprojects the committed generation and recovers after a provider disappears", () => {
  const first = vi.fn(renderGroups);
  publish(first);
  const { result, rerender } = renderHook(useChoice);
  expect(first).not.toHaveBeenCalled();
  act(() => result.current.select(result.current.options[1].key));
  expect(result.current.view).toBeDefined();
  rerender();
  expect(first).toHaveBeenCalledTimes(1);
  const broken = vi.fn(() => {
    throw new Error("private path");
  });
  const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
  publish(broken);
  expect(result.current.unavailable).toBe(true);
  expect(result.current.view).toBeUndefined();
  expect(warn).toHaveBeenCalledTimes(1);
  expect(JSON.stringify(warn.mock.calls)).not.toContain("private path");
  publish();
  expect(result.current.view).toBeDefined();
  act(() => pluginRegistry.unregisterPlugin(owner));
  expect(result.current.unavailable).toBe(true);
  expect(result.current.options).toHaveLength(1);
  function Panel() {
    const choice = useChoice();
    const [list, setList] = useState<HTMLDivElement | null>(null);
    return (
      <>
        {choice.visible && <ChangesViewPicker choice={choice} fallbackFocus={list} />}
        <div ref={setList} tabIndex={-1} data-testid="files" />
      </>
    );
  }
  render(<Panel />);
  const restore = screen.getByRole("button", { name: "Restore default" });
  restore.focus();
  act(() => restore.click());
  expect(document.activeElement).toBe(screen.getByTestId("files"));
  publish();
  expect(result.current.view).toBeUndefined();
  expect(result.current.unavailable).toBe(false);
});

it("defers for archived tasks and a workspace belonging to a different task", () => {
  const render = vi.fn(renderGroups);
  publish(render);
  const a = renderHook(useChoice);
  act(() => a.result.current.select(a.result.current.options[1].key));
  expect(render).toHaveBeenCalled();
  render.mockClear();
  const b = renderHook(useChoice, {
    wrapper: ({ children }) => (
      <TaskPanelLayoutProvider taskId="outgoing" workspaceId="one">
        {children}
      </TaskPanelLayoutProvider>
    ),
  });
  expect(b.result.current.visible).toBe(false);
  const archived = renderHook(useChoice, {
    wrapper: ({ children }) => (
      <TaskArchivedProvider value={{ isArchived: true }}>{children}</TaskArchivedProvider>
    ),
  });
  expect(archived.result.current.visible).toBe(false);
  expect(render).not.toHaveBeenCalled();
});

it("leaves missing scopes and malformed preferences on the native list", () => {
  const render = vi.fn(renderGroups);
  publish(render);
  const { result, rerender } = renderHook(useChoice);
  act(() => result.current.select(result.current.options[1].key));
  const key = localStorage.key(0)!;
  const stored = localStorage.getItem(key);
  render.mockClear();
  state.taskOverview.byId.task.workspaceId = "";
  rerender();
  expect(result.current.visible).toBe(false);
  act(() => result.current.select(result.current.options[0].key));
  expect(localStorage.getItem(key)).toBe(stored);
  state.taskOverview.byId.task.workspaceId = "one";
  localStorage.setItem(key, "malformed");
  rerender();
  expect(result.current.visible).toBe(true);
  expect(result.current.unavailable).toBe(true);
  expect(result.current.view).toBeUndefined();
  expect(render).not.toHaveBeenCalled();
  act(() => result.current.select(result.current.options[0].key));
  expect(localStorage.getItem(key)).toBeNull();
});

it("distinguishes views sharing the same display label and owner", () => {
  publish();
  pluginRegistry.forPlugin(owner).registerChangesView!({
    version: 1,
    id: "another",
    label: "By layer",
    render: renderGroups,
  });
  const { result } = renderHook(useChoice);
  expect(result.current.options.map((option) => option.owner)).toEqual([
    undefined,
    "layers / another",
    "layers / layer",
  ]);
});
