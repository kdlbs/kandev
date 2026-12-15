import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "./client";
import { editEnvFile, listEnvFiles, requestTaskEnvironmentConflicts } from "./task-environment";

function clientReturning(response: unknown) {
  const request = vi.fn().mockResolvedValue(response);
  return { client: { request } as unknown as WebSocketClient, request };
}

describe("task environment client", () => {
  it("requests conflicts with an optional repository draft", async () => {
    const { client, request } = clientReturning({
      conflicts: [{ key: "NPM_TOKEN", origins: [{ kind: "repository", name: "api" }] }],
    });
    const result = await requestTaskEnvironmentConflicts(client, "session-1", {
      repository_id: "repo-1",
      secret_bindings: [{ key: "NPM_TOKEN", secret_id: "s1" }],
    });
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", {
      session_id: "session-1",
      draft: { repository_id: "repo-1", secret_bindings: [{ key: "NPM_TOKEN", secret_id: "s1" }] },
    });
    expect(result).toEqual([{ key: "NPM_TOKEN", origins: [{ kind: "repository", name: "api" }] }]);
  });

  it("omits the draft and tolerates a missing conflict list", async () => {
    const { client, request } = clientReturning({});
    await expect(requestTaskEnvironmentConflicts(client, "session-1")).resolves.toEqual([]);
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", { session_id: "session-1" });
  });

  it("lists env files and normalizes missing arrays", async () => {
    const { client, request } = clientReturning({ truncated: true, files: null });
    await expect(listEnvFiles(client, "session-1")).resolves.toEqual({
      truncated: true,
      files: [],
    });
    expect(request).toHaveBeenCalledWith("workspace.env_files.list", { session_id: "session-1" });
  });

  it("returns the edited file or a typed error code", async () => {
    const file = { path: ".env", kind: "worktree", tracked: false, sha256: "b", entries: [] };
    const ok = clientReturning({ file });
    const edit = {
      repository_name: "api",
      path: ".env",
      expected_sha256: "a",
      expected_kind: "worktree" as const,
      ops: [{ op: "set" as const, key: "A", value: "1" }],
    };
    await expect(editEnvFile(ok.client, "session-1", edit)).resolves.toEqual({ ok: true, file });
    expect(ok.request).toHaveBeenCalledWith("workspace.env_files.edit", {
      session_id: "session-1",
      ...edit,
    });

    const conflict = clientReturning({ code: "conflict", error: "changed" });
    await expect(editEnvFile(conflict.client, "session-1", edit)).resolves.toEqual({
      ok: false,
      code: "conflict",
    });

    const unknown = clientReturning({ code: "weird" });
    await expect(editEnvFile(unknown.client, "session-1", edit)).resolves.toEqual({
      ok: false,
      code: "unavailable",
    });
  });
});
