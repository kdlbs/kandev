import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { FileTreeNode } from "@/lib/types/backend";

const mocks = vi.hoisted(() => ({
  request: vi.fn(),
  state: {
    connection: { status: "connected" },
    turns: { activeBySession: {} as Record<string, string | null> },
  },
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ on: vi.fn(() => () => {}) }),
}));
vi.mock("@/lib/ws/workspace-files", () => ({
  requestFileTree: (...args: unknown[]) => mocks.request(...args),
  requestFileContent: vi.fn(),
  searchWorkspaceFiles: vi.fn(),
}));
vi.mock("@/hooks/domains/session/use-session-agentctl", () => ({
  useSessionAgentctl: () => ({ isReady: true }),
  useEnvironmentAgentctlReady: () => true,
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));

import { useFileBrowserTree } from "./file-browser-hooks";
import { useIgnoredRefresh } from "./file-browser-data";
import { hasUnclassifiedNodes } from "./file-browser-ignored";
import { getVisiblePaths } from "./file-tree-utils";
import { mergeLoadedFolder } from "./file-browser-restore";

const SESSION = "session-1";

const file = (path: string, ignored = false): FileTreeNode => ({
  name: path.split("/").pop() ?? "",
  path,
  is_dir: false,
  size: 1,
  ...(ignored ? { is_ignored: true } : {}),
});
const root = (children: FileTreeNode[]): FileTreeNode => ({
  name: "",
  path: "",
  is_dir: true,
  size: 0,
  children,
});

function mount(showIgnored: boolean) {
  return renderHook(
    ({ show }) => {
      const tree = useFileBrowserTree(SESSION, "env", undefined, undefined, { showIgnored: show });
      useIgnoredRefresh(SESSION, tree, show);
      return tree;
    },
    { initialProps: { show: showIgnored } },
  );
}

beforeEach(() => {
  sessionStorage.clear();
  mocks.request.mockReset();
  mocks.state.turns.activeBySession = {};
});

// @covers AC-UI-IGNORED-FILES-VISIBILITY-003.1, 003.3
describe("Files ignored entries", () => {
  it("requests flags and hides every flagged sibling without reloading", async () => {
    const ignored = Array.from({ length: 2001 }, (_, index) => file(`log-${index}.tmp`, true));
    mocks.request.mockResolvedValue({ root: root([file("tracked.log"), ...ignored]) });
    const hook = mount(true);
    await waitFor(() => expect(hook.result.current.visibleRows).toHaveLength(2002));
    expect(mocks.request.mock.calls[0].slice(2)).toEqual(["", 1, true]);

    hook.rerender({ show: false });

    expect(hook.result.current.visibleRows.map((row) => row.path)).toEqual(["tracked.log"]);
    const tree = hook.result.current.tree!;
    expect(getVisiblePaths(tree, new Set(), false)).toEqual(["tracked.log"]);
    expect(mocks.request).toHaveBeenCalledOnce();
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-004.1, 004.3
  it("rereads after a turn ends and keeps flags when classification fails", async () => {
    mocks.request.mockResolvedValue({ root: root([file("a.png", true)]) });
    mocks.state.turns.activeBySession = { [SESSION]: "turn-1" };
    const hook = mount(true);
    await waitFor(() => expect(hook.result.current.loadState).toBe("loaded"));

    mocks.request.mockResolvedValue({
      root: root([file("a.png"), file("b.png")]),
      ignore_status_failed: [""],
    });
    mocks.state.turns.activeBySession = { [SESSION]: null };
    act(() => hook.rerender({ show: true }));

    await waitFor(() => expect(hook.result.current.visibleRows).toHaveLength(2));
    const [first, second] = hook.result.current.tree!.children!;
    expect(first.is_ignored).toBe(true);
    expect(second.is_ignored).toBeUndefined();
    expect(hasUnclassifiedNodes(hook.result.current.tree)).toBe(true);
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-004.2
  it("runs one more read when the turn ends during the initial load", async () => {
    let finish!: (value: { root: FileTreeNode }) => void;
    mocks.request.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)));
    mocks.request.mockResolvedValue({ root: root([file("late.png", true)]) });
    mocks.state.turns.activeBySession = { [SESSION]: "turn-1" };
    const hook = mount(true);

    mocks.state.turns.activeBySession = { [SESSION]: null };
    act(() => hook.rerender({ show: true }));
    expect(mocks.request).toHaveBeenCalledOnce();
    await act(async () => finish({ root: root([file("early.ts")]) }));

    await waitFor(() =>
      expect(hook.result.current.visibleRows.map((row) => row.path)).toEqual(["late.png"]),
    );
    expect(mocks.request).toHaveBeenCalledTimes(2);
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-004.1
  it("rereads when the choice is turned on, including during the initial load", async () => {
    let finish!: (value: { root: FileTreeNode }) => void;
    mocks.request.mockReturnValueOnce(new Promise((resolve) => (finish = resolve)));
    mocks.request.mockResolvedValue({ root: root([file("new.png", true)]) });
    const hook = mount(false);

    act(() => hook.rerender({ show: true }));
    await act(async () => finish({ root: root([file("early.ts")]) }));

    await waitFor(() =>
      expect(hook.result.current.visibleRows.map((row) => row.path)).toEqual(["new.png"]),
    );
    expect(mocks.request).toHaveBeenCalledTimes(2);

    act(() => hook.rerender({ show: false }));
    expect(mocks.request).toHaveBeenCalledTimes(2);
    act(() => hook.rerender({ show: true }));
    await waitFor(() => expect(mocks.request).toHaveBeenCalledTimes(3));
  });

  it("keeps a folder's own flag when its contents load for the first time", () => {
    const folder: FileTreeNode = { name: "out", path: "out", is_dir: true, is_ignored: true };
    const read: FileTreeNode = {
      name: "out",
      path: "out",
      is_dir: true,
      children: [file("out/a.png", true)],
    };

    const merged = mergeLoadedFolder(root([folder]), read);

    expect(merged.children?.[0].is_ignored).toBe(true);
    expect(merged.children?.[0].children).toHaveLength(1);
  });
});
