import * as React from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import {
  dismissRemovedCard,
  removeChatCard,
  retryChatCard,
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  undoChatCard,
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

const TARGET = { id: "chat-0123456789abcdef", draft: 2, title: "My agent", digest: "digest-1" };
type CardCall = { path: string; body?: Record<string, unknown> };
type Backend = {
  state: ChatCardState;
  previous?: ChatCardState["card"];
  calls: CardCall[];
  reads: number;
  removeRefuse: boolean;
};

function makeBackend(initial: ChatCardState): Backend {
  return { state: structuredClone(initial), calls: [], reads: 0, removeRefuse: false };
}

function postBody(options?: { init?: RequestInit }): Record<string, unknown> {
  const raw = options?.init?.body;
  return typeof raw === "string" ? (JSON.parse(raw) as Record<string, unknown>) : {};
}

function claimResult(backend: Backend) {
  const pending = backend.state.pending!;
  backend.state.pending = { ...pending, claimed: true };
  return { operation: pending.operation, handle: "handle-1", target: pending.target };
}

function confirmResult(backend: Backend): ChatCardState {
  const pending = backend.state.pending!;
  backend.state = {
    revision: backend.state.revision + 1,
    card: pending.target,
    canUndo: pending.kind === "apply",
    last: {
      operation: pending.operation,
      kind: pending.kind,
      status: pending.kind === "apply" ? "applied" : "restored",
    },
  };
  return backend.state;
}

function undoResult(backend: Backend): ChatCardState {
  if (!backend.state.card && backend.state.canUndo && backend.previous) {
    backend.state = {
      revision: backend.state.revision,
      canUndo: true,
      pending: {
        operation: "undo-op",
        kind: "rollback",
        target: backend.previous,
        claimed: false,
      },
    };
    return backend.state;
  }
  backend.state = {
    revision: backend.state.revision + 1,
    canUndo: false,
    last: { operation: "undo-op", kind: "rollback", status: "removed" },
  };
  return backend.state;
}

function removeResult(backend: Backend, body: Record<string, unknown>): ChatCardState {
  if (typeof body.id !== "string") throw new ApiError("bad", 400, { code: "bad" });
  if (backend.state.card) backend.previous = backend.state.card;
  const revision = backend.state.revision + 1;
  const last = { operation: "remove-op", kind: "remove" as const, status: "removed" as const };
  backend.state = {
    revision,
    canUndo: Boolean(backend.previous),
    last,
    cards: [
      {
        id: body.id,
        title: backend.previous?.title,
        revision,
        canUndo: Boolean(backend.previous),
        removed: true,
        last,
      },
    ],
  };
  return backend.state;
}

function routeCall(backend: Backend, path: string, body: Record<string, unknown>): unknown {
  if (path === "claim") return claimResult(backend);
  if (path === "confirm") return confirmResult(backend);
  if (path === "fail") {
    const pending = backend.state.pending!;
    backend.state.pending = undefined;
    backend.state.last = {
      operation: pending.operation,
      kind: pending.kind,
      status: "failed",
      reason: String(body.reason),
    };
    return backend.state;
  }
  if (path === "undo") return undoResult(backend);
  if (path === "remove") {
    if (backend.removeRefuse) throw new ApiError("unavailable", 503, { code: "unavailable" });
    return removeResult(backend, body);
  }
  throw new Error(`unexpected card call ${path}`);
}

function installBackend(backend: Backend): void {
  vi.mocked(fetchJson).mockImplementation(async (url, options) => {
    const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
    if (path === "state") {
      backend.reads += 1;
      return { value: structuredClone(backend.state) };
    }
    const body = postBody(options);
    backend.calls.push({ path, body });
    return { value: structuredClone(routeCall(backend, path, body)) };
  });
  vi.mocked(fetchResponse).mockImplementation(async (url) => {
    const path = String(url).split("?")[0];
    if (path.includes("/module/") || path.endsWith("/entry")) {
      return new Response("export {}", {
        status: 200,
        headers: { "content-type": "text/javascript" },
      });
    }
    throw new Error(`unexpected card fetch ${path}`);
  });
}

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };
function snapshot(): ChatCardSnapshot {
  return hook.result.current;
}

function start(workspaceId = "ws-1") {
  const cleanup = startChatCard({
    workspaceId,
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
  vi.mocked(loadReviewedPlugin).mockImplementation(async (plugin, _factory, review) => {
    const Component = () => React.createElement("div", null, "live");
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

describe("card removal controller", () => {
  it("removes through the route, shows the removed row and restores with Undo", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    start();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    await removeChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    expect(snapshot().removing).toBe(false);
    expect(snapshot().canUndo).toBe(true);
    expect(backend.calls.find((call) => call.path === "remove")?.body).toMatchObject({
      workspaceId: "ws-1",
      id: TARGET.id,
      revision: 1,
    });
    await undoChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    expect(snapshot().card?.digest).toBe(TARGET.digest);
    expect(snapshot().canUndo).toBe(false);
    expect(backend.calls.some((call) => call.path === "undo")).toBe(true);
  });

  it("removes a pending first card by its pending target id", async () => {
    const backend = makeBackend({
      revision: 0,
      canUndo: false,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: true },
    });
    installBackend(backend);
    start();
    await waitFor(() => expect(snapshot().phase).toBe("applying"));
    await removeChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    expect(backend.calls.find((call) => call.path === "remove")?.body).toMatchObject({
      id: TARGET.id,
      revision: 0,
    });
    expect(snapshot().state?.last?.kind).toBe("remove");
    expect(snapshot().canUndo).toBe(false);
  });

  it("dismisses the removed row without changing the card state", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    start();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    await removeChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    dismissRemovedCard();
    await waitFor(() => expect(snapshot().phase).toBe("empty"));
    expect(snapshot().state?.last?.status).toBe("removed");
  });

  it("does not show a removed row after a reload", async () => {
    const backend = makeBackend({
      revision: 2,
      canUndo: true,
      last: { operation: "remote-remove", kind: "remove", status: "removed" },
    });
    installBackend(backend);
    start();
    await waitFor(() => expect(backend.reads).toBeGreaterThan(0));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(snapshot().phase).toBe("empty");
  });

  it("shows the removed row when another tab removes a live card", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    start();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    backend.state = {
      revision: 2,
      canUndo: true,
      cards: [
        {
          id: TARGET.id,
          revision: 2,
          canUndo: true,
          removed: true,
          last: { operation: "remote-remove", kind: "remove", status: "removed" },
        },
      ],
    };
    retryChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    expect(snapshot().canUndo).toBe(true);
  });
});

describe("first-version card undo", () => {
  it("shows the removed row when undoing a first-version card returns a reversible removal", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    const baseImpl = vi.mocked(fetchJson).getMockImplementation()!;
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
      if (path === "undo" && backend.state.card) {
        backend.calls.push({ path, body: postBody(options) });
        backend.state = {
          revision: 2,
          canUndo: true,
          cards: [
            {
              id: TARGET.id,
              revision: 2,
              canUndo: true,
              removed: true,
              last: { operation: "undo-remove-1", kind: "remove", status: "removed" },
            },
          ],
        };
        return { value: structuredClone(backend.state) };
      }
      return baseImpl(url, options);
    });
    start();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    await undoChatCard(TARGET.id);
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    expect(snapshot().canUndo).toBe(true);
  });
});
