import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { InboxItem } from "@/lib/types/inbox";
import { attentionTask } from "@/lib/state/slices/pr-attention/test-helpers";
import type { PRAttentionWorkspaceState } from "@/lib/state/slices/pr-attention/types";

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

vi.mock("@/hooks/use-message-handler", () => ({
  useMessageHandler: () => ({ handleSendMessageWithOutcome: vi.fn() }),
}));

vi.mock("@/hooks/use-session-message-admission", () => ({
  useSessionMessageAdmission: () => ({ send: vi.fn(), state: { status: "idle", context: null } }),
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

const INBOX_EMPTY = "inbox-empty";
const DEFAULT_SOURCES = { questions: { status: "ok" as const, has_more: false } };

type StateOverrides = {
  items?: InboxItem[];
  hiddenItems?: InboxItem[];
  sources?: Record<string, { status: "ok" | "unavailable"; has_more: boolean }>;
  inboxStatus?: string;
  lastAppliedOk?: boolean;
  hiddenStatus?: string;
  hiddenTotal?: number;
  history?: Record<string, unknown>;
  activeWorkspaceId?: string | null;
  pr?: Partial<PRAttentionWorkspaceState>;
};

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

function makeInboxState(overrides: StateOverrides) {
  const items = overrides.items ?? [];
  const sources = overrides.sources ?? DEFAULT_SOURCES;
  const hiddenItems = overrides.hiddenItems ?? [];
  const inbox = {
    items,
    sources,
    count: items.length,
    hasMore: Object.values(sources).some((source) => source.has_more),
    hiddenItems,
    hiddenSources: { questions: { status: "ok", has_more: false } },
    hiddenTotal: overrides.hiddenTotal ?? hiddenItems.length,
    nextWakeAt: null,
    status: overrides.inboxStatus ?? "ready",
    hiddenStatus: overrides.hiddenStatus ?? "ready",
    lastAppliedOk: overrides.lastAppliedOk ?? true,
  };
  return inbox;
}

function makePageState(overrides: StateOverrides) {
  return {
    auth: { mode: "none", user: null },
    workspaces: {
      activeId: overrides.activeWorkspaceId === undefined ? "w1" : overrides.activeWorkspaceId,
      items: [{ id: "w1", name: "Workspace" }],
    },
    inbox: { byWorkspaceId: { w1: makeInboxState(overrides) } },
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
          ...overrides.pr,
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

function setState(overrides: StateOverrides = {}) {
  mocks.state = makePageState(overrides);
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

describe("NeedsYouInboxPageClient loading and source states", () => {
  it("shows loading before the first Inbox read succeeds", () => {
    setState({ inboxStatus: "loading", lastAppliedOk: false });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByRole("status").textContent).toBe("Loading…");
    expect(screen.queryByTestId(INBOX_EMPTY)).toBeNull();
  });

  it("shows a page error after a failed Inbox read", () => {
    setState({ inboxStatus: "error" });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("needs-you-inbox-error")).not.toBeNull();
    expect(screen.queryByTestId(INBOX_EMPTY)).toBeNull();
  });

  it("does not present a truncated empty page as caught up", () => {
    setState({ sources: { questions: { status: "ok", has_more: true } } });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("needs-you-inbox-error")).not.toBeNull();
    expect(screen.queryByTestId(INBOX_EMPTY)).toBeNull();
  });

  it("shows the empty state when no workspace is active", () => {
    setState({ activeWorkspaceId: null });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId(INBOX_EMPTY)).not.toBeNull();
    expect(screen.queryByTestId("inbox-item-list")).toBeNull();
  });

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
    expect(screen.queryByTestId(INBOX_EMPTY)).toBeNull();
    expect(screen.queryByTestId("inbox-tab-needs-you-badge")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(mocks.state.requestInboxRetry).toHaveBeenCalledOnce();
  });
});

describe("NeedsYouInboxPageClient pull request status", () => {
  const unknown = { complete: false, health: { state: "unknown" } } as const;

  it("keeps an unknown status quiet but does not claim the Inbox is empty", () => {
    setState({ pr: unknown });
    render(<NeedsYouInboxPageClient />);

    expect(screen.queryByTestId("pr-attention-status")).toBeNull();
    expect(screen.queryByTestId(INBOX_EMPTY)).toBeNull();
    expect(screen.getByTestId("inbox-status-unknown")).not.toBeNull();
  });

  it("shows loading until the first pull request read finishes", () => {
    setState({ pr: { ...unknown, status: "loading", generation: 1 } });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByRole("status").textContent).toBe("Loading…");
    expect(screen.queryByTestId("inbox-status-unknown")).toBeNull();
  });

  it("explains a real problem", () => {
    setState({
      pr: { complete: false, health: { state: "degraded", category: "rate_limited" } },
    });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId("pr-attention-status").textContent).toContain(
      "GitHub is rate limited",
    );
    expect(screen.queryByTestId("inbox-status-unknown")).toBeNull();
  });
});

describe("NeedsYouInboxPageClient visible and hidden lists", () => {
  it("names snoozed items in the empty Needs you state", () => {
    setState({ hiddenTotal: 1 });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId(INBOX_EMPTY).textContent).toContain("1 item is snoozed");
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
});

describe("NeedsYouInboxPageClient partial failures", () => {
  const PR_ROW = "pr-attention-row";
  const FAILED_ROW = "failed-inbox-row";
  const PARTIAL_FAILURE = "inbox-partial-failure";
  const hiddenItem: InboxItem = {
    ...item("failed", "hidden-failed"),
    hidden: { state: "dismissed", snooze_until: null },
  };

  it.each(["error", "loading"])("keeps pull request rows while the Inbox read is %s", (status) => {
    setState({
      inboxStatus: status,
      lastAppliedOk: false,
      pr: { tasks: [attentionTask()], count: 1 },
    });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId(PR_ROW)).not.toBeNull();
    if (status === "loading") return;
    fireEvent.click(within(screen.getByTestId(PARTIAL_FAILURE)).getByRole("button"));
    expect(mocks.state.requestInboxRetry).toHaveBeenCalledOnce();
  });

  it("keeps Inbox rows after a failed pull request read", () => {
    setState({ items: [item("failed")], pr: { status: "error", complete: false } });
    render(<NeedsYouInboxPageClient />);

    expect(screen.getByTestId(FAILED_ROW)).not.toBeNull();
    fireEvent.click(
      within(screen.getByTestId("pr-attention-status")).getByRole("button", { name: "Retry" }),
    );
    expect(mocks.state.requestPRAttentionRetry).toHaveBeenCalledOnce();
  });

  it.each([
    {
      failed: "Inbox",
      state: {
        hiddenStatus: "error",
        pr: { hiddenTasks: [attentionTask()], hiddenTotal: 1 },
      } as StateOverrides,
      row: PR_ROW,
    },
    {
      failed: "pull request",
      state: {
        hiddenItems: [hiddenItem],
        pr: { hiddenStatus: "error" },
      } as StateOverrides,
      row: FAILED_ROW,
    },
  ])("keeps the other Snoozed rows after a failed $failed read", ({ state, row }) => {
    setState(state);
    setLocation("/needs-you-inbox?tab=snoozed");
    render(<NeedsYouInboxPageClient />);
    const refresh = mocks.state.requestHiddenInboxRefresh as ReturnType<typeof vi.fn>;
    const refreshPR = mocks.state.requestPRAttentionHiddenRefresh as ReturnType<typeof vi.fn>;
    refresh.mockClear();
    refreshPR.mockClear();

    expect(screen.getByTestId(row)).not.toBeNull();
    fireEvent.click(within(screen.getByTestId(PARTIAL_FAILURE)).getByRole("button"));
    expect(refresh).toHaveBeenCalledOnce();
    expect(refreshPR).toHaveBeenCalledOnce();
  });
});

describe("NeedsYouInboxPageClient History", () => {
  it("keeps History as the fourth tab and loads another page from its panel", () => {
    setState({
      history: { bundles: [{ pending_id: "history-1" }], total: 1, hasMore: true, status: "ready" },
    });
    render(<NeedsYouInboxPageClient />);
    fireEvent.mouseDown(screen.getByTestId("inbox-tab-history"));
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(mocks.historyLoadMore).toHaveBeenCalledWith("w1");
  });

  it("shows the History error state and retries its read", () => {
    setState({ history: { bundles: [], total: 0, hasMore: false, status: "error" } });
    render(<NeedsYouInboxPageClient />);
    fireEvent.mouseDown(screen.getByTestId("inbox-tab-history"));

    fireEvent.click(screen.getByTestId("inbox-history-error"));
    expect(mocks.historyRefresh).toHaveBeenCalledWith("w1");
    expect(screen.queryByTestId("inbox-history-empty")).toBeNull();
  });

  it("shows the History empty state after a successful empty read", () => {
    setState({ history: { bundles: [], total: 0, hasMore: false, status: "ready" } });
    render(<NeedsYouInboxPageClient />);
    fireEvent.mouseDown(screen.getByTestId("inbox-tab-history"));

    expect(screen.getByTestId("inbox-history-empty")).not.toBeNull();
    expect(screen.queryByTestId("inbox-history-error")).toBeNull();
  });
});
