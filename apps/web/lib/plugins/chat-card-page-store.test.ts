import * as React from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import {
  setChatCardConnected,
  setChatCardPage,
  allowChatCard,
  startChatCard,
  stopChatCard,
  useChatCard,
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

const backend = vi.hoisted(() => ({
  state: null as ChatCardState | null,
  calls: [] as Array<{ path: string; body: Record<string, unknown> }>,
  moduleFetches: 0,
  forbidden: false,
  pageGate: null as Promise<void> | null,
  stateGate: null as Promise<void> | null,
  approvalGate: null as Promise<void> | null,
  stateCalls: 0,
}));

const card = { id: "chat-a", draft: 1, title: "Task board", digest: "digest-a", data: "tasks" };

function bodyOf(options?: { init?: RequestInit }): Record<string, unknown> {
  const body = options?.init?.body;
  return typeof body === "string" ? (JSON.parse(body) as Record<string, unknown>) : {};
}

function setupBackend() {
  vi.mocked(fetchJson).mockImplementation(async (url, options) => {
    const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
    if (path === "state") {
      backend.stateCalls += 1;
      const value = structuredClone(backend.state);
      if (backend.stateGate) await backend.stateGate;
      return { value };
    }
    const body = bodyOf(options);
    backend.calls.push({ path, body });
    if (path === "page") {
      if (backend.forbidden) throw new ApiError("denied", 403, { code: "denied" });
      if (backend.pageGate) await backend.pageGate;
      const requestedPage = body.page === true;
      backend.state = {
        ...backend.state!,
        revision: backend.state!.revision + 1,
        cards: backend.state!.cards!.map((entry) =>
          entry.id === body.id
            ? { ...entry, revision: entry.revision + 1, page: requestedPage }
            : entry,
        ),
      };
      return { value: structuredClone(backend.state) };
    }
    if (path === "allow") {
      if (backend.approvalGate) await backend.approvalGate;
      return { value: structuredClone(backend.state) };
    }
    throw new Error(`unexpected chat card request: ${path}`);
  });
  vi.mocked(fetchResponse).mockImplementation(async () => {
    backend.moduleFetches += 1;
    return new Response("export {}", {
      status: 200,
      headers: { "content-type": "text/javascript" },
    });
  });
  vi.mocked(loadReviewedPlugin).mockImplementation(async (plugin, _factory, review) => {
    const Component = () => React.createElement("div", null, plugin.name);
    await review.preview?.([{ path: `/plugins/${plugin.id}`, Component }]);
    await review.confirm();
  });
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

let hook: { result: { current: ReturnType<typeof useChatCard> }; unmount: () => void };
let pageHistory: Array<boolean | undefined> = [];

beforeEach(() => {
  stopChatCard();
  pageHistory = [];
  hook = renderHook(() => {
    const snapshot = useChatCard();
    React.useEffect(() => {
      pageHistory.push(snapshot.cards?.[0]?.page);
    }, [snapshot]);
    return snapshot;
  });
  backend.state = {
    revision: 1,
    canUndo: false,
    cards: [{ id: card.id, title: card.title, revision: 1, card, canUndo: false, page: false }],
  };
  backend.calls = [];
  backend.moduleFetches = 0;
  backend.forbidden = false;
  backend.pageGate = null;
  backend.stateGate = null;
  backend.approvalGate = null;
  backend.stateCalls = 0;
  vi.clearAllMocks();
  vi.stubGlobal(
    "URL",
    Object.assign(URL.bind(null), {
      createObjectURL: vi.fn(() => "blob:card"),
      revokeObjectURL: vi.fn(),
    }),
  );
  setupBackend();
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

describe("setChatCardPage", () => {
  it("changes one card page without loading its module again", async () => {
    start();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.phase).toBe("live"));
    const loadedComponent = hook.result.current.cards?.[0]?.component;
    expect(backend.moduleFetches).toBe(1);

    let accepted: boolean | undefined;
    await act(async () => {
      accepted = await setChatCardPage("chat-a", true);
    });
    expect(accepted).toBe(true);
    await waitFor(() => expect(hook.result.current.cards?.[0]?.page).toBe(true));
    expect(backend.calls.at(-1)).toEqual({
      path: "page",
      body: expect.objectContaining({ id: "chat-a", revision: 1, page: true }),
    });
    expect(hook.result.current.cards?.[0]?.component).toBe(loadedComponent);
    expect(backend.moduleFetches).toBe(1);

    await act(async () => setChatCardPage("chat-a", false));
    await waitFor(() => expect(hook.result.current.cards?.[0]?.pageRemoved).toBe(true));
  });

  it("marks access refused and clears the page snapshot after a forbidden request", async () => {
    start();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.phase).toBe("live"));
    backend.forbidden = true;

    let accepted: boolean | undefined;
    await act(async () => {
      accepted = await setChatCardPage("chat-a", true);
    });

    expect(accepted).toBe(false);
    expect(hook.result.current.accessRefused).toBe(true);
    expect(hook.result.current.cards).toEqual([]);
  });

  it("allows a pending card to get a page and ignores a repeated request while busy", async () => {
    let releasePage!: () => void;
    backend.pageGate = new Promise<void>((resolve) => {
      releasePage = resolve;
    });
    backend.state = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: card.id,
          title: card.title,
          revision: 1,
          canUndo: false,
          page: false,
          pending: {
            operation: "pending-a",
            kind: "apply",
            target: card,
            claimed: false,
            needsApproval: true,
          },
        },
      ],
    };
    start();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.phase).toBe("approval"));

    let firstRequest: Promise<boolean>;
    act(() => {
      firstRequest = setChatCardPage("chat-a", true);
    });
    await waitFor(() =>
      expect(backend.calls.filter((call) => call.path === "page")).toHaveLength(1),
    );
    await act(async () => setChatCardPage("chat-a", false));
    expect(backend.calls.filter((call) => call.path === "page")).toHaveLength(1);
    releasePage();
    await act(async () => firstRequest!);
    await waitFor(() => expect(hook.result.current.cards?.[0]?.page).toBe(true));
  });
});

describe("page mutation race handling", () => {
  it("keeps the page mutation reply when an older state read completes later", async () => {
    start();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.phase).toBe("live"));

    let releaseState!: () => void;
    backend.stateGate = new Promise<void>((resolve) => {
      releaseState = resolve;
    });
    const stateCalls = backend.stateCalls;
    act(() => {
      setChatCardConnected(false);
      setChatCardConnected(true);
    });
    await waitFor(() => expect(backend.stateCalls).toBe(stateCalls + 1));

    await act(async () => setChatCardPage("chat-a", true));
    await waitFor(() => expect(hook.result.current.cards?.[0]?.page).toBe(true));
    const historyStart = pageHistory.length;
    backend.stateGate = null;
    releaseState();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.page).toBe(true));
    expect(pageHistory.slice(historyStart)).not.toContain(false);
  });

  it("does not start a page mutation while an approval is being answered", async () => {
    let releaseApproval!: () => void;
    backend.approvalGate = new Promise<void>((resolve) => {
      releaseApproval = resolve;
    });
    backend.state = {
      revision: 1,
      canUndo: false,
      cards: [
        {
          id: card.id,
          title: card.title,
          revision: 1,
          canUndo: false,
          page: false,
          pending: {
            operation: "pending-a",
            kind: "apply",
            target: card,
            claimed: false,
            needsApproval: true,
          },
        },
      ],
    };
    start();
    await waitFor(() => expect(hook.result.current.cards?.[0]?.phase).toBe("approval"));

    let approvalRequest: Promise<void>;
    act(() => {
      approvalRequest = allowChatCard("chat-a");
    });
    await waitFor(() => expect(backend.calls.some((call) => call.path === "allow")).toBe(true));
    await act(async () => setChatCardPage("chat-a", true));
    expect(backend.calls.some((call) => call.path === "page")).toBe(false);

    releaseApproval();
    await act(async () => approvalRequest!);
  });
});
