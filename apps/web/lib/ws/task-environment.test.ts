import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "./client";
import { WebSocketRequestError } from "./request-error";
import {
  requestEnvironmentReload,
  requestTaskEnvironmentConflicts,
  requestTaskEnvironmentKeep,
  requestTaskEnvironmentPending,
  requestTaskEnvironmentPreview,
} from "./task-environment";

const SESSION_ID = "session-1";
const EXECUTION_ID = "execution-1";

function clientReturning(response: unknown) {
  const request = vi.fn().mockResolvedValue(response);
  return { client: { request } as unknown as WebSocketClient, request };
}

describe("task environment client", () => {
  it("requests conflicts with an optional repository draft", async () => {
    const { client, request } = clientReturning({
      conflicts: [{ key: "NPM_TOKEN", origins: [{ kind: "repository", name: "api" }] }],
    });
    const result = await requestTaskEnvironmentConflicts(client, SESSION_ID, {
      repository_id: "repo-1",
      secret_bindings: [{ key: "NPM_TOKEN", secret_id: "s1" }],
    });
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", {
      session_id: SESSION_ID,
      draft: { repository_id: "repo-1", secret_bindings: [{ key: "NPM_TOKEN", secret_id: "s1" }] },
    });
    expect(result).toEqual([{ key: "NPM_TOKEN", origins: [{ kind: "repository", name: "api" }] }]);
  });

  it("omits the draft and tolerates a missing conflict list", async () => {
    const { client, request } = clientReturning({});
    await expect(requestTaskEnvironmentConflicts(client, SESSION_ID)).resolves.toEqual([]);
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", { session_id: SESSION_ID });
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

    await expect(requestTaskEnvironmentPreview(client, SESSION_ID)).resolves.toEqual(response);
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", { session_id: SESSION_ID });
  });
});

describe("task environment pending client", () => {
  it("requests pending launch keys", async () => {
    const { client, request } = clientReturning({
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" }],
    });
    await expect(requestTaskEnvironmentPending(client, SESSION_ID)).resolves.toEqual({
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" }],
    });
    expect(request).toHaveBeenCalledWith("task.environment.pending", { session_id: SESSION_ID });
  });

  it("maps reload eligibility on the pending view", async () => {
    const { client } = clientReturning({
      environment: true,
      recorded: true,
      keys: [],
      reload: { available: false, reason: "cannot_restore" },
    });
    await expect(requestTaskEnvironmentPending(client, SESSION_ID)).resolves.toMatchObject({
      reload: { available: false, reason: "cannot_restore" },
    });
  });

  it("reports a session whose environment was removed", async () => {
    const { client } = clientReturning({
      environment: false,
      recorded: false,
      keys: [],
      environment_removed: true,
    });
    await expect(requestTaskEnvironmentPending(client, SESSION_ID)).resolves.toEqual({
      environment: false,
      recorded: false,
      keys: [],
      environment_removed: true,
    });
  });
});

describe("task environment keep client", () => {
  it("passes the settings revision and whether the user kept old values", async () => {
    const { client } = clientReturning({
      environment: true,
      recorded: true,
      keys: [{ key: "API_URL", change: "changed" }],
      revision: "rev-1",
      kept: true,
    });
    await expect(requestTaskEnvironmentPending(client, SESSION_ID)).resolves.toMatchObject({
      revision: "rev-1",
      kept: true,
    });
  });

  it("keeps or restores the warning for a revision", async () => {
    const { client, request } = clientReturning({ kept: true });
    await expect(requestTaskEnvironmentKeep(client, SESSION_ID, "rev-1", true)).resolves.toBe(true);
    expect(request).toHaveBeenCalledWith("task.environment.keep", {
      session_id: SESSION_ID,
      revision: "rev-1",
      keep: true,
    });
  });
});

describe("task environment reload client", () => {
  it("reports a reload as succeeded only after the backend answers", async () => {
    const { client, request } = clientReturning({ session_id: SESSION_ID, state: "succeeded" });
    await expect(requestEnvironmentReload(client, SESSION_ID, EXECUTION_ID)).resolves.toEqual({
      state: "succeeded",
      executionId: EXECUTION_ID,
    });
    expect(request).toHaveBeenCalledWith(
      "session.reload_environment",
      { session_id: SESSION_ID, agent_execution_id: EXECUTION_ID },
      expect.any(Number),
    );
  });

  it("returns a refused reload's code and key, and rethrows transport failures", async () => {
    const refused = new WebSocketRequestError("refused", "CONFLICT", {
      code: "conflict",
      key: "NPM_TOKEN",
    });
    const client = { request: vi.fn().mockRejectedValue(refused) } as unknown as WebSocketClient;
    await expect(requestEnvironmentReload(client, SESSION_ID, EXECUTION_ID)).resolves.toEqual({
      state: "failed",
      executionId: EXECUTION_ID,
      code: "conflict",
      key: "NPM_TOKEN",
    });

    const lost = new Error("socket closed");
    const offline = { request: vi.fn().mockRejectedValue(lost) } as unknown as WebSocketClient;
    await expect(requestEnvironmentReload(offline, SESSION_ID, EXECUTION_ID)).rejects.toBe(lost);
  });
});
