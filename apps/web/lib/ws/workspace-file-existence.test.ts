import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "./client";
import { workspaceFileExists } from "./workspace-file-existence";

function clientWith(children: { name: string; is_dir: boolean }[] | Error) {
  const request = vi.fn(async () => {
    if (children instanceof Error) throw children;
    return { root: { name: "", path: "", is_dir: true, children } };
  });
  return { client: { request } as unknown as WebSocketClient, request };
}

describe("workspaceFileExists", () => {
  it.each([
    ["docs/README.md", "docs", true],
    ["docs/missing.md", "docs", false],
    ["README.md", "", true],
  ])("looks for %s in the listing of its folder", async (path, folder, expected) => {
    const { client, request } = clientWith([{ name: "README.md", is_dir: false }]);

    await expect(workspaceFileExists(client, "s1", path)).resolves.toBe(expected);
    expect(request).toHaveBeenCalledWith("workspace.tree.get", {
      session_id: "s1",
      path: folder,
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

  it("sees a file created after an earlier check", async () => {
    const children: { name: string; is_dir: boolean }[] = [];
    const { client } = clientWith(children);

    await expect(workspaceFileExists(client, "s1", "a.md")).resolves.toBe(false);
    children.push({ name: "a.md", is_dir: false });
    await expect(workspaceFileExists(client, "s1", "a.md")).resolves.toBe(true);
  });
});
