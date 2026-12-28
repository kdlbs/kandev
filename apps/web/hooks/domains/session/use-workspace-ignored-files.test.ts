import { createElement, type ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { WorkspaceIgnoredFilesResponse } from "@/lib/types/workspace-files";
import { useWorkspaceIgnoredFiles } from "./use-workspace-ignored-files";

const mocks = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ on: () => () => {} }),
}));
vi.mock("@/lib/ws/workspace-files", () => ({ listWorkspaceIgnoredFiles: mocks.list }));

const entry = (repository: string, path: string) => ({
  repository_name: repository,
  path,
  tree_path: `${repository}/${path}`,
  is_dir: false,
});
const wrapper = ({ children }: { children: ReactNode }) =>
  createElement(StateProvider, null, children);

function mount() {
  return renderHook(
    () => ({ store: useAppStoreApi(), ...useWorkspaceIgnoredFiles("session", true) }),
    { wrapper },
  );
}
type Hook = ReturnType<typeof mount>;
const paths = (hook: Hook) => hook.result.current.listing?.entries.map((item) => item.path);
const connect = (hook: Hook) =>
  act(() => hook.result.current.store.getState().setConnectionStatus("connected"));

beforeEach(() => mocks.list.mockReset());

// @covers AC-UI-IGNORED-FILES-VISIBILITY-004.2, 004.3
describe("useWorkspaceIgnoredFiles", () => {
  it("starts a new read over a held one and drops the old response", async () => {
    let release!: (value: WorkspaceIgnoredFilesResponse) => void;
    mocks.list.mockReturnValueOnce(new Promise((resolve) => (release = resolve)));
    mocks.list.mockResolvedValue({ entries: [entry("a", "new.png")] });
    const hook = mount();
    connect(hook);

    act(() => hook.result.current.refresh());
    await waitFor(() => expect(paths(hook)).toEqual(["new.png"]));
    await act(async () => release({ entries: [entry("a", "old.png")] }));

    expect(paths(hook)).toEqual(["new.png"]);
  });

  it("keeps entries through total and partial failures", async () => {
    mocks.list.mockRejectedValue(new Error("offline"));
    const hook = mount();
    connect(hook);
    await waitFor(() => expect(hook.result.current.listing?.failed).toBe(true));

    mocks.list.mockResolvedValue({ entries: [entry("a", "one"), entry("b", "two")] });
    act(() => hook.result.current.refresh());
    await waitFor(() => expect(paths(hook)).toEqual(["one", "two"]));
    expect(hook.result.current.listing?.failed).toBeFalsy();

    mocks.list.mockResolvedValueOnce({
      entries: [entry("a", "three")],
      failed_repositories: ["b"],
    });
    act(() => hook.result.current.refresh());
    await waitFor(() => expect(paths(hook)).toEqual(["three", "two"]));
  });

  it("keeps a failed repository's truncation marker until it reads completely", async () => {
    mocks.list.mockResolvedValue({
      entries: [entry("a", "one"), entry("b", "two")],
      truncated_repositories: ["b"],
    });
    const hook = mount();
    connect(hook);
    await waitFor(() => expect(paths(hook)).toEqual(["one", "two"]));

    mocks.list.mockResolvedValue({ entries: [entry("a", "three")], failed_repositories: ["b"] });
    act(() => hook.result.current.refresh());
    await waitFor(() => expect(paths(hook)).toEqual(["three", "two"]));
    expect(hook.result.current.listing?.truncated_repositories).toEqual(["b"]);

    mocks.list.mockResolvedValue({ entries: [entry("b", "four")] });
    act(() => hook.result.current.refresh());
    await waitFor(() => expect(paths(hook)).toEqual(["four"]));
    expect(hook.result.current.listing?.truncated_repositories ?? []).toEqual([]);
  });

  // @covers AC-UI-IGNORED-FILES-VISIBILITY-004.1
  it("does not reuse a read held from before the choice was turned off", async () => {
    let release!: (value: WorkspaceIgnoredFilesResponse) => void;
    mocks.list.mockResolvedValue({ entries: [entry("a", "first.png")] });
    const hook = renderHook(
      ({ enabled }) => ({
        store: useAppStoreApi(),
        ...useWorkspaceIgnoredFiles("other", enabled),
      }),
      { wrapper, initialProps: { enabled: true } },
    );
    const shown = () => hook.result.current.listing?.entries.map((item) => item.path);
    act(() => hook.result.current.store.getState().setConnectionStatus("connected"));
    await waitFor(() => expect(shown()).toEqual(["first.png"]));
    mocks.list.mockReturnValueOnce(new Promise((resolve) => (release = resolve)));
    mocks.list.mockResolvedValue({ entries: [entry("a", "new.png")] });
    act(() => hook.result.current.refresh());

    hook.rerender({ enabled: false });
    hook.rerender({ enabled: true });
    await waitFor(() => expect(shown()).toEqual(["new.png"]));
    await act(async () => release({ entries: [entry("a", "old.png")] }));

    expect(shown()).toEqual(["new.png"]);
  });
});
