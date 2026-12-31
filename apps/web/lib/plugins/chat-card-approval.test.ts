import * as React from "react";
import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { AppState } from "@/lib/state/store";
import { loadReviewedPlugin } from "./host";
import {
  allowChatCard,
  declineChatCard,
  setChatCardConnected,
  startChatCard,
  stopChatCard,
  useChatCard,
} from "./chat-card";
import type { ChatCardSnapshot, ChatCardState } from "./chat-card-types";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, fetchJson: vi.fn(), fetchResponse: vi.fn() };
});
vi.mock("./host", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./host")>();
  return { ...actual, loadReviewedPlugin: vi.fn(), unloadPlugin: vi.fn() };
});
vi.mock("./host-api", () => ({ buildHostApi: vi.fn(() => ({})) }));

const TARGET = {
  id: "chat-0123456789abcdef",
  draft: 2,
  title: "Task board",
  digest: "digest-1",
  data: "tasks",
};
const PENDING_STATE: ChatCardState = {
  revision: 0,
  canUndo: false,
  pending: {
    operation: "op-approval",
    kind: "apply",
    target: TARGET,
    claimed: false,
    needsApproval: true,
  },
};

let hook: { result: { current: ChatCardSnapshot }; unmount: () => void };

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
  vi.mocked(loadReviewedPlugin).mockImplementation(async (_plugin, _factory, review) => {
    const Component = () => React.createElement("div", null, "live");
    const typed = review as {
      preview?: (routes: Array<{ path: string; Component: typeof Component }>) => Promise<void>;
      confirm: () => Promise<void>;
    };
    await typed.preview?.([{ path: `/plugins/${TARGET.id}`, Component }]);
    await typed.confirm();
  });
  vi.mocked(fetchResponse).mockResolvedValue(
    new Response("export {}", {
      status: 200,
      headers: { "content-type": "text/javascript" },
    }),
  );
});

afterEach(() => {
  hook.unmount();
  stopChatCard();
  vi.unstubAllGlobals();
});

function start() {
  startChatCard({
    workspaceId: "ws-1",
    store: {} as StoreApi<AppState>,
    client: null,
  });
  setChatCardConnected(true);
}

describe("card approval errors", () => {
  it("loses access when allow is forbidden", async () => {
    let reads = 0;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      if (String(url).includes("/allow")) throw new ApiError("denied", 403, { code: "denied" });
      reads += 1;
      return { value: structuredClone(PENDING_STATE) };
    });
    start();
    await waitFor(() => expect(hook.result.current.phase).toBe("approval"));
    await allowChatCard();
    expect(reads).toBe(1);
    expect(hook.result.current.phase).toBe("empty");
    expect(hook.result.current.state).toBeNull();
    expect(hook.result.current.workspaceId).toBe("ws-1");
  });

  it("refreshes state when decline fails for another reason", async () => {
    let reads = 0;
    vi.mocked(fetchJson).mockImplementation(async (url) => {
      if (String(url).includes("/decline")) {
        throw new ApiError("unavailable", 503, { code: "unavailable" });
      }
      reads += 1;
      return { value: structuredClone(PENDING_STATE) };
    });
    start();
    await waitFor(() => expect(hook.result.current.phase).toBe("approval"));
    const before = reads;
    await declineChatCard();
    await waitFor(() => expect(reads).toBeGreaterThan(before));
    expect(hook.result.current.phase).toBe("approval");
    expect(hook.result.current.answering).toBe(false);
  });
});
