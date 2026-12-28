import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "./client";
import {
  requestTaskEnvironmentConflicts,
  requestTaskEnvironmentPending,
  requestTaskEnvironmentPreview,
} from "./task-environment";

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

  it("returns privacy-safe source dispositions with the existing conflict list", async () => {
    const response = {
      conflicts: [{ key: "TOKEN", origins: [{ kind: "repository", name: "api" }] }],
      sources: [
        {
          key: "TOKEN",
          origin: { kind: "repository", name: "api" },
          disposition: "conflicting",
        },
        {
          key: "TOKEN",
          origin: { kind: "executor_profile" },
          disposition: "overridden",
        },
      ],
    };
    const { client, request } = clientReturning(response);

    await expect(requestTaskEnvironmentPreview(client, "session-1")).resolves.toEqual(response);
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", { session_id: "session-1" });
  });

  it("requests pending launch keys", async () => {
    const { client, request } = clientReturning({
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" }],
    });
    await expect(requestTaskEnvironmentPending(client, "session-1")).resolves.toEqual({
      environment: true,
      recorded: true,
      untracked: false,
      keys: [{ key: "API_URL", change: "changed" }],
    });
    expect(request).toHaveBeenCalledWith("task.environment.pending", { session_id: "session-1" });
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5
  it("keeps the untracked flag of a session without a usable baseline", async () => {
    const { client } = clientReturning({
      environment: true,
      recorded: false,
      untracked: true,
      keys: [],
    });
    await expect(requestTaskEnvironmentPending(client, "session-1")).resolves.toEqual({
      environment: true,
      recorded: false,
      untracked: true,
      keys: [],
    });
  });
});
