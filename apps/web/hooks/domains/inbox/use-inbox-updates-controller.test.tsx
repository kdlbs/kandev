import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { InboxUpdatesPage } from "@/lib/types/inbox";

const mocks = vi.hoisted(() => ({
  state: {
    auth: { mode: "none", authenticated: false, user: null },
    workspaces: { activeId: "workspace" },
    connection: { status: "connected" },
    features: { needsYouInbox: true },
  },
  list: vi.fn(),
  mark: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof mocks.state) => unknown) => selector(mocks.state),
}));

vi.mock("@/hooks/domains/features/use-feature", () => ({
  useFeature: (name: "needsYouInbox") => mocks.state.features[name],
}));

vi.mock("@/hooks/use-foreground-refresh", () => ({ useForegroundRefresh: vi.fn() }));

vi.mock("@/hooks/domains/needs-you-inbox/use-inbox-ws-refresh", () => ({
  INBOX_PERIODIC_REFRESH_MS: 60_000,
  useInboxWsRefresh: vi.fn(),
}));

vi.mock("@/lib/api/domains/inbox-api", () => ({
  listInboxUpdates: (...args: unknown[]) => mocks.list(...args),
  markInboxUpdatesRead: (...args: unknown[]) => mocks.mark(...args),
}));

import { useInboxUpdatesController } from "./use-inbox-updates-controller";

afterEach(cleanup);

beforeEach(() => {
  vi.clearAllMocks();
  mocks.state.workspaces.activeId = "workspace";
  mocks.state.connection.status = "connected";
  mocks.state.features.needsYouInbox = true;
  mocks.list.mockResolvedValue({ view: "updates", items: [], count: 0, has_more: false });
  mocks.mark.mockResolvedValue(undefined);
});

describe("useInboxUpdatesController", () => {
  it("loads Updates for the active workspace", async () => {
    const page: InboxUpdatesPage = {
      view: "updates",
      items: [
        {
          task_id: "task-1",
          task_title: "Task",
          session_id: "session-1",
          message_id: "message-1",
          since: "2027-01-01T00:00:00Z",
        },
      ],
      count: 1,
      has_more: false,
    };
    mocks.list.mockResolvedValue(page);
    const { result } = renderHook(() => useInboxUpdatesController());

    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(mocks.list).toHaveBeenCalledWith(
      "workspace",
      expect.objectContaining({ init: expect.any(Object) }),
    );
    expect(result.current.page).toEqual(page);
  });

  it("marks only the supplied results and reloads the list", async () => {
    const item = {
      task_id: "task-1",
      task_title: "Task",
      session_id: "session-1",
      message_id: "message-1",
      since: "2027-01-01T00:00:00Z",
    };
    const { result } = renderHook(() => useInboxUpdatesController());
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await result.current.markRead([item]);
    });

    expect(mocks.mark).toHaveBeenCalledWith(
      "workspace",
      [item],
      expect.objectContaining({ init: expect.any(Object) }),
    );
    expect(mocks.list).toHaveBeenCalledTimes(2);
  });

  it("keeps a failed Updates read isolated in its error status", async () => {
    mocks.list.mockRejectedValue(new Error("unavailable"));
    const { result } = renderHook(() => useInboxUpdatesController());
    await waitFor(() => expect(result.current.status).toBe("error"));
    expect(result.current.page).toBeNull();
  });
});
