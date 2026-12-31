import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { postCardData } from "./chat-card-api";

const fetchSpy = vi.fn<typeof fetch>();

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(() => vi.unstubAllGlobals());

describe("chat card saved data transport", () => {
  it("posts the workspace, card, key and JSON value to the shared data route", async () => {
    fetchSpy.mockResolvedValueOnce(new Response(null, { status: 204 }));

    await postCardData("workspace-1", "card-1", "todo.items", ["one", "two"]);

    const [url, init] = fetchSpy.mock.calls[0]!;
    expect(String(url)).toContain("/api/plugins/chat-card/v1/data");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({
      workspaceId: "workspace-1",
      id: "card-1",
      key: "todo.items",
      value: ["one", "two"],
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

    await expect(postCardData("workspace-1", "card-1", "todo.items", ["large"])).rejects.toThrow();
  });
});
