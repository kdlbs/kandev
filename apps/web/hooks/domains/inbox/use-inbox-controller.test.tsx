import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import type { HydrationState } from "@/lib/state/store";
import type { InboxPage } from "@/lib/types/inbox";

const mocks = vi.hoisted(() => ({
  listInbox: vi.fn(),
  boot: vi.fn(),
  handlers: new Map<string, Set<(message?: { payload?: Record<string, unknown> }) => void>>(),
}));

vi.mock("@/lib/api/domains/inbox-api", () => ({
  listInbox: (...args: unknown[]) => mocks.listInbox(...args),
}));
vi.mock("@/src/boot-payload", () => ({ readBootPayload: () => mocks.boot() }));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({
    on: (type: string, handler: (message?: { payload?: Record<string, unknown> }) => void) => {
      const handlers = mocks.handlers.get(type) ?? new Set();
      handlers.add(handler);
      mocks.handlers.set(type, handlers);
      return () => handlers.delete(handler);
    },
  }),
}));

import { useInboxController } from "./use-inbox-controller";

const WORKSPACE_ID = "w1";

function page(view: InboxPage["view"] = "needs-you"): InboxPage {
  return {
    view,
    items: [],
    sources: { questions: { status: "ok", has_more: false } },
    hidden_total: 0,
    next_wake_at: null,
  };
}

function initialState(enabled: boolean): HydrationState {
  return {
    features: { ...defaultFeatureFlags, needsYouInbox: enabled },
    workspaces: { activeId: WORKSPACE_ID, byId: {}, allIds: [] },
  } as unknown as HydrationState;
}

function renderController(enabled = true) {
  return renderHook(
    () => {
      useInboxController();
      return useAppStoreApi();
    },
    {
      wrapper: ({ children }) => (
        <StateProvider initialState={initialState(enabled)}>{children}</StateProvider>
      ),
    },
  );
}

beforeEach(() => {
  mocks.listInbox.mockReset();
  mocks.listInbox.mockImplementation((_workspaceId: string, view: InboxPage["view"]) =>
    Promise.resolve(page(view)),
  );
  mocks.boot.mockReset();
  mocks.boot.mockReturnValue({ initialState: {} });
  mocks.handlers.clear();
});

afterEach(() => cleanup());

describe("useInboxController", () => {
  it("loads the combined read for the active workspace", async () => {
    const { result } = renderController();

    await waitFor(() =>
      expect(mocks.listInbox).toHaveBeenCalledWith(WORKSPACE_ID, "needs-you", expect.anything()),
    );
    await waitFor(() => {
      expect(result.current.getState().inbox.byWorkspaceId[WORKSPACE_ID]?.status).toBe("ready");
    });
  });

  it("loads the hidden view when the Snoozed tab requests a refresh", async () => {
    const { result } = renderController();
    await waitFor(() => expect(mocks.listInbox).toHaveBeenCalledTimes(1));

    act(() => result.current.getState().requestHiddenInboxRefresh());
    await waitFor(() =>
      expect(mocks.listInbox).toHaveBeenLastCalledWith(WORKSPACE_ID, "hidden", expect.anything()),
    );
  });

  it("does not read when the Inbox feature is disabled", async () => {
    renderController(false);
    await act(async () => Promise.resolve());
    expect(mocks.listInbox).not.toHaveBeenCalled();
  });
});
