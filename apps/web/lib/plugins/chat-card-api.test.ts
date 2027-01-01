import { afterEach, beforeEach, expect, it, vi } from "vitest";
import * as cardApi from "./chat-card-api";
import { fetchCardState, postCardData } from "./chat-card-api";

const fetchSpy = vi.fn<typeof fetch>();
const WORKSPACE_ID = "workspace-1";
const CARD_ID = "card-1";
const DATA_KEY = "todo.items";

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(() => vi.unstubAllGlobals());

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
    selection: 2,
    changed: 4,
    requestId: "request-1",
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
    selection: 2,
    changed: 4,
    requestId: "request-1",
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
      selection: 2,
      changed: 4,
      requestId: "request-2",
    }),
  ).rejects.toThrow();
});

it("returns the current server value and revision as a conflict", async () => {
  fetchSpy.mockResolvedValueOnce(
    new Response(
      JSON.stringify({
        code: "conflict",
        message: "stale",
        selection: 2,
        changed: 4,
        digest: "digest-1",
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
      selection: 2,
      changed: 4,
      requestId: "request-3",
    }),
  ).rejects.toMatchObject({ currentValue: ["milk"], revision: 4 });
});

it("marks a conflict from another card version as non-replayable", async () => {
  fetchSpy.mockResolvedValueOnce(
    new Response(
      JSON.stringify({
        code: "conflict",
        selection: 3,
        changed: 5,
        digest: "digest-2",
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
      selection: 2,
      changed: 4,
      requestId: "request-4",
    }),
  ).rejects.toMatchObject({
    canReplay: false,
    selection: 3,
    changed: 5,
    digest: "digest-2",
  });
});

it("includes the browser timezone on the card state read", async () => {
  fetchSpy.mockResolvedValueOnce(
    new Response(JSON.stringify({ value: { revision: 1, canUndo: false } }), { status: 200 }),
  );

  await fetchCardState(WORKSPACE_ID);

  const [url] = fetchSpy.mock.calls[0]!;
  expect(new URL(String(url), "http://localhost").searchParams.get("timezone")).toBe(
    Intl.DateTimeFormat().resolvedOptions().timeZone,
  );
});

it("posts card refresh actions to the shared refresh route", async () => {
  fetchSpy.mockResolvedValueOnce(
    new Response(JSON.stringify({ value: { revision: 2, canUndo: false } }), { status: 200 }),
  );
  const postRefresh = (
    cardApi as unknown as {
      postCardRefresh?: (
        workspaceId: string,
        id: string,
        action: "pause" | "resume" | "stop",
      ) => Promise<unknown>;
    }
  ).postCardRefresh;

  expect(postRefresh).toBeTypeOf("function");
  await postRefresh!(WORKSPACE_ID, CARD_ID, "pause");

  const [url, init] = fetchSpy.mock.calls[0]!;
  expect(String(url)).toContain("/api/plugins/chat-card/v1/refresh");
  expect(init?.method).toBe("POST");
  expect(JSON.parse(String(init?.body))).toEqual({
    workspaceId: WORKSPACE_ID,
    id: CARD_ID,
    action: "pause",
  });
});
