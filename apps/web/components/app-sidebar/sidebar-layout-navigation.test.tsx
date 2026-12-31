import { cleanup, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { projectSidebarLayout } from "@/lib/sidebar/layout-projection";
import { defaultSidebarLayout } from "@/lib/sidebar/layout-types";
import { pluginDestinations } from "@/lib/navigation/plugin-destinations";
import { pluginRegistry } from "@/lib/plugins/registry";

const state = vi.hoisted(() => ({
  workspaces: { activeId: "ws" },
  userSettings: { sidebarFastActionsEnabled: true },
  showWorkspaceUtilities: true,
  kanbanOff: false,
}));
const registry = pluginRegistry;
registry
  .forPlugin("youtrack")
  .registerNavItem({ id: "issues", label: "YouTrack", path: "/youtrack", section: "integrations" });
const destinations = pluginDestinations(registry.getNavRegistrations());
const catalog = destinations.map((entry) => ({
  ...entry,
  href: typeof entry.href === "string" ? entry.href : undefined,
  label: entry.label ?? entry.id,
  target: { kind: "destination" as const, id: entry.id },
  available: true,
}));
const projection = projectSidebarLayout(defaultSidebarLayout(), catalog);
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (s: typeof state) => unknown) => selector(state),
}));
vi.mock("@/lib/routing/client-router", () => ({ usePathname: () => "/" }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));
vi.mock("@/hooks/use-quick-chat-launcher", () => ({ useQuickChatLauncher: () => vi.fn() }));
vi.mock("@/hooks/use-quick-terminal-launcher", () => ({ useQuickTerminalLauncher: () => vi.fn() }));
vi.mock("@/hooks/use-workspace-apps", () => ({ useKanbanOff: () => state.kanbanOff }));
vi.mock("@/hooks/domains/sidebar/use-sidebar-layout-navigation", () => ({
  useSidebarLayoutNavigation: () => ({
    workspaceId: "ws",
    showWorkspaceUtilities: state.showWorkspaceUtilities,
    catalog: { catalog },
    projection,
    activity: { getActivity: vi.fn() },
    automations: [],
    definitionsLoading: false,
    definitionsError: null,
    summaries: [],
    summariesLoading: false,
    summariesError: null,
    refresh: vi.fn(),
  }),
}));
vi.mock("@/hooks/use-app-destinations", () => ({ useAppDestinations: () => destinations }));
vi.mock("./sidebar-customize-menu", () => ({
  SidebarCustomizeMenu: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock("./sidebar-draggable-navigation", () => ({
  SidebarDraggableNavigation: ({ rows }: { rows: { id: string; content: ReactNode }[] }) => (
    <>
      {rows.map((row) => (
        <div key={row.id} data-testid={`sidebar-node-${row.id}`}>
          {row.content}
        </div>
      ))}
    </>
  ),
}));
vi.mock("./app-sidebar-section", () => ({
  AppSidebarSection: ({ children }: { children: ReactNode }) => (
    <section data-testid="integration-body">{children}</section>
  ),
}));
vi.mock("./app-sidebar-primary-nav", () => ({
  AppSidebarFixedNav: ({
    collapsed,
    showQuickChat = true,
  }: {
    collapsed: boolean;
    showQuickChat?: boolean;
  }) => (collapsed && showQuickChat ? <button type="button">Quick Chat</button> : null),
  AppSidebarHomeItem: () => <a href="/">Home</a>,
}));
vi.mock("./app-sidebar-new-task-item", () => ({
  AppSidebarNewTaskItem: () => null,
  AppSidebarWorkspaceUtilities: () => <div data-testid="workspace-utilities" />,
}));
vi.mock("./sections/automations-section", () => ({ AutomationsSection: () => null }));
vi.mock("./sections/coordinators-section", () => ({ CoordinatorsSection: () => null }));
vi.mock("./sections/canvases-section", () => ({ CanvasesSection: () => null }));
vi.mock("./shortcut-section", () => ({ ShortcutSection: () => null }));
import { SidebarLayoutNavigation } from "./sidebar-layout-navigation";

afterEach(() => {
  cleanup();
  state.showWorkspaceUtilities = true;
  state.kanbanOff = false;
  projection.nodes.forEach((node) => {
    node.visible = true;
  });
});

describe("workspace utilities while Kanban is off", () => {
  it("keeps the default utilities above Home", () => {
    state.kanbanOff = true;
    render(<SidebarLayoutNavigation collapsed={false} inOffice={false} />);
    const row = screen.getByTestId("workspace-utilities");
    const home = screen.getByRole("link", { name: "Home" });
    expect(row.compareDocumentPosition(home) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it.each([true, false])(
    "honors the saved action row in the expanded sidebar and rail (visible %s)",
    (visible) => {
      state.kanbanOff = true;
      state.showWorkspaceUtilities = visible;
      const { rerender } = render(<SidebarLayoutNavigation collapsed={false} inOffice={false} />);
      expect(Boolean(screen.queryByTestId("workspace-utilities"))).toBe(visible);
      rerender(<SidebarLayoutNavigation collapsed inOffice={false} />);
      expect(Boolean(screen.queryByRole("button", { name: "Quick Chat" }))).toBe(visible);
      expect(screen.queryByTestId("workspace-utilities")).toBeNull();
    },
  );
});
describe("integration plugin layout wiring", () => {
  it("hides children with their parent while retaining the child choice", () => {
    projection.nodes.find((node) => node.destinationId === "integrations")!.visible = false;
    render(<SidebarLayoutNavigation collapsed={false} inOffice={false} />);
    expect(screen.queryByRole("link", { name: "YouTrack" })).toBeNull();
    expect(projection.nodes.find((node) => node.kind === "plugin")!.visible).toBe(true);
  });
  it("preserves standalone plugin access in Office mode", () => {
    render(<SidebarLayoutNavigation collapsed={false} inOffice />);
    expect(screen.getAllByRole("link", { name: "YouTrack" })).toHaveLength(1);
    expect(screen.queryByTestId("integration-body")).toBeNull();
  });
  // @covers AC-UI-SIDEBAR-CUSTOMIZATION-001.10
  it("renders a registered integration inside Integrations exactly once", () => {
    state.userSettings.sidebarFastActionsEnabled = false;
    render(<SidebarLayoutNavigation collapsed={false} inOffice={false} />);
    expect(
      within(screen.getByTestId("integration-body")).getByRole("link", { name: "YouTrack" }),
    ).toBeTruthy();
    expect(screen.getAllByRole("link", { name: "YouTrack" })).toHaveLength(1);
  });
});
