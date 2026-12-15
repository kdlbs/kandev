import { afterEach, describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "./client";
import {
  WORKSPACE_FILE_EXISTENCE_TTL_MS,
  clearWorkspaceFileExistenceCache,
  workspaceFileExists,
} from "./workspace-file-existence";

function clientWith(children: { name: string; is_dir: boolean }[] | Error) {
  const request = vi.fn(async () => {
    if (children instanceof Error) throw children;
    return { root: { name: "", path: "", is_dir: true, children } };
  });
  return { client: { request } as unknown as WebSocketClient, request };
}

afterEach(() => {
  clearWorkspaceFileExistenceCache();
  vi.useRealTimers();
});

describe("workspaceFileExists", () => {
  it("lists the parent folder once for files in the same folder", async () => {
    const { client, request } = clientWith([
      { name: "README.md", is_dir: false },
      { name: "guide.md", is_dir: false },
    ]);

    const results = await Promise.all([
      workspaceFileExists(client, "s1", "docs/README.md"),
      workspaceFileExists(client, "s1", "docs/guide.md"),
      workspaceFileExists(client, "s1", "docs/missing.md"),
    ]);

    expect(results).toEqual([true, true, false]);
    expect(request).toHaveBeenCalledTimes(1);
    expect(request).toHaveBeenCalledWith("workspace.tree.get", {
      session_id: "s1",
      path: "docs",
      depth: 1,
    });
  });

  it("treats a directory with the same name as missing", async () => {
    const { client } = clientWith([{ name: "notes.md", is_dir: true }]);
    await expect(workspaceFileExists(client, "s1", "notes.md")).resolves.toBe(false);
  });

  it("reports missing when the listing fails", async () => {
    const { client } = clientWith(new Error("no such directory"));
    await expect(workspaceFileExists(client, "s1", "data/a.md")).resolves.toBe(false);
  });

  it("lists the folder again after the cache expires", async () => {
    vi.useFakeTimers();
    const { client, request } = clientWith([{ name: "a.md", is_dir: false }]);

    await workspaceFileExists(client, "s1", "a.md");
    vi.advanceTimersByTime(WORKSPACE_FILE_EXISTENCE_TTL_MS + 1);
    await workspaceFileExists(client, "s1", "a.md");

    expect(request).toHaveBeenCalledTimes(2);
  });
});
