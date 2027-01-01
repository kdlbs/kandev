import * as React from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import {
  allowChatCard,
  dismissRemovedCard,
  removeChatCard,
  retryChatCard,
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  undoChatCard,
  useChatCard,
  type ChatCardEntry,
  type ChatCardSnapshot,
  type ChatCardState,
  type ChatCardVersion,
} from "./chat-card";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, fetchJson: vi.fn(), fetchResponse: vi.fn() };
});
vi.mock("./host", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./host")>();
  return { ...actual, loadReviewedPlugin: vi.fn(), unloadPlugin: vi.fn() };
});
vi.mock("./chat-card-host-context", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./chat-card-host-context")>();
  return { ...actual, flushChatCardSavedWrites: flushSavedWritesMock };
});
vi.mock("./host-api", () => ({ buildHostApi: vi.fn(() => ({})) }));

const MODULE_SOURCE = "export {}";
const MODULE_HEADERS = { "content-type": "text/javascript" };
const CHAT_CARD_API_PREFIX = "/api/plugins/chat-card/v1/";
const { flushSavedWritesMock } = vi.hoisted(() => ({ flushSavedWritesMock: vi.fn() }));
const cardA: ChatCardVersion = { id: "chat-a", draft: 1, title: "Card A", digest: "digest-a" };
const cardB: ChatCardVersion = { id: "chat-b", draft: 1, title: "Card B", digest: "digest-b" };
const liveEntry = (id: string, card: ChatCardVersion, revision = 1): ChatCardEntry => ({
  id,
  title: card.title,
  revision,
  card,
  canUndo: true,
});
const state = (cards: ChatCardEntry[], revision = 1): ChatCardState => ({
  revision,
  canUndo: false,
  cards,
});

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };
function snapshot(): ChatCardSnapshot {
  return hook.result.current;
}
function cardSnapshot(id: string): ChatCardSnapshot | undefined {
  return snapshot().cards?.find((card) => card.id === id || card.card?.id === id);
}
function start() {
  const cleanup = startChatCard({
    workspaceId: "ws-1",
    store: {} as StoreApi<AppState>,
    client: null,
  });
  setChatCardConnected(true);
  return cleanup;
}
function installModuleResponse(onFetch?: (url: string) => void) {
  vi.mocked(fetchResponse).mockImplementation(async (url) => {
    onFetch?.(String(url));
    return new Response(MODULE_SOURCE, { status: 200, headers: MODULE_HEADERS });
  });
}

beforeEach(() => {
  stopChatCard();
  hook = renderHook(() => useChatCard());
  vi.clearAllMocks();
  flushSavedWritesMock.mockReset().mockReturnValue(undefined);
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
  vi.useRealTimers();
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

describe("overlapping Home card mutations", () => {
  it.each([
    ["remove first", ["remove", "allow"] as const],
    ["allow first", ["allow", "remove"] as const],
  ])("refreshes after replies in either order (%s)", async (_label, releaseOrder) => {
    const targetB = { ...cardB, draft: 2, title: "Card B updated" };
    const pendingB: ChatCardEntry = {
      id: "chat-b",
      title: targetB.title,
      revision: 1,
      canUndo: false,
      pending: {
        operation: "op-b",
        kind: "apply",
        target: targetB,
        claimed: false,
        needsApproval: true,
      },
    };
    const initial = state([liveEntry("chat-a", cardA), pendingB]);
    const removedA: ChatCardEntry = {
      id: "chat-a",
      title: cardA.title,
      revision: 2,
      canUndo: true,
      removed: true,
      last: { operation: "remove-a", kind: "remove", status: "removed" },
    };
    const allowedB: ChatCardEntry = {
      id: "chat-b",
      title: targetB.title,
      revision: 2,
      card: targetB,
      canUndo: true,
      last: { operation: "op-b", kind: "apply", status: "applied" },
    };
    const removeReply = state([removedA, pendingB], 2);
    const allowReply = state([liveEntry("chat-a", cardA), allowedB], 2);
    let server = initial;
    const gates = {
      remove: Promise.withResolvers<void>(),
      allow: Promise.withResolvers<void>(),
    };
    const calls: string[] = [];
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") return { value: structuredClone(server) };
      if (path === "remove" || path === "allow") {
        calls.push(path);
        await gates[path].promise;
        return { value: structuredClone(path === "remove" ? removeReply : allowReply) };
      }
      throw new Error(`unexpected route ${path}`);
    });
    installModuleResponse();

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("approval"));
    const remove = removeChatCard("chat-a");
    const allow = allowChatCard("chat-b");
    await waitFor(() => expect(calls).toEqual(["remove", "allow"]));
    server = state([removedA, allowedB], 3);

    for (const action of releaseOrder) {
      gates[action].resolve();
      await (action === "remove" ? remove : allow);
    }
    server = state([removedA, allowedB], 3);

    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("removed"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
    expect(snapshot().state?.cards?.find((entry) => entry.id === "chat-a")?.last?.status).toBe(
      "removed",
    );
    expect(snapshot().state?.cards?.find((entry) => entry.id === "chat-b")?.last?.status).toBe(
      "applied",
    );
  });
});

describe("Home card removal while saved writes are pending", () => {
  function configureRemoveReplies() {
    const initial = state([liveEntry("chat-a", cardA)]);
    const removed = state(
      [
        {
          id: "chat-a",
          title: cardA.title,
          revision: 2,
          canUndo: true,
          removed: true,
          last: { operation: "remove-a", kind: "remove", status: "removed" },
        },
      ],
      2,
    );
    let server = initial;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") return { value: structuredClone(server) };
      if (path === "remove") {
        server = removed;
        return { value: structuredClone(removed) };
      }
      throw new Error(`unexpected route ${path}`);
    });
    installModuleResponse();
  }

  it("removes the card even when flushing saved data rejects", async () => {
    configureRemoveReplies();
    flushSavedWritesMock.mockRejectedValueOnce(new Error("offline"));
    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));

    await removeChatCard("chat-a");

    expect(cardSnapshot("chat-a")?.phase).toBe("removed");
  });

  it("removes the card when flushing saved data never settles", async () => {
    configureRemoveReplies();
    flushSavedWritesMock.mockReturnValueOnce(new Promise<void>(() => {}));
    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    vi.useFakeTimers();

    const removing = removeChatCard("chat-a");
    await vi.advanceTimersByTimeAsync(2_000);
    await removing;

    expect(cardSnapshot("chat-a")?.phase).toBe("removed");
  });
});

describe("Home card mutation refreshes", () => {
  it("discards a GET that was in flight when a mutation reply arrived", async () => {
    const initial = state([liveEntry("chat-a", cardA), liveEntry("chat-b", cardB)]);
    const removed = state(
      [
        {
          id: "chat-a",
          title: cardA.title,
          revision: 2,
          canUndo: true,
          removed: true,
          last: { operation: "remove-a", kind: "remove", status: "removed" },
        },
        initial.cards![1]!,
      ],
      2,
    );
    const staleGate = Promise.withResolvers<void>();
    const attempts = new Map<string, number>();
    let server = initial;
    let reads = 0;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") {
        reads += 1;
        if (reads === 2) {
          await staleGate.promise;
          return { value: structuredClone(initial) };
        }
        return { value: structuredClone(server) };
      }
      if (path === "remove") return { value: structuredClone(removed) };
      throw new Error(`unexpected route ${path}`);
    });
    installModuleResponse((url) => {
      const digest = url.includes("digest-a") ? "digest-a" : "digest-b";
      attempts.set(digest, (attempts.get(digest) ?? 0) + 1);
    });

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
    retryChatCard();
    await waitFor(() => expect(reads).toBe(2));
    server = removed;

    await removeChatCard("chat-a");
    staleGate.resolve();

    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("removed"));
    expect(attempts.get("digest-a")).toBe(1);
    expect(reads).toBe(3);
  });
});

describe("removed Home card rows", () => {
  it("keeps another removed row after the undone card disappears", async () => {
    const entryA = liveEntry("chat-a", cardA);
    const entryB = liveEntry("chat-b", cardB);
    const removedA: ChatCardEntry = {
      ...entryA,
      card: undefined,
      removed: true,
      revision: 2,
      last: { operation: "remove-a", kind: "remove", status: "removed" },
    };
    const removedB: ChatCardEntry = {
      ...entryB,
      card: undefined,
      removed: true,
      revision: 2,
      last: { operation: "remove-b", kind: "remove", status: "removed" },
    };
    let backend = state([entryA, entryB]);
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      const body = JSON.parse(String(options?.init?.body ?? "{}")) as { id?: string };
      if (path === "remove") {
        backend = state(body.id === "chat-a" ? [removedA, entryB] : [removedA, removedB], 2);
        return { value: structuredClone(backend) };
      }
      if (path === "undo") {
        backend = state([removedB], 3);
        return { value: structuredClone(backend) };
      }
      throw new Error(`unexpected route ${path}`);
    });
    installModuleResponse();

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await removeChatCard("chat-a");
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("removed"));
    await removeChatCard("chat-b");
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("removed"));
    await undoChatCard("chat-a");

    await waitFor(() => expect(snapshot().cards).toHaveLength(1));
    expect(cardSnapshot("chat-b")?.phase).toBe("removed");
    expect(cardSnapshot("chat-b")?.canUndo).toBe(true);
  });
});

describe("missing Home card identities", () => {
  it("does not fall back to another card when the requested id is missing", async () => {
    const calls: string[] = [];
    let backend = state([liveEntry("chat-a", cardA), liveEntry("chat-b", cardB)]);
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      calls.push(path);
      return { value: structuredClone(backend) };
    });
    installModuleResponse();

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    backend = state(
      [
        liveEntry("chat-a", cardA, 2),
        {
          id: "chat-b",
          title: "Card B",
          revision: 2,
          canUndo: true,
          removed: true,
          last: { operation: "remove-b", kind: "remove", status: "removed" },
        },
        {
          id: "chat-c",
          title: "Card C",
          revision: 1,
          canUndo: false,
          pending: {
            operation: "op-c",
            kind: "apply",
            target: { id: "chat-c", draft: 1, title: "Card C", digest: "digest-c" },
            claimed: false,
            needsApproval: true,
          },
        },
      ],
      2,
    );
    retryChatCard();
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("removed"));
    await waitFor(() => expect(cardSnapshot("chat-c")?.phase).toBe("approval"));

    await undoChatCard();
    await undoChatCard("");
    await removeChatCard();
    await removeChatCard("");
    await allowChatCard();
    await allowChatCard("");
    dismissRemovedCard();
    expect(cardSnapshot("chat-b")?.phase).toBe("removed");
    dismissRemovedCard("");

    expect(calls).toEqual([]);
    expect(cardSnapshot("chat-b")?.phase).toBe("removed");
  });
});

describe("remove retry identity", () => {
  it("uses the card entry id when retrying a lost remove reply", async () => {
    const entryId = "slot-a";
    const initial = state([
      { id: entryId, revision: 1, card: { ...cardA, id: "version-a" }, canUndo: true },
      liveEntry("slot-b", cardB),
    ]);
    const removed = state(
      [
        {
          id: entryId,
          revision: 2,
          canUndo: true,
          removed: true,
          last: { operation: "remove-a", kind: "remove", status: "removed" },
        },
        initial.cards![1]!,
      ],
      2,
    );
    let removes = 0;
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace(CHAT_CARD_API_PREFIX, "").split("?")[0];
      if (path === "state") return { value: structuredClone(initial) };
      if (path === "remove") {
        removes += 1;
        const body = JSON.parse(String(options?.init?.body ?? "{}")) as { id: string };
        expect(body.id).toBe(entryId);
        if (removes === 1) throw new Error("remove reply was lost");
        return { value: structuredClone(removed) };
      }
      throw new Error(`unexpected route ${path}`);
    });
    installModuleResponse();

    start();
    await waitFor(() => expect(cardSnapshot(entryId)?.phase).toBe("live"));
    await removeChatCard(entryId);

    expect(removes).toBe(2);
    expect(cardSnapshot(entryId)?.phase).toBe("removed");
  });
});
