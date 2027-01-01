import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { postCardData } from "./chat-card-api";

const fetchSpy = vi.fn<typeof fetch>();
const WORKSPACE_ID = "workspace-1";
const CARD_ID = "card-1";
const DATA_KEY = "todo.items";

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(() => vi.unstubAllGlobals());

describe("chat card saved data transport", () => {
  it("posts the workspace, card, key and JSON value to the shared data route", async () => {
    fetchSpy.mockResolvedValueOnce(
      new Response(JSON.stringify({ value: { value: ["one", "two"], revision: 1 } }), {
        status: 200,
      }),
    );

    await postCardData({
      workspaceId: WORKSPACE_ID,
      id: CARD_ID,
      key: DATA_KEY,
      digest: "digest-1",
      value: ["one", "two"],
      baseRevision: 0,
    });

    const [url, init] = fetchSpy.mock.calls[0]!;
    expect(String(url)).toContain("/api/plugins/chat-card/v1/data");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({
      workspaceId: "workspace-1",
      id: "card-1",
      key: "todo.items",
      value: ["one", "two"],
      digest: "digest-1",
      baseRevision: 0,
    });
    expect(init?.credentials).toBe("include");
    expect(init?.keepalive).toBe(true);
  });

  it("surfaces the server rejection so the hook can keep its local value", async () => {
    fetchSpy.mockResolvedValueOnce(
      new Response(JSON.stringify({ error: "too much data" }), {
        status: 400,
        headers: { "Content-Type": "application/json" },
      }),
    );

    await expect(
      postCardData({
        workspaceId: WORKSPACE_ID,
        id: CARD_ID,
        key: DATA_KEY,
        digest: "digest-1",
        value: ["large"],
        baseRevision: 0,
      }),
    ).rejects.toThrow();
  });

  it("returns the current server value and revision as a conflict", async () => {
    fetchSpy.mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          code: "conflict",
          message: "stale",
          values: { "todo.items": { value: ["milk"], revision: 4 } },
        }),
        { status: 409, headers: { "Content-Type": "application/json" } },
      ),
    );

    await expect(
      postCardData({
        workspaceId: WORKSPACE_ID,
        id: CARD_ID,
        key: DATA_KEY,
        digest: "digest-1",
        value: ["eggs"],
        baseRevision: 3,
      }),
    ).rejects.toMatchObject({ currentValue: ["milk"], revision: 4 });
  });
});
