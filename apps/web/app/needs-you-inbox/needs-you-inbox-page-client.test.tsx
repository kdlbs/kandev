import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { InboxItem } from "@/lib/types/inbox";

const mocks = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  historyRefresh: vi.fn(),
  historyLoadMore: vi.fn(),
  updatesRefresh: vi.fn(),
  updatesMark: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  useAppStore: (selector: (state: any) => unknown) => selector(mocks.state),
  useOptionalAppStoreApi: () => null,
}));

vi.mock("@/hooks/domains/inbox-history/use-inbox-history-controller", () => ({
  useInboxHistoryController: () => ({
    refresh: mocks.historyRefresh,
    loadMore: mocks.historyLoadMore,
  }),
}));

vi.mock("@/hooks/domains/inbox/use-inbox-updates-controller", () => ({
  useInboxUpdatesController: () => ({
    page: null,
    status: "idle",
    actionPending: false,
    actionError: false,
    refresh: mocks.updatesRefresh,
    markRead: mocks.updatesMark,
  }),
}));

vi.mock("@/components/page-shell", () => ({
  PageShell: ({ title, children }: { title: string; children: React.ReactNode }) => (
    <div data-testid="stub-page-shell" data-title={title}>
      {children}
    </div>
  ),
}));

vi.mock("@/components/inbox-history/inbox-history-list", () => ({
  InboxHistoryList: ({ bundles, onLoadMore }: { bundles: unknown[]; onLoadMore: () => void }) => (
    <div data-testid="stub-history-list">
      <span>{bundles.length}</span>
      <button type="button" onClick={onLoadMore}>
        Load more
      </button>
    </div>
  ),
}));

vi.mock("@/components/inbox-history/inbox-history-empty-state", () => ({
  InboxHistoryEmptyState: () => <div data-testid="inbox-history-empty" />,
}));

vi.mock("@/components/inbox-history/inbox-history-error-state", () => ({
  InboxHistoryErrorState: ({ onRetry }: { onRetry: () => void }) => (
    <button type="button" data-testid="inbox-history-error" onClick={onRetry}>
      Retry
    </button>
  ),
}));

import { NeedsYouInboxPageClient } from "./needs-you-inbox-page-client";

function item(kind: InboxItem["kind"], key = `${kind}-1`): InboxItem {
  return {
    kind,
    key,
    revision: kind === "failed" ? "session:2026-12-31T12:00:00Z" : "",
    group: kind === "failed" || kind === "unanswered" ? "waiting" : "blocking",
    task_id: `task-${key}`,
    task_title: `Task ${key}`,
    session_id: `session-${key}`,
    since: "2026-12-31T12:00:00Z",
    hidden: null,
    detail: kind === "failed" ? { reason: "Build failed" } : {},
  };
}

function setLocation(path: string) {
  window.history.replaceState({}, "", path);
}

function setState(
  overrides: {
    items?: InboxItem[];
    hiddenItems?: InboxItem[];
    sources?: Record<string, { status: "ok" | "unavailable"; has_more: boolean }>;
    inboxStatus?: string;
    lastAppliedOk?: boolean;
    hiddenStatus?: string;
    hiddenTotal?: number;
    history?: Record<string, unknown>;
  } = {},
) {
  const inbox = {
    items: overrides.items ?? [],
    sources: overrides.sources ?? { questions: { status: "ok", has_more: false } },
    count: overrides.items?.length ?? 0,
    hasMore: Object.values(overrides.sources ?? {}).some((source) => source.has_more),
    hiddenItems: overrides.hiddenItems ?? [],
    hiddenSources: { questions: { status: "ok", has_more: false } },
    hiddenTotal: overrides.hiddenTotal ?? overrides.hiddenItems?.length ?? 0,
    nextWakeAt: null,
    status: overrides.inboxStatus ?? "ready",
    hiddenStatus: overrides.hiddenStatus ?? "ready",
    lastAppliedOk: overrides.lastAppliedOk ?? true,
  };
  mocks.state = {
    auth: { mode: "none", user: null },
    workspaces: { activeId: "w1", items: [{ id: "w1", name: "Workspace" }] },
    inbox: { byWorkspaceId: { w1: inbox } },
    prAttention: {
      byWorkspaceId: {
        w1: {
          tasks: [],
          count: 0,
          hiddenTasks: [],
          hiddenTotal: 0,
          hiddenHasMore: false,
          hiddenStatus: "ready",
          complete: true,
          hasMore: false,
          status: "ready",
          health: { state: "ready" },
          loadingMore: false,
        },
      },
    },
    inboxHistory: {
      byWorkspaceId: {
        w1: overrides.history ?? { bundles: [], total: 0, hasMore: false, status: "ready" },
      },
    },
    requestInboxRetry: vi.fn(),
    requestPRAttentionRetry: vi.fn(),
    requestPRAttentionLoadMore: vi.fn(),
    bumpInboxRefreshTick: vi.fn(),
    bumpPRAttentionRefreshTick: vi.fn(),
    requestHiddenInboxRefresh: vi.fn(),
    requestPRAttentionHiddenRefresh: vi.fn(),
  };
}

beforeEach(() => {
  mocks.historyRefresh.mockReset();
  mocks.historyLoadMore.mockReset();
  setState();
  setLocation("/needs-you-inbox");
});

afterEach(() => {
  cleanup();
  setLocation("/needs-you-inbox");
});

describe("NeedsYouInboxPageClient", () => {
  it("renders the combined failed row in Needs you and includes it in the tab count", () => {
    setState({ items: [item("failed")] });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("failed-inbox-row").textContent).toContain("Build failed");
    expect(screen.getByTestId("inbox-tab-needs-you-badge").textContent).toBe("1");
  });

  it("renders the four tabs in order and maps the saved Failed link to Needs you", () => {
    setState({ items: [item("failed")] });
    setLocation("/needs-you-inbox?tab=failed");
    render(<NeedsYouInboxPageClient />);
    const tabs = screen.getAllByRole("tab");
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      "Needs you1",
      "Updates",
      "Snoozed",
      "History",
    ]);
    expect(tabs[0].getAttribute("aria-selected")).toBe("true");
    expect(screen.getByTestId("failed-inbox-row")).not.toBeNull();
  });

  it("shows a named source failure and does not claim the Inbox is empty", () => {
    setState({ sources: { questions: { status: "unavailable", has_more: false } } });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("inbox-source-status").textContent).toContain(
      "Questions could not be loaded",
    );
    expect(screen.queryByTestId("inbox-empty")).toBeNull();
    expect(screen.getByTestId("inbox-tab-needs-you-badge").textContent).toBe("!");
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(mocks.state.requestInboxRetry).toHaveBeenCalledOnce();
  });

  it("names snoozed items in the empty Needs you state", () => {
    setState({ hiddenTotal: 1 });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("inbox-empty").textContent).toContain("1 item is snoozed");
    expect(screen.queryByTestId("inbox-item-list")).toBeNull();
  });

  it("renders hidden rows in Snoozed and requests the hidden reads", () => {
    setState({
      hiddenItems: [
        {
          ...item("failed", "hidden-failed"),
          hidden: { state: "snoozed", snooze_until: "2027-01-01T00:00:00Z" },
        },
      ],
      hiddenTotal: 1,
    });
    setLocation("/needs-you-inbox?tab=snoozed");
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("inbox-tab-snoozed-badge").textContent).toBe("1");
    expect(screen.getByTestId("inbox-hidden-list")).not.toBeNull();
    expect(screen.getByTestId("inbox-restore").textContent).toContain("Restore");
    expect(mocks.state.requestHiddenInboxRefresh).toHaveBeenCalled();
    expect(mocks.state.requestPRAttentionHiddenRefresh).toHaveBeenCalled();
  });

  it("offers a retry when the Snoozed list cannot be read", () => {
    setState({ hiddenStatus: "error" });
    setLocation("/needs-you-inbox?tab=snoozed");
    render(<NeedsYouInboxPageClient />);
    const refresh = mocks.state.requestHiddenInboxRefresh as ReturnType<typeof vi.fn>;
    refresh.mockClear();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(refresh).toHaveBeenCalledOnce();
  });

  it("keeps History as the fourth tab and loads another page from its panel", () => {
    setState({
      history: { bundles: [{ pending_id: "history-1" }], total: 1, hasMore: true, status: "ready" },
    });
    render(<NeedsYouInboxPageClient />);
    fireEvent.mouseDown(screen.getByTestId("inbox-tab-history"));
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(mocks.historyLoadMore).toHaveBeenCalledWith("w1");
  });
});
