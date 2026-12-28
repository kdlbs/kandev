import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "@/lib/ws/client";
import { loadEnvironmentPending, loadRemoteEnvironment } from "./environment-remote";

describe("loadRemoteEnvironment", () => {
  it("loads inventory conflicts without requesting repository files", async () => {
    const request = vi.fn(async (action: string) => {
      if (action === "task.environment.conflicts") {
        return {
          conflicts: [],
          sources: [
            {
              key: "API_URL",
              origin: { kind: "executor_profile" },
              disposition: "selected",
            },
          ],
        };
      }
      throw new Error(`unexpected request: ${action}`);
    });
    const result = await loadRemoteEnvironment({ request } as unknown as WebSocketClient, "s-1");

    expect(result).toEqual({
      conflicts: [],
      sources: [
        {
          key: "API_URL",
          origin: { kind: "executor_profile" },
          disposition: "selected",
        },
      ],
      conflictsUnavailable: false,
    });
    expect(request).toHaveBeenCalledTimes(1);
    expect(request).toHaveBeenCalledWith("task.environment.conflicts", { session_id: "s-1" });
  });

  it("reports failed conflict metadata without discarding source groups", async () => {
    const result = await loadRemoteEnvironment(
      { request: vi.fn().mockRejectedValue(new Error("denied")) } as unknown as WebSocketClient,
      "s-1",
    );

    expect(result).toEqual({ conflicts: [], sources: [], conflictsUnavailable: true });
  });
});

function client(handlers: Record<string, () => Promise<unknown>>): WebSocketClient {
  return {
    request: vi.fn((action: string) => handlers[action]()),
  } as unknown as WebSocketClient;
}

describe("loadEnvironmentPending", () => {
  it("returns the pending session keys", async () => {
    const result = await loadEnvironmentPending(
      client({
        "task.environment.pending": async () => ({
          environment: true,
          recorded: true,
          keys: [{ key: "API_URL", change: "changed" }],
        }),
      }),
      "s-1",
    );
    expect(result).toEqual({
      status: "ready",
      environment: true,
      recorded: true,
      untracked: false,
      keys: [{ key: "API_URL", change: "changed" }],
      identity: "",
      lastKnownPending: false,
    });
  });

  it("keeps failed pending checks unavailable", async () => {
    const result = await loadEnvironmentPending(
      client({
        "task.environment.pending": async () => {
          throw new Error("denied");
        },
      }),
      "s-1",
    );
    expect(result.status).toBe("unavailable");
  });

  it("coalesces overlapping reads for the same session and WebSocket", async () => {
    let resolve!: (value: unknown) => void;
    const response = new Promise((done) => {
      resolve = done;
    });
    const request = vi.fn(() => response);
    const websocket = { request } as unknown as WebSocketClient;

    const first = loadEnvironmentPending(websocket, "s-1");
    const second = loadEnvironmentPending(websocket, "s-1");
    expect(request).toHaveBeenCalledTimes(1);

    resolve({ environment: true, recorded: true, keys: [] });
    await expect(Promise.all([first, second])).resolves.toEqual([
      {
        status: "ready",
        environment: true,
        recorded: true,
        untracked: false,
        keys: [],
        identity: "",
        lastKnownPending: false,
      },
      {
        status: "ready",
        environment: true,
        recorded: true,
        untracked: false,
        keys: [],
        identity: "",
        lastKnownPending: false,
      },
    ]);
  });
});
