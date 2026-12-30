import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { useState, type ComponentProps, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { KanbanHeaderMobile } from "./kanban-header-mobile";
import { pluginRegistry } from "@/lib/plugins/registry";
import { CommandRegistryProvider } from "@/lib/commands/command-registry";
import { activateLocale } from "@/lib/i18n";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: true }),
}));
vi.mock("@/hooks/use-select-workspace", () => ({ useSelectWorkspace: () => vi.fn() }));
vi.mock("@/hooks/use-system-health-indicator", () => ({
  useSystemHealthIndicator: () => ({
    hasIssues: false,
    issues: [],
    dialogOpen: false,
    openDialog: vi.fn(),
  }),
}));
vi.mock("@/hooks/use-nav-availability", () => ({
  useNavAvailability: () => ({
    availability: {},
    hideDisabled: false,
    scopedWorkspaceId: null,
  }),
}));
vi.mock("@/components/theme/app-theme", () => ({
  useTheme: () => ({ resolvedTheme: "light", setTheme: vi.fn() }),
}));
vi.mock("@/components/page-topbar", () => ({
  PageTopbar: ({
    title,
    titleSlot,
    leading,
    actions,
    freeWidth,
  }: {
    title: string;
    titleSlot?: ReactNode;
    leading?: ReactNode;
    actions?: ReactNode;
    freeWidth?: "lead" | "actions";
  }) => (
    <header data-free-width={freeWidth}>
      {leading}
      {titleSlot ?? title}
      {actions}
    </header>
  ),
}));

vi.mock("./mobile-menu-sheet", () => ({
  MobileMenuSheet: ({
    open,
    pageActions,
    listingControls,
  }: {
    open: boolean;
    pageActions?: ReactNode;
    listingControls?: ReactNode;
  }) =>
    open ? (
      <div role="dialog">
        <span
          data-testid="mobile-menu-page-actions-state"
          data-state={menuPageActionsState(pageActions)}
        />
        {pageActions}
        {listingControls}
      </div>
    ) : null,
}));

const launchers = vi.hoisted(() => ({
  openQuickChat: vi.fn(),
  openQuickTerminal: vi.fn(),
}));
const status = vi.hoisted(() => ({
  issueSeverity: "none" as "none" | "unstable" | "lost",
}));
const chat = vi.hoisted(() => ({
  activity: null as "running" | "finished" | null,
  label: "Quick Chat",
}));

vi.mock("@/hooks/use-quick-chat-launcher", () => ({
  useQuickChatLauncher: () => launchers.openQuickChat,
}));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({
  useQuickTerminalLauncher: () => launchers.openQuickTerminal,
}));
vi.mock("@/components/app-status-bar/app-status-surface-provider", () => ({
  useAppStatusDrawer: () => status,
}));
vi.mock("@/components/quick-chat/use-quick-chat-activity", () => ({
  useQuickChatActivity: () => chat,
}));

const MENU = "app-nav-trigger";
const CHAT = "mobile-quick-chat-button";
const TERMINAL = "mobile-quick-terminal-button";
const CONTEXT = "mobile-topbar-page-context";
const SEARCH = "mobile-search-toggle";
const LIST_SEARCH_TOGGLE = "mobile-list-search-toggle";
const WORKSPACE = "workspace-1";

function menuPageActionsState(pageActions: ReactNode | undefined) {
  if (pageActions === null) return "null";
  if (pageActions === undefined) return "undefined";
  return "node";
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame"] });
});
afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin("stateful-topbar-test");
  vi.useRealTimers();
  vi.clearAllMocks();
  status.issueSeverity = "none";
  chat.activity = null;
  chat.label = "Quick Chat";
});

function renderHeader(props: Partial<ComponentProps<typeof KanbanHeaderMobile>> = {}) {
  return render(
    <StateProvider
      initialState={{
        workspaces: {
          activeId: props.workspaceId === undefined && "workspaceId" in props ? null : WORKSPACE,
          items: [
            {
              id: WORKSPACE,
              name: "Harbor",
              owner_id: "user",
              created_at: "2026-09-15T00:00:00Z",
              updated_at: "2026-09-15T00:00:00Z",
            },
          ],
        },
      }}
    >
      <KanbanHeaderMobile
        title="Localized page title"
        workspaceId={WORKSPACE}
        workspaceLabel="Harbor"
        {...props}
      />
    </StateProvider>,
    { wrapper: CommandRegistryProvider },
  );
}

function openMenu() {
  fireEvent.click(screen.getByTestId(MENU));
}
function frame() {
  act(() => vi.advanceTimersToNextFrame());
}

describe("stateful phone menu plugins", () => {
  // Review-requested contract coverage: plugin slots own state, not just launch callbacks.
  it("keeps a plugin's local disclosure and input mounted during interaction", () => {
    function StatefulPlugin() {
      const [open, setOpen] = useState(false);
      const [value, setValue] = useState("");
      return (
        <>
          <button onClick={() => setOpen(true)}>Plugin details</button>
          {open && (
            <input
              aria-label="Plugin query"
              value={value}
              onChange={(event) => setValue(event.target.value)}
            />
          )}
        </>
      );
    }
    pluginRegistry
      .forPlugin("stateful-topbar-test")
      .registerComponent("main-top-bar", StatefulPlugin);
    renderHeader();
    openMenu();
    fireEvent.click(screen.getByRole("button", { name: "Plugin details" }));
    frame();
    const query = screen.getByRole("textbox", { name: "Plugin query" });
    fireEvent.click(query);
    fireEvent.change(query, { target: { value: "checkout" } });
    frame();
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect((screen.getByRole("textbox", { name: "Plugin query" }) as HTMLInputElement).value).toBe(
      "checkout",
    );
  });
});

describe("shared phone listing header", () => {
  it("localizes the built-in All tasks view title", async () => {
    await activateLocale("fr");
    try {
      renderHeader({ currentPage: "tasks" });

      expect(screen.getByText("Toutes les tâches")).toBeTruthy();
    } finally {
      await activateLocale("en");
    }
  });

  // @covers AC-UI-MOBILE-MENU-001.4
  it("exposes view options independently of app navigation", () => {
    renderHeader();
    expect(screen.queryByRole("button", { name: "View options" })).toBeNull();
    const options = screen.getByTestId(CONTEXT);
    expect(options === screen.getByTestId("app-nav-trigger")).toBe(false);
    fireEvent.click(options);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
  // @covers AC-UI-MOBILE-QUICK-CHAT-TOPBAR-001.5 AC-UI-MOBILE-QUICK-CHAT-TOPBAR-001.7
  it.each([
    ["kanban", "Kanban"],
    ["tasks", "List"],
  ] as const)("uses route-derived context and opens the menu on %s", (currentPage, label) => {
    renderHeader({ currentPage, title: label });
    const context = screen.getByTestId(CONTEXT);
    expect(context.textContent).toContain("Harbor");
    expect(context.textContent).toContain(currentPage === "tasks" ? "All tasks" : label);
    expect(screen.queryByTestId("mobile-topbar-brand")).toBeNull();
    expect(screen.queryByTestId("mobile-topbar-action-strip")).toBeNull();
    expect(context.closest("header")?.getAttribute("data-free-width")).toBe("lead");
    fireEvent.click(context);
    expect(screen.getByRole("dialog")).toBeTruthy();
    if (currentPage === "tasks") {
      expect(screen.getByTestId("mobile-menu-page-actions-state").getAttribute("data-state")).toBe(
        "null",
      );
    }
  });

  it("opens Threads options from the mode title and includes its saved views", () => {
    renderHeader({
      currentPage: "threads",
      taskListingControls: <button>Review view</button>,
      mobileListingStatus: <span data-testid="deck-position">2/3</span>,
    });
    expect(screen.getByTestId("deck-position").closest("header")).not.toBeNull();
    fireEvent.click(screen.getByTestId(CONTEXT));
    const view = screen.getByRole("button", { name: "Review view" });
    expect(view.closest("header")).toBeNull();
    expect(screen.queryByTestId("mobile-topbar-action-strip")).toBeNull();
  });

  // @covers AC-UI-MOBILE-QUICK-CHAT-TOPBAR-001.2 AC-UI-MOBILE-QUICK-CHAT-TOPBAR-001.3
  it.each([
    [CHAT, "openQuickChat"],
    [TERMINAL, "openQuickTerminal"],
  ] as const)("closes the menu before launching %s", (testId, launcher) => {
    renderHeader();
    expect(screen.queryByTestId(testId)).toBeNull();
    openMenu();
    fireEvent.click(screen.getByTestId(testId));
    expect(screen.getByRole("dialog").getAttribute("data-state")).toBe("closed");
    expect(launchers[launcher]).not.toHaveBeenCalled();
    frame();
    expect(launchers[launcher]).toHaveBeenCalledTimes(1);
  });

  it("omits workspace launchers without an active workspace", () => {
    renderHeader({ workspaceId: undefined });
    openMenu();
    expect(screen.queryByTestId(CHAT)).toBeNull();
    expect(screen.queryByTestId(TERMINAL)).toBeNull();
  });
});

describe("phone listing header search and status", () => {
  // @covers AC-UI-MOBILE-QUICK-CHAT-TOPBAR-001.10
  it("places List search before the hamburger and clears refinements on collapse", () => {
    const onSearchChange = vi.fn();
    const onSearchClose = vi.fn();
    renderHeader({
      currentPage: "tasks",
      searchQuery: "Alpha",
      onSearchChange,
      onSearchClose,
    });
    const search = screen.getByTestId(LIST_SEARCH_TOGGLE);
    const menu = screen.getByTestId(MENU);
    expect(search.getAttribute("aria-expanded")).toBe("false");
    expect(search.parentElement?.lastElementChild).toBe(menu);
    fireEvent.click(search);
    expect(screen.getByTestId(LIST_SEARCH_TOGGLE).getAttribute("aria-expanded")).toBe("true");
    expect(onSearchClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId(LIST_SEARCH_TOGGLE));
    expect(onSearchClose).toHaveBeenCalledOnce();
    expect(onSearchChange).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("mobile-topbar-page-context"));
    expect(screen.queryByTestId(SEARCH)).toBeNull();
  });

  it("keeps search in the listing menu on Kanban", () => {
    renderHeader({ currentPage: "kanban", onSearchChange: vi.fn() });
    fireEvent.click(screen.getByTestId("mobile-topbar-page-context"));
    expect(screen.getByTestId(SEARCH)).toBeTruthy();
    expect(screen.queryByTestId(LIST_SEARCH_TOGGLE)).toBeNull();
  });

  it("keeps connectivity and Quick Chat feedback on the persistent menu", () => {
    status.issueSeverity = "lost";
    chat.activity = "running";
    chat.label = "Quick Chat running";
    renderHeader();
    const menu = screen.getByTestId(MENU);
    expect(menu.getAttribute("aria-label")).toContain("Connection lost");
    expect(menu.getAttribute("aria-description")).toBe(chat.label);
    expect(menu.getAttribute("data-connection-severity")).toBe("lost");
    expect(
      within(menu).getByTestId("quick-chat-activity-indicator").getAttribute("data-state"),
    ).toBe("running");
  });
});
