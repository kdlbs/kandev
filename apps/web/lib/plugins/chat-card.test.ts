import * as React from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ComponentType } from "react";
import type { StoreApi } from "zustand";
import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { ReviewedPluginLoadError, loadReviewedPlugin, unloadPlugin } from "./host";
import {
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  retryChatCard,
  useChatCard,
  undoChatCard,
  allowChatCard,
  declineChatCard,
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

const CARD_ID = "chat-0123456789abcdef";
const TARGET = { id: CARD_ID, draft: 2, title: "My agent", digest: "digest-1" };

type CardCall = { path: string; body?: Record<string, unknown> };
type Review = {
  preview?: (routes: readonly { path: string; Component: ComponentType }[]) => Promise<void> | void;
  confirm: () => Promise<void>;
};

type Backend = {
  state: ChatCardState;
  calls: CardCall[];
  entries: number;
  moduleFetches: number;
  stateReads: number;
  claimConflict: boolean;
  claimRefuse: ChatCardState | null;
  confirmRefuse: ChatCardState | null;
  moduleError: Error | null;
};

function makeBackend(initial: ChatCardState): Backend {
  return {
    state: structuredClone(initial),
    calls: [],
    entries: 0,
    moduleFetches: 0,
    stateReads: 0,
    claimConflict: false,
    claimRefuse: null,
    confirmRefuse: null,
    moduleError: null,
  };
}

function postBody(options?: { init?: RequestInit }): Record<string, unknown> {
  const raw = options?.init?.body;
  return typeof raw === "string" ? (JSON.parse(raw) as Record<string, unknown>) : {};
}

function installBackend(backend: Backend): void {
  vi.mocked(fetchJson).mockImplementation(async (url, options) => {
    const path = String(url).replace("/api/plugins/chat-card/v1/", "").split("?")[0];
    if (path === "state") {
      backend.stateReads += 1;
      return { value: structuredClone(backend.state) };
    }
    const body = postBody(options);
    backend.calls.push({ path, body });
    if (path === "claim") {
      if (backend.claimRefuse) {
        backend.state = structuredClone(backend.claimRefuse);
        throw new ApiError("denied", 403, { code: "denied" });
      }
      if (backend.claimConflict) throw new ApiError("conflict", 409, { code: "conflict" });
      const pending = backend.state.pending!;
      backend.state.pending = { ...pending, claimed: true };
      return {
        value: { operation: pending.operation, handle: "handle-1", target: pending.target },
      };
    }
    if (path === "confirm") {
      if (backend.confirmRefuse) {
        backend.state = structuredClone(backend.confirmRefuse);
        throw new ApiError("denied", 403, { code: "denied" });
      }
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
      return { value: structuredClone(backend.state) };
    }
    if (path === "fail") {
      const pending = backend.state.pending!;
      backend.state.pending = undefined;
      backend.state.last = {
        operation: pending.operation,
        kind: pending.kind,
        status: "failed",
        reason: String(body.reason),
      };
      return { value: structuredClone(backend.state) };
    }
    if (path === "undo") {
      backend.state = {
        revision: backend.state.revision + 1,
        canUndo: false,
        last: { operation: "undo-op", kind: "rollback", status: "removed" },
      };
      return { value: structuredClone(backend.state) };
    }
    if (path === "allow") {
      const pending = backend.state.pending!;
      backend.state.pending = {
        operation: pending.operation,
        kind: pending.kind,
        target: pending.target,
        claimed: pending.claimed,
      };
      return { value: structuredClone(backend.state) };
    }
    if (path === "decline") {
      const pending = backend.state.pending!;
      backend.state = {
        revision: backend.state.revision,
        card: backend.state.card,
        canUndo: backend.state.canUndo,
        last: { operation: pending.operation, kind: pending.kind, status: "declined" },
      };
      return { value: structuredClone(backend.state) };
    }
    throw new Error(`unexpected card call ${path}`);
  });
  vi.mocked(fetchResponse).mockImplementation(async (url) => {
    const path = String(url).split("?")[0];
    if (path.endsWith("/entry")) {
      backend.entries += 1;
      return new Response("export {}", {
        status: 200,
        headers: { "content-type": "text/javascript" },
      });
    }
    if (path.includes("/module/")) {
      backend.moduleFetches += 1;
      if (backend.moduleError) throw backend.moduleError;
      return new Response("export {}", {
        status: 200,
        headers: { "content-type": "text/javascript" },
      });
    }
    throw new Error(`unexpected card fetch ${path}`);
  });
}

function mockLoader(options: {
  order?: string[];
  component?: () => React.ReactElement;
  fail?: unknown;
  previewFail?: boolean;
}): void {
  vi.mocked(loadReviewedPlugin).mockImplementation(async (plugin, _factory, review) => {
    const typed = review as Review;
    options.order?.push("registration");
    if (options.fail) throw options.fail;
    const Component: ComponentType =
      options.component ??
      (() => {
        options.order?.push("render");
        return React.createElement("div", { "data-testid": "card-body" }, "live");
      });
    if (options.previewFail) {
      try {
        await typed.preview?.([{ path: `/plugins/${plugin.id}`, Component }]);
      } catch (error) {
        throw new ReviewedPluginLoadError("render", error);
      }
      return;
    }
    await typed.preview?.([{ path: `/plugins/${plugin.id}`, Component }]);
    options.order?.push("confirmed");
    await typed.confirm();
  });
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

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };
function snapshot(): ChatCardSnapshot {
  return hook.result.current;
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
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

describe("private trial", () => {
  it("registers, renders the candidate once offscreen, then confirms", async () => {
    const backend = makeBackend({
      revision: 0,
      canUndo: false,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    });
    installBackend(backend);
    const order: string[] = [];
    mockLoader({ order });
    const originalPush = backend.calls.push.bind(backend.calls);
    backend.calls.push = (call: CardCall) => {
      order.push(`call:${call.path}`);
      return originalPush(call);
    };
    start();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    expect(order).toEqual(["call:claim", "registration", "render", "confirmed", "call:confirm"]);
    expect(backend.entries).toBe(1);
    expect(backend.calls.find((call) => call.path === "confirm")?.body).toMatchObject({
      workspaceId: "ws-1",
      operation: "op-1",
      handle: "handle-1",
    });
    expect(document.querySelector("[data-chat-card-preview]")).toBeNull();
    expect(snapshot().card?.title).toBe("My agent");
    expect(snapshot().component).not.toBeNull();
    expect(snapshot().canUndo).toBe(true);
  });
});

describe("private trial failures", () => {
  it("reports a load failure and keeps the previous card loaded", async () => {
    const previous = { id: CARD_ID, draft: 1, title: "Old card", digest: "old-digest" };
    const backend = makeBackend({
      revision: 2,
      card: previous,
      canUndo: true,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    });
    installBackend(backend);
    mockLoader({ fail: new ReviewedPluginLoadError("load", new Error("import failed")) });
    start();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "fail")).toBe(true));
    expect(backend.calls.find((call) => call.path === "fail")?.body?.reason).toBe("load");
    expect(backend.calls.some((call) => call.path === "confirm")).toBe(false);
    expect(backend.state.last?.status).toBe("failed");
    expect(snapshot().phase).toBe("failed");
    expect(snapshot().failure).toBe("load");
    expect(snapshot().title).toBe("Old card");
    expect(snapshot().canUndo).toBe(true);
  });
  it("reports a start failure", async () => {
    const backend = makeBackend({
      revision: 0,
      canUndo: false,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    });
    installBackend(backend);
    mockLoader({ fail: new ReviewedPluginLoadError("start", new Error("initialize failed")) });
    start();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "fail")).toBe(true));
    expect(backend.calls.find((call) => call.path === "fail")?.body?.reason).toBe("start");
    expect(backend.calls.some((call) => call.path === "confirm")).toBe(false);
    expect(snapshot().phase).toBe("failed");
    expect(snapshot().failure).toBe("start");
  });
  it("reports a render failure without confirming", async () => {
    const backend = makeBackend({
      revision: 0,
      canUndo: false,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    });
    installBackend(backend);
    mockLoader({
      previewFail: true,
      component: () => {
        throw new Error("render exploded");
      },
    });
    start();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "fail")).toBe(true));
    expect(backend.calls.find((call) => call.path === "fail")?.body?.reason).toBe("render");
    expect(backend.calls.some((call) => call.path === "confirm")).toBe(false);
    expect(snapshot().phase).toBe("failed");
    expect(snapshot().failure).toBe("render");
  });
});

describe("private trial races", () => {
  it("shows applying when another tab wins the 409 claim race", async () => {
    const backend = makeBackend({
      revision: 0,
      canUndo: false,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    });
    installBackend(backend);
    mockLoader({});
    const originalFetch = vi.mocked(fetchJson).getMockImplementation()!;
    backend.claimConflict = true;
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      if (String(url).includes("/claim")) {
        backend.calls.push({ path: "claim", body: postBody(options) });
        backend.state.pending = { ...backend.state.pending!, claimed: true };
        throw new ApiError("conflict", 409, { code: "conflict" });
      }
      return originalFetch(url, options);
    });
    start();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "claim")).toBe(true));
    await waitFor(() => expect(backend.state.pending?.claimed).toBe(true));
    expect(backend.calls.filter((call) => call.path === "claim")).toHaveLength(1);
    expect(backend.entries).toBe(0);
    expect(backend.calls.some((call) => call.path === "confirm")).toBe(false);
    expect(snapshot().phase).toBe("applying");
  });
  it("ignores a stale state reply after a workspace switch", async () => {
    const release = Promise.withResolvers<void>();
    const backend = makeBackend({
      revision: 1,
      card: TARGET,
      canUndo: true,
    });
    backend.state.card = TARGET;
    const ws1State = {
      value: {
        revision: 3,
        card: TARGET,
        canUndo: true,
      } satisfies ChatCardState,
    };
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      const text = String(url);
      if (text.includes("workspace_id=ws-1")) {
        await release.promise;
        return ws1State;
      }
      return { value: { revision: 0, canUndo: false } satisfies ChatCardState };
    });
    vi.mocked(fetchResponse).mockRejectedValue(new Error("no module expected"));
    mockLoader({});
    const cleanup = start("ws-1");
    startChatCard({ workspaceId: "ws-2", store: {} as StoreApi<AppState>, client: null });
    setChatCardConnected(true);
    release.resolve();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(snapshot().workspaceId).toBe("ws-2");
    expect(snapshot().phase).toBe("empty");
    expect(vi.mocked(loadReviewedPlugin)).not.toHaveBeenCalled();
    cleanup();
  });
});

describe("controller state", () => {
  it("loads the live module and shows a failed state with title on load failure", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    backend.moduleError = new Error("offline");
    mockLoader({});
    start();
    await waitFor(() => expect(snapshot().phase).toBe("failed"));
    expect(snapshot().title).toBe("My agent");
    expect(snapshot().canUndo).toBe(true);
    expect(snapshot().failure).toBe("load");
  });

  it("unloads the module and returns to normal Home with composer focus after undo of the first card", async () => {
    const backend = makeBackend({ revision: 1, card: TARGET, canUndo: true });
    installBackend(backend);
    mockLoader({});
    const composer = document.createElement("div");
    composer.dataset.testid = "workspace-home-composer";
    const input = document.createElement("textarea");
    composer.appendChild(input);
    document.body.appendChild(composer);
    try {
      start();
      await waitFor(() => expect(snapshot().phase).toBe("live"));
      await undoChatCard();
      await waitFor(() => expect(snapshot().phase).toBe("empty"));
      expect(snapshot().card).toBeNull();
      expect(snapshot().state?.last?.status).toBe("removed");
      expect(snapshot().canUndo).toBe(false);
      expect(document.activeElement).toBe(input);
      expect(vi.mocked(unloadPlugin)).toHaveBeenCalled();
    } finally {
      composer.remove();
    }
  });

  it("shows the removed state when another tab or the agent removed the card", async () => {
    const backend = makeBackend({
      revision: 2,
      canUndo: false,
      last: { operation: "remote-undo", kind: "rollback", status: "removed" },
    });
    installBackend(backend);
    mockLoader({});
    start();
    await waitFor(() => expect(snapshot().phase).toBe("removed"));
    expect(snapshot().canUndo).toBe(false);
  });
});

const OLD_CARD = { id: CARD_ID, draft: 1, title: "Old card", digest: "old-digest" };

function refusedState() {
  return {
    revision: 2,
    card: OLD_CARD,
    canUndo: true,
    last: {
      operation: "op-1",
      kind: "apply" as const,
      status: "failed" as const,
      reason: "refused",
    },
  } satisfies ChatCardState;
}

async function openOldCard(backend: Backend) {
  backend.state = { revision: 2, card: OLD_CARD, canUndo: true };
  installBackend(backend);
  mockLoader({});
  start();
  await waitFor(() => expect(snapshot().phase).toBe("live"));
  expect(snapshot().title).toBe("Old card");
}

describe("refused trial 403", () => {
  it("keeps the live card when claim is refused and re-reads state", async () => {
    const backend = makeBackend({ revision: 0, canUndo: false });
    await openOldCard(backend);
    backend.claimRefuse = refusedState();
    backend.state = {
      revision: 2,
      card: OLD_CARD,
      canUndo: true,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    };
    retryChatCard();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "claim")).toBe(true));
    await waitFor(() => expect(snapshot().state?.last?.reason).toBe("refused"));
    expect(snapshot().phase).toBe("live");
    expect(snapshot().title).toBe(OLD_CARD.title);
    expect(snapshot().card?.digest).toBe(OLD_CARD.digest);
    expect(vi.mocked(unloadPlugin)).not.toHaveBeenCalled();
    expect(backend.stateReads).toBeGreaterThanOrEqual(3);
  });

  it("keeps the live card when confirm is refused and re-reads state", async () => {
    const backend = makeBackend({ revision: 0, canUndo: false });
    await openOldCard(backend);
    backend.confirmRefuse = refusedState();
    backend.state = {
      revision: 2,
      card: OLD_CARD,
      canUndo: true,
      pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: false },
    };
    retryChatCard();
    await waitFor(() => expect(backend.calls.some((call) => call.path === "confirm")).toBe(true));
    await waitFor(() => expect(snapshot().state?.last?.reason).toBe("refused"));
    expect(backend.calls.some((call) => call.path === "fail")).toBe(false);
    expect(snapshot().phase).toBe("live");
    expect(snapshot().title).toBe("Old card");
    expect(vi.mocked(unloadPlugin)).not.toHaveBeenCalled();
  });
});

describe("card approval", () => {
  const approvalTarget = { ...TARGET, title: "Task board", data: "tasks" };

  function approvalBackend(extra: Partial<ChatCardState> = {}) {
    return makeBackend({
      revision: 0,
      canUndo: false,
      pending: {
        operation: "op-approval",
        kind: "apply",
        target: approvalTarget,
        claimed: false,
        needsApproval: true,
      },
      ...extra,
    });
  }

  it("waits for approval without claiming and titles the pending target", async () => {
    const backend = approvalBackend();
    installBackend(backend);
    mockLoader({});
    start();
    await waitFor(() => expect(snapshot().phase).toBe("approval"));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(snapshot().title).toBe("Task board");
    expect(snapshot().answering).toBe(false);
    expect(snapshot().component).toBeNull();
    expect(backend.calls).toHaveLength(0);
    expect(backend.entries).toBe(0);
  });

  it("posts allow with the operation, shows answering, then claims and goes live", async () => {
    const backend = approvalBackend();
    installBackend(backend);
    mockLoader({});
    const gate = Promise.withResolvers<void>();
    const original = vi.mocked(fetchJson).getMockImplementation()!;
    vi.mocked(fetchJson).mockImplementation(async (url, options) => {
      if (String(url).includes("/allow")) await gate.promise;
      return original(url, options);
    });
    start();
    await waitFor(() => expect(snapshot().phase).toBe("approval"));
    const allowing = allowChatCard();
    await waitFor(() => expect(snapshot().answering).toBe(true));
    gate.resolve();
    await allowing;
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    expect(snapshot().answering).toBe(false);
    expect(snapshot().card?.digest).toBe("digest-1");
    expect(backend.calls.find((call) => call.path === "allow")?.body).toMatchObject({
      workspaceId: "ws-1",
      operation: "op-approval",
    });
    const paths = backend.calls.map((call) => call.path);
    expect(paths).toContain("claim");
    expect(paths.indexOf("allow")).toBeLessThan(paths.indexOf("claim"));
    expect(paths).toContain("confirm");
    expect(backend.entries).toBe(1);
  });

  it("declines without claiming and keeps the previous live card", async () => {
    const backend = approvalBackend({ revision: 2, card: OLD_CARD, canUndo: true });
    installBackend(backend);
    mockLoader({});
    start();
    await waitFor(() => expect(snapshot().phase).toBe("approval"));
    await declineChatCard();
    await waitFor(() => expect(snapshot().phase).toBe("live"));
    expect(snapshot().title).toBe(OLD_CARD.title);
    expect(snapshot().card?.digest).toBe(OLD_CARD.digest);
    expect(snapshot().state?.last?.status).toBe("declined");
    expect(backend.calls.map((call) => call.path)).toEqual(["decline"]);
    expect(backend.calls[0]?.body).toMatchObject({ workspaceId: "ws-1", operation: "op-approval" });
    expect(backend.entries).toBe(0);
  });
});

describe("pending polling", () => {
  it("re-reads state every 30s only while a change is pending", async () => {
    vi.useFakeTimers();
    try {
      const backend = makeBackend({
        revision: 0,
        canUndo: false,
        pending: { operation: "op-1", kind: "apply", target: TARGET, claimed: true },
      });
      installBackend(backend);
      mockLoader({});
      await act(async () => {
        start();
        await vi.advanceTimersByTimeAsync(0);
      });
      expect(snapshot().phase).toBe("applying");
      expect(backend.stateReads).toBe(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(29_999);
      });
      expect(backend.stateReads).toBe(1);
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1);
      });
      expect(backend.stateReads).toBe(2);
      backend.state = {
        revision: 0,
        canUndo: false,
        last: { operation: "op-1", kind: "apply", status: "expired" },
      };
      await act(async () => {
        await vi.advanceTimersByTimeAsync(30_000);
      });
      expect(backend.stateReads).toBe(3);
      expect(snapshot().state?.pending).toBeUndefined();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(120_000);
      });
      expect(backend.stateReads).toBe(3);
    } finally {
      vi.useRealTimers();
    }
  });
});
