import * as React from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import {
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  retryChatCard,
  removeChatCard,
  declineChatCard,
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

const cardA = { id: "chat-a", draft: 1, title: "Card A", digest: "digest-a" };
const cardB = { id: "chat-b", draft: 1, title: "Card B", digest: "digest-b" };
const MODULE_SOURCE = "export {}";
const MODULE_HEADERS = { "content-type": "text/javascript" };

function liveEntries(): ChatCardState {
  return {
    revision: 1,
    canUndo: false,
    cards: [
      { id: "chat-a", title: "Card A", revision: 1, card: cardA, canUndo: false },
      { id: "chat-b", title: "Card B", revision: 1, card: cardB, canUndo: false },
    ],
  };
}

function mockLoader() {
  vi.mocked(loadReviewedPlugin).mockImplementation(async (plugin, _factory, review) => {
    const Component = () => React.createElement("div", null, plugin.id);
    const typed = review as {
      preview?: (routes: Array<{ path: string; Component: typeof Component }>) => Promise<void>;
      confirm: () => Promise<void>;
    };
    await typed.preview?.([{ path: `/plugins/${plugin.id}`, Component }]);
    await typed.confirm();
  });
}

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };
function snapshot(): ChatCardSnapshot {
  return hook.result.current;
}
function cardSnapshot(id: string): ChatCardSnapshot | undefined {
  return snapshot().cards?.find((card) => card.card?.id === id || card.id === id);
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
  mockLoader();
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

const trialCard = (id: string, title: string, digest: string) => ({
  id,
  draft: 1,
  title,
  digest,
});

function installTrialBackend(gate: PromiseWithResolvers<void>, claims: string[]): void {
  const pending = (op: string, target: typeof cardA) => ({
    operation: op,
    kind: "apply" as const,
    target,
    claimed: false,
  });
  const targetA = trialCard("chat-a", "Card A", "digest-a");
  const targetB = trialCard("chat-b", "Card B", "digest-b");
  const backend: ChatCardState = {
    revision: 0,
    canUndo: false,
    cards: [
      {
        id: "chat-a",
        title: "Card A",
        revision: 0,
        canUndo: false,
        pending: pending("op-a", targetA),
      },
      {
        id: "chat-b",
        title: "Card B",
        revision: 0,
        canUndo: false,
        pending: pending("op-b", targetB),
      },
    ],
  };
  vi.mocked(fetchJson).mockImplementation(async (url, options) => {
    const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
    if (path === "state") return { value: structuredClone(backend) };
    const body = JSON.parse(String(options?.init?.body ?? "{}")) as Record<string, string>;
    if (path === "claim") {
      claims.push(body.operation);
      const entry = backend.cards!.find((card) => card.pending?.operation === body.operation)!;
      return {
        value: {
          operation: body.operation,
          handle: `handle-${body.operation}`,
          target: entry.pending!.target,
        },
      };
    }
    if (path === "confirm") {
      if (body.operation === "op-a") await gate.promise;
      const entry = backend.cards!.find((card) => card.pending?.operation === body.operation)!;
      const target = entry.pending!.target;
      entry.card = target;
      entry.pending = undefined;
      entry.canUndo = true;
      entry.revision += 1;
      entry.last = { operation: body.operation, kind: "apply", status: "applied" };
      backend.revision += 1;
      return { value: structuredClone(backend) };
    }
    throw new Error(`unexpected ${path}`);
  });
  vi.mocked(fetchResponse).mockImplementation(
    async () =>
      new Response(MODULE_SOURCE, {
        status: 200,
        headers: MODULE_HEADERS,
      }),
  );
}

describe("several Home cards", () => {
  it("loads each card module separately and one failure does not block another", async () => {
    const state = liveEntries();
    state.cards![1]!.canUndo = true;
    vi.mocked(fetchJson).mockResolvedValue({ value: state });
    vi.mocked(fetchResponse).mockImplementation(async (url) => {
      if (String(url).includes("digest-b")) throw new Error("module unavailable");
      return new Response(MODULE_SOURCE, {
        status: 200,
        headers: MODULE_HEADERS,
      });
    });
    start();
    await waitFor(() => expect(snapshot().cards).toHaveLength(2));
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("failed"));
    expect(cardSnapshot("chat-a")?.component).not.toBeNull();
    expect(cardSnapshot("chat-b")?.title).toBe("Card B");
    expect(cardSnapshot("chat-b")?.canUndo).toBe(true);
    expect(cardSnapshot("chat-b")?.failure).toBe("load");
  });

  it("runs one trial at a time and starts the next pending card after it", async () => {
    const gate = Promise.withResolvers<void>();
    const claims: string[] = [];
    installTrialBackend(gate, claims);
    start();
    await waitFor(() => expect(claims).toEqual(["op-a"]));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(claims).toEqual(["op-a"]);
    gate.resolve();
    await waitFor(() => expect(claims).toEqual(["op-a", "op-b"]));
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
  });
});

describe("last-only Home card state", () => {
  it.each(["failed", "expired", "declined"] as const)(
    "does not show a never-live top-level %s result",
    async (status) => {
      vi.mocked(fetchJson).mockResolvedValue({
        value: {
          revision: 1,
          canUndo: false,
          last: { operation: "op-1", kind: "apply", status },
        },
      });
      start();
      await waitFor(() => expect(snapshot().state?.last?.status).toBe(status));
      expect(snapshot().phase).toBe("empty");
      expect(snapshot().cards).toEqual([]);
      expect(fetchResponse).not.toHaveBeenCalled();
    },
  );

  it("prefers an empty cards array over a top-level last result", async () => {
    vi.mocked(fetchJson).mockResolvedValue({
      value: {
        revision: 1,
        canUndo: false,
        cards: [],
        last: { operation: "op-1", kind: "apply", status: "failed" },
      },
    });
    start();
    await waitFor(() => expect(snapshot().state?.last?.status).toBe("failed"));
    expect(snapshot().phase).toBe("empty");
    expect(snapshot().cards).toEqual([]);
  });
});

describe("several Home card reloads", () => {
  it("reloads other cards and restores the old card after declining a pending update", async () => {
    const oldA = { ...cardA, draft: 1, title: "Old A", digest: "old-a" };
    const backend: ChatCardState = {
      revision: 3,
      canUndo: false,
      cards: [
        {
          id: "chat-a",
          title: "Updated A",
          revision: 2,
          card: oldA,
          canUndo: true,
          pending: {
            operation: "update-a",
            kind: "apply",
            target: { ...cardA, draft: 2, title: "Updated A", digest: "new-a" },
            claimed: false,
            needsApproval: true,
          },
        },
        {
          id: "chat-b",
          title: cardB.title,
          revision: 1,
          card: cardB,
          canUndo: false,
        },
      ],
    };
    const fetchedModules: string[] = [];
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      if (path === "decline") {
        const body = JSON.parse(String(options?.init?.body ?? "{}")) as { operation: string };
        const entry = backend.cards!.find(
          (candidate) => candidate.pending?.operation === body.operation,
        )!;
        entry.pending = undefined;
        entry.revision += 1;
        entry.last = { operation: body.operation, kind: "apply", status: "declined" };
        return { value: structuredClone(backend) };
      }
      throw new Error(`unexpected ${path}`);
    });
    vi.mocked(fetchResponse).mockImplementation(async (url) => {
      fetchedModules.push(String(url));
      return new Response(MODULE_SOURCE, {
        status: 200,
        headers: MODULE_HEADERS,
      });
    });

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("approval"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
    expect(fetchedModules.some((url) => url.includes("old-a"))).toBe(false);
    await declineChatCard("chat-a");

    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    expect(cardSnapshot("chat-a")?.title).toBe("Old A");
    expect(cardSnapshot("chat-a")?.component).not.toBeNull();
    expect(cardSnapshot("chat-b")?.phase).toBe("live");
    expect(fetchedModules.some((url) => url.includes("old-a"))).toBe(true);
  });
});

describe("several Home card retries", () => {
  it("retries only the selected failed card module", async () => {
    const state = liveEntries();
    const attempts = new Map<string, number>();
    vi.mocked(fetchJson).mockResolvedValue({ value: state });
    vi.mocked(fetchResponse).mockImplementation(async (url) => {
      const digest = String(url).includes("digest-a") ? "digest-a" : "digest-b";
      const count = (attempts.get(digest) ?? 0) + 1;
      attempts.set(digest, count);
      if (count === 1) throw new Error(`${digest} unavailable`);
      return new Response(MODULE_SOURCE, {
        status: 200,
        headers: MODULE_HEADERS,
      });
    });

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("failed"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("failed"));
    retryChatCard("chat-a");

    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    expect(cardSnapshot("chat-b")?.phase).toBe("failed");
    expect(attempts).toEqual(
      new Map([
        ["digest-a", 2],
        ["digest-b", 1],
      ]),
    );
  });
});

describe("several Home card loaded retries", () => {
  it("reloads only the selected loaded card module", async () => {
    const state = liveEntries();
    const attempts = new Map<string, number>();
    vi.mocked(fetchJson).mockResolvedValue({ value: state });
    vi.mocked(fetchResponse).mockImplementation(async (url) => {
      const digest = String(url).includes("digest-a") ? "digest-a" : "digest-b";
      attempts.set(digest, (attempts.get(digest) ?? 0) + 1);
      return new Response(MODULE_SOURCE, {
        status: 200,
        headers: MODULE_HEADERS,
      });
    });

    start();
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("live"));
    retryChatCard("chat-a");

    await waitFor(() => expect(attempts.get("digest-a")).toBe(2));
    expect(attempts.get("digest-b")).toBe(1);
    expect(cardSnapshot("chat-a")?.phase).toBe("live");
    expect(cardSnapshot("chat-b")?.phase).toBe("live");
  });
});

describe("several Home card mutations", () => {
  it("removes only the selected card and leaves the others live", async () => {
    const backend = liveEntries();
    const calls: Array<{ path: string; id?: string }> = [];
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "state") return { value: structuredClone(backend) };
      const body = JSON.parse(String(options?.init?.body ?? "{}")) as Record<string, string>;
      calls.push({ path, id: body.id });
      if (path === "remove") {
        const entry = backend.cards!.find((card) => card.id === body.id)!;
        entry.revision += 1;
        entry.canUndo = true;
        entry.card = undefined;
        entry.removed = true;
        entry.title = "Card B";
        entry.last = { operation: "remove-b", kind: "remove", status: "removed" };
        return { value: structuredClone(backend) };
      }
      throw new Error(`unexpected ${path}`);
    });
    vi.mocked(fetchResponse).mockImplementation(
      async () =>
        new Response(MODULE_SOURCE, {
          status: 200,
          headers: MODULE_HEADERS,
        }),
    );
    start();
    await waitFor(() => expect(snapshot().cards).toHaveLength(2));
    await waitFor(() => expect(cardSnapshot("chat-a")?.phase).toBe("live"));
    await removeChatCard("chat-b");
    await waitFor(() => expect(cardSnapshot("chat-b")?.phase).toBe("removed"));
    expect(calls).toContainEqual({ path: "remove", id: "chat-b" });
    expect(cardSnapshot("chat-a")?.phase).toBe("live");
    expect(cardSnapshot("chat-b")?.canUndo).toBe(true);
  });
});
