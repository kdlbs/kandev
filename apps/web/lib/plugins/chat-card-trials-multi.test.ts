import * as React from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import type { BridgeClient } from "./chat-card-session";
import {
  retryChatCard,
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  useChatCard,
  type ChatCardSnapshot,
  type ChatCardState,
} from "./chat-card";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, fetchJson: vi.fn(), fetchResponse: vi.fn() };
});
vi.mock("./host", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./host")>();
  return { ...actual, loadReviewedPlugin: vi.fn(), unloadPlugin: vi.fn() };
});
vi.mock("./host-api", () => ({ buildHostApi: vi.fn(() => ({})) }));

const MODULE_SOURCE = "export {}";
const MODULE_HEADERS = { "content-type": "text/javascript" };
const target = (id: string, title: string) => ({ id, draft: 1, title, digest: `digest-${id}` });

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };
function snapshot(): ChatCardSnapshot {
  return hook.result.current;
}
function cardSnapshot(id: string): ChatCardSnapshot | undefined {
  return snapshot().cards?.find((card) => card.id === id || card.card?.id === id);
}
function start(client: BridgeClient = null) {
  const cleanup = startChatCard({ workspaceId: "ws-1", store: {} as StoreApi<AppState>, client });
  setChatCardConnected(true);
  return cleanup;
}

beforeEach(() => {
  stopChatCard();
  hook = renderHook(() => useChatCard());
  vi.clearAllMocks();
  vi.stubGlobal(
    "URL",
    Object.assign(URL.bind(null), {
      createObjectURL: vi.fn(() => "blob:card"),
      revokeObjectURL: vi.fn(),
    }),
  );
  vi.mocked(loadReviewedPlugin).mockImplementation(async (plugin, _factory, review) => {
    const Component = () => React.createElement("div", null, plugin.id);
    const typed = review as {
      preview?: (routes: Array<{ path: string; Component: typeof Component }>) => Promise<void>;
      confirm: () => Promise<void>;
    };
    await typed.preview?.([{ path: `/plugins/${plugin.id}`, Component }]);
    await typed.confirm();
  });
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

describe("several Home card trial recovery", () => {
  it("skips a refused trial until the next hint so a later card can start", async () => {
    const targetA = target("chat-a", "Card A");
    const targetB = target("chat-b", "Card B");
    const backend: ChatCardState = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: "chat-a",
          revision: 1,
          canUndo: false,
          pending: { operation: "op-a", kind: "apply", target: targetA, claimed: false },
        },
        {
          id: "chat-b",
          revision: 1,
          canUndo: false,
          pending: { operation: "op-b", kind: "apply", target: targetB, claimed: false },
        },
      ],
    };
    const claims: string[] = [];
    const notifier: { handler?: () => void } = {};
    let failedA = false;
    const client: BridgeClient = {
      on(_event, handler) {
        notifier.handler = handler;
        return () => {
          delete notifier.handler;
        };
      },
    };
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      const body = JSON.parse(String(options?.init?.body ?? "{}")) as { operation: string };
      if (path === "claim") {
        claims.push(body.operation);
        if (body.operation === "op-a" && !failedA) {
          failedA = true;
          throw new Error("claim temporarily unavailable");
        }
        const entry = backend.cards!.find(
          (candidate) => candidate.pending?.operation === body.operation,
        )!;
        return {
          value: {
            operation: body.operation,
            handle: `handle-${body.operation}`,
            target: entry.pending!.target,
          },
        };
      }
      if (path === "confirm") {
        const entry = backend.cards!.find(
          (candidate) => candidate.pending?.operation === body.operation,
        )!;
        entry.card = entry.pending!.target;
        entry.pending = undefined;
        entry.canUndo = true;
        entry.revision += 1;
        entry.last = { operation: body.operation, kind: "apply", status: "applied" };
        backend.revision += 1;
        return { value: structuredClone(backend) };
      }
      throw new Error(`unexpected route ${path}`);
    });
    vi.mocked(fetchResponse).mockImplementation(
      async () => new Response(MODULE_SOURCE, { status: 200, headers: MODULE_HEADERS }),
    );

    start(client);
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
    expect(claims).toEqual(["op-a", "op-b"]);

    notifier.handler?.();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    expect(claims).toEqual(["op-a", "op-b", "op-a"]);
  });
});

describe("removed Home card trial", () => {
  it("aborts a pending trial when its card is removed before the entry arrives", async () => {
    const card = target("chat-a", "Card A");
    let backend: ChatCardState = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: "chat-a",
          revision: 1,
          canUndo: false,
          pending: { operation: "op-a", kind: "apply", target: card, claimed: false },
        },
      ],
    };
    const entryGate = Promise.withResolvers<void>();
    const entryStarted = Promise.withResolvers<void>();
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      if (path === "claim") {
        return { value: { operation: "op-a", handle: "handle-a", target: card } };
      }
      throw new Error(`unexpected route ${path}`);
    });
    vi.mocked(fetchResponse).mockImplementation(async (url) => {
      if (String(url).endsWith("/entry")) {
        entryStarted.resolve();
        await entryGate.promise;
      }
      return new Response(MODULE_SOURCE, { status: 200, headers: MODULE_HEADERS });
    });

    start();
    await entryStarted.promise;
    backend = { revision: 2, canUndo: false, cards: [] };
    retryChatCard();
    await waitFor(() => expect(snapshot().cards).toEqual([]));
    entryGate.resolve();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(loadReviewedPlugin).not.toHaveBeenCalled();
  });
});
