import { beforeEach, describe, expect, it, vi } from "vitest";

const { fetchJson } = vi.hoisted(() => ({ fetchJson: vi.fn() }));

vi.mock("@/lib/api/client", () => ({
  fetchJson: (...args: unknown[]) => fetchJson(...args),
}));

import { listSubagentMessages, listSubagents } from "@/lib/api/domains/subagent-api";

beforeEach(() => {
  fetchJson.mockReset();
  fetchJson.mockResolvedValue({});
});

describe("subagent API", () => {
  it("encodes both IDs without trimming", async () => {
    await listSubagents("session/a b");
    expect(fetchJson).toHaveBeenCalledWith(
      "/api/v1/task-sessions/session%2Fa%20b/subagents",
      undefined,
    );

    await listSubagentMessages("session/a b", " call-1\npart-two ", {
      before: "cursor\nid",
      limit: 25,
    });
    expect(fetchJson).toHaveBeenLastCalledWith(
      "/api/v1/task-sessions/session%2Fa%20b/subagents/%20call-1%0Apart-two%20/messages?before=cursor%0Aid&limit=25",
      undefined,
    );
  });

  it("omits empty optional message parameters", async () => {
    await listSubagentMessages("session-1", "call-1");
    expect(fetchJson).toHaveBeenLastCalledWith(
      "/api/v1/task-sessions/session-1/subagents/call-1/messages",
      undefined,
    );
  });
});
