import { describe, expect, it, vi } from "vitest";
import type { WebSocketClient } from "@/lib/ws/client";
import { loadRemoteEnvironment } from "./environment-remote";

function client(handlers: Record<string, () => Promise<unknown>>): WebSocketClient {
  return {
    request: vi.fn((action: string) => handlers[action]()),
  } as unknown as WebSocketClient;
}

describe("loadRemoteEnvironment", () => {
  it("returns env files and conflicts", async () => {
    const result = await loadRemoteEnvironment(
      client({
        "workspace.env_files.list": async () => ({ truncated: true, files: [] }),
        "task.environment.conflicts": async () => ({
          conflicts: [{ key: "A", origins: [{ kind: "executor_profile" }] }],
        }),
      }),
      "s-1",
    );
    expect(result.envFiles).toEqual({ status: "ready", truncated: true, files: [] });
    expect(result.conflicts).toHaveLength(1);
  });

  it("keeps each source independent when the other fails", async () => {
    const result = await loadRemoteEnvironment(
      client({
        "workspace.env_files.list": async () => {
          throw new Error("agentctl not ready");
        },
        "task.environment.conflicts": async () => ({ conflicts: [] }),
      }),
      "s-1",
    );
    expect(result.envFiles).toEqual({ status: "unavailable", truncated: false, files: [] });
    expect(result.conflicts).toEqual([]);
    expect(result.conflictsUnavailable).toBe(false);
  });

  it("reports unavailable conflicts without failing env files", async () => {
    const result = await loadRemoteEnvironment(
      client({
        "workspace.env_files.list": async () => ({ files: [] }),
        "task.environment.conflicts": async () => {
          throw new Error("denied");
        },
      }),
      "s-1",
    );
    expect(result.envFiles.status).toBe("ready");
    expect(result.conflictsUnavailable).toBe(true);
  });
});
