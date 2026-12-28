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
});
