import { cleanup, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defaultState } from "@/lib/state/default-state";
import { defaultFeatureFlags, type FeatureFlags } from "@/lib/state/slices/features/types";

const mocks = vi.hoisted(() => ({
  openQuickChat: vi.fn(),
}));

const state = {
  workspaces: { activeId: "ws-1" as string | null },
  userSettings: { ...defaultState.userSettings },
  features: { ...defaultFeatureFlags } as FeatureFlags,
  office: { inboxCountByWorkspaceId: {} as Record<string, number> },
  prAttention: {
    byWorkspaceId: {
      "ws-1": {
        count: 0,
        complete: true,
        hasMore: false,
        status: "ready",
        health: { state: "ready" },
      },
    },
  },
  inbox: {
    byWorkspaceId: {} as Record<
      string,
      {
        count: number;
        hasMore?: boolean;
        lastAppliedOk?: boolean;
        status?: "ready";
        sources?: Record<string, { status: "ok" }>;
      }
    >,
  },
  inboxHistory: { byWorkspaceId: {} as Record<string, { total: number }> },
  quickChat: {
    isOpen: false,
    sessions: [] as Array<{
      sessionId: string;
      workspaceId: string;
      kind: "chat";
      taskId?: string;
    }>,
    unseenIdleByWorkspace: {} as Record<string, Record<string, true>>,
  },
  taskSessions: { items: {} as Record<string, { state: string; task_id: string }> },
  prepareProgress: { bySessionId: {} as Record<string, { status: string }> },
};
const QUICK_CHAT_LABEL = "Quick Chat";
const QUICK_CHAT_RUNNING_LABEL = "Quick Chat, agent working";
const QUICK_CHAT_UNSEEN_LABEL = "Quick Chat, new response";
let mode: "office" | "kanban" | "unknown" = "kanban";
let pathname = "/";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
}));

vi.mock("@/hooks/use-in-office", () => ({
  useOfficeModeState: () => mode,
}));

vi.mock("@/hooks/use-quick-chat-launcher", () => ({
  useQuickChatLauncher: () => mocks.openQuickChat,
}));

vi.mock("@/lib/routing/client-router", () => ({
  usePathname: () => pathname,
  useRouter: () => ({ push: vi.fn() }),
}));

vi.mock("./app-sidebar-new-task-item", () => ({
  AppSidebarNewTaskItem: ({ collapsed }: { collapsed: boolean }) => (
    <div data-testid="new-task-item" data-collapsed={collapsed ? "true" : "false"} />
  ),
}));

import { AppSidebarPrimaryNav } from "./app-sidebar-primary-nav";

function renderNav(collapsed: boolean) {
  return render(
    <TooltipProvider>
      <AppSidebarPrimaryNav collapsed={collapsed} />
    </TooltipProvider>,
  );
}

describe("AppSidebarPrimaryNav", () => {
  beforeEach(() => {
    state.workspaces.activeId = "ws-1";
    state.userSettings = { ...defaultState.userSettings };
    state.features = { ...defaultFeatureFlags };
    state.inbox = { byWorkspaceId: {} };
    state.inboxHistory = { byWorkspaceId: {} };
    state.office.inboxCountByWorkspaceId = {};
    state.quickChat.isOpen = false;
    state.quickChat.sessions = [];
    state.quickChat.unseenIdleByWorkspace = {};
    state.taskSessions.items = {};
    state.prepareProgress.bySessionId = {};
    mode = "kanban";
    pathname = "/";
    mocks.openQuickChat.mockClear();
  });

  afterEach(() => cleanup());

  it("keeps Quick Chat reachable when the sidebar rail is collapsed", () => {
    renderNav(true);

    expect(screen.queryByTestId("quick-chat-unseen-dot")).toBeNull();
    screen.getByRole("button", { name: QUICK_CHAT_LABEL }).click();
    expect(mocks.openQuickChat).toHaveBeenCalledOnce();
  });

  it("renders an unseen marker on the collapsed Quick Chat rail entry", () => {
    state.quickChat.sessions = [
      { sessionId: "session-1", workspaceId: "ws-1", kind: "chat", taskId: "task-1" },
    ];
    state.taskSessions.items = {
      "session-1": { state: "COMPLETED", task_id: "task-1" },
    };
    state.quickChat.unseenIdleByWorkspace = { "ws-1": { "session-1": true } };
    renderNav(true);
    const quickChat = screen.getByRole("button", { name: QUICK_CHAT_UNSEEN_LABEL });

    const indicator = quickChat.querySelector('[data-testid="quick-chat-activity-indicator"]');
    expect(indicator?.getAttribute("data-state")).toBe("finished");
  });

  it("prioritizes a running activity marker over an unseen response", () => {
    state.quickChat.sessions = [
      { sessionId: "session-1", workspaceId: "ws-1", kind: "chat", taskId: "task-1" },
    ];
    state.taskSessions.items = {
      "session-1": { state: "RUNNING", task_id: "task-1" },
    };
    state.quickChat.unseenIdleByWorkspace = { "ws-1": { "session-1": true } };
    renderNav(true);

    const quickChat = screen.getByRole("button", { name: QUICK_CHAT_RUNNING_LABEL });
    expect(
      quickChat
        .querySelector('[data-testid="quick-chat-activity-indicator"]')
        ?.getAttribute("data-state"),
    ).toBe("running");
  });

  it("omits the standalone Quick Chat row while expanded", () => {
    renderNav(false);
    expect(screen.queryByRole("button", { name: QUICK_CHAT_LABEL })).toBeNull();
  });

  it("no longer carries a Runs row — automations are their own section", () => {
    // The destination moved into the Automations section, whose header links to
    // it and whose rows are the automations themselves. Two nav entries pointing
    // at the same place is the thing that made "Runs" hard to place.
    renderNav(false);

    expect(screen.queryByRole("link", { name: "Runs" })).toBeNull();
  });

  it("omits Quick Chat when the rail is collapsed but there is no workspace", () => {
    state.workspaces.activeId = null;
    renderNav(true);
    expect(screen.queryByRole("button", { name: QUICK_CHAT_LABEL })).toBeNull();
  });

  // @covers AC-UI-TASK-LISTING-DISPLAY-PREFERENCES-003.4
  it.each([
    ["task_overview", "/?home=overview&workspaceId=ws-1"],
    ["threads", "/threads?workspace=ws-1"],
  ] as const)("links Home for %s and marks its route active", (startupPage, href) => {
    state.userSettings.startupPage = startupPage;
    pathname = href.split("?")[0];
    renderNav(false);

    const home = screen.getByRole("link", { name: "Home" });
    expect(home.getAttribute("href")).toBe(href);
    expect(home.className).toContain("before:bg-primary");
  });

  it("does not expose a Kanban Home link before workspace mode resolves", () => {
    mode = "unknown";
    renderNav(false);

    expect(screen.queryByRole("link", { name: "Home" })).toBeNull();
  });

  it.each(["/", "/tasks", "/threads"])("marks Home current throughout %s", (path) => {
    pathname = path;
    renderNav(false);
    expect(screen.getByRole("link", { name: "Home" }).getAttribute("aria-current")).toBe("page");
  });

  it("does not mark Home current on an integration route", () => {
    pathname = "/github";
    renderNav(false);
    expect(screen.getByRole("link", { name: "Home" }).hasAttribute("aria-current")).toBe(false);
  });
});

describe("AppSidebarPrimaryNav — Needs-you Inbox nav entry", () => {
  beforeEach(() => {
    state.workspaces.activeId = "ws-1";
    state.userSettings = { ...defaultState.userSettings };
    state.features = { ...defaultFeatureFlags };
    state.inbox = { byWorkspaceId: {} };
    state.inboxHistory = { byWorkspaceId: {} };
    state.office.inboxCountByWorkspaceId = {};
    mode = "kanban";
    pathname = "/";
  });

  afterEach(() => cleanup());

  it("is hidden when the feature flag is off", () => {
    state.features.needsYouInbox = false;
    renderNav(false);

    expect(screen.queryByRole("link", { name: "Inbox" })).toBeNull();
  });

  it("names the destination Inbox, not the bucket it renders (design-03#D4)", () => {
    state.features.needsYouInbox = true;
    mode = "kanban";
    renderNav(false);

    const link = screen.getByRole("link", { name: "Inbox" });
    expect(link.getAttribute("href")).toBe("/needs-you-inbox");
    expect(screen.queryByRole("link", { name: "Needs you" })).toBeNull();
  });

  it("still renders while in Office mode, distinguishable from Office's own Inbox (design-03#D4)", () => {
    state.features.needsYouInbox = true;
    mode = "office";
    renderNav(false);

    // AC .3 keeps both entries present, so they must not share a name.
    expect(screen.getByRole("link", { name: "Needs you" }).getAttribute("href")).toBe(
      "/needs-you-inbox",
    );
    expect(screen.getByRole("link", { name: "Inbox" }).getAttribute("href")).toBe("/office/inbox");
  });

  it("shows the count from the active workspace's Inbox state as a badge", () => {
    state.features.needsYouInbox = true;
    state.inbox.byWorkspaceId["ws-1"] = {
      lastAppliedOk: true,
      count: 3,
      status: "ready",
      sources: {},
    };
    renderNav(false);

    const link = screen.getByRole("link", { name: "Inbox" });
    expect(link.textContent).toContain("3");
  });

  it("presents the count as capped when the list is truncated (AC .14)", () => {
    state.features.needsYouInbox = true;
    state.inbox.byWorkspaceId["ws-1"] = {
      lastAppliedOk: true,
      count: 50,
      hasMore: true,
      status: "ready",
      sources: {},
    };
    renderNav(false);

    const link = screen.getByRole("link", { name: "Inbox" });
    expect(link.textContent).toContain("50+");
  });

  it("shows ! when PR attention is incomplete and stays quiet when not_configured has no PRs", () => {
    state.features.needsYouInbox = true;
    state.inbox.byWorkspaceId["ws-1"] = {
      lastAppliedOk: true,
      count: 0,
      status: "ready",
      sources: {},
    };
    state.prAttention.byWorkspaceId["ws-1"] = {
      count: 0,
      complete: true,
      hasMore: false,
      status: "ready",
      health: { state: "not_configured" },
    };
    const { rerender } = renderNav(false);
    expect(screen.getByRole("link", { name: "Inbox" }).textContent).toBe("Inbox");

    state.prAttention.byWorkspaceId["ws-1"] = {
      count: 2,
      complete: false,
      hasMore: false,
      status: "ready",
      health: { state: "not_configured" },
    };
    rerender(
      <TooltipProvider>
        <AppSidebarPrimaryNav collapsed={false} />
      </TooltipProvider>,
    );
    expect(screen.getByRole("link", { name: "Inbox" }).textContent).toContain("2 !");
  });
});

describe("AppSidebarPrimaryNav — Inbox count and History separation", () => {
  beforeEach(() => {
    state.workspaces.activeId = "ws-1";
    state.userSettings = { ...defaultState.userSettings };
    state.features = { ...defaultFeatureFlags };
    state.inbox = { byWorkspaceId: {} };
    state.inboxHistory = { byWorkspaceId: {} };
    state.office.inboxCountByWorkspaceId = {};
    mode = "kanban";
    pathname = "/";
  });

  afterEach(() => cleanup());

  // @covers AC-UI-INBOX-HISTORY-001.17
  it("leaves the Needs-you badge unset when History is populated and Needs-you is empty", () => {
    state.features.needsYouInbox = true;
    state.inbox.byWorkspaceId["ws-1"] = {
      lastAppliedOk: true,
      count: 0,
      status: "ready",
      sources: {},
    };
    state.inboxHistory.byWorkspaceId["ws-1"] = { total: 12 };
    renderNav(false);

    const link = screen.getByRole("link", { name: "Inbox" });
    expect(link.textContent).not.toContain("12");
  });
});
