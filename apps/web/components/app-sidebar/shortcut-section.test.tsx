import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IconBrandGithub, IconList } from "@tabler/icons-react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import type { ProjectedSidebarNode, ProjectedShortcut } from "@/lib/sidebar/layout-projection";
import type { ShortcutActivity } from "@/hooks/domains/sidebar/use-shortcut-activity";

const QUICK_CHAT = "Quick Chat";
const QUICK_CHAT_RUNNING = "Quick Chat, agent working";
const QUICK_CHAT_NEW_RESPONSE = "Quick Chat, new response";

const sidebarState = vi.hoisted(() => ({
  workspaceId: "ws-1",
  kanbanOff: true,
  quickChat: { activity: null as "running" | "finished" | null, label: "Quick Chat" },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { workspaces: { activeId: string } }) => unknown) =>
    selector({ workspaces: { activeId: sidebarState.workspaceId } }),
}));
vi.mock("@/hooks/use-workspace-apps", () => ({ useKanbanOff: () => sidebarState.kanbanOff }));
vi.mock("@/components/quick-chat/use-quick-chat-activity", () => ({
  useQuickChatActivity: () => sidebarState.quickChat,
}));

import { ShortcutSection } from "./shortcut-section";
import { ShortcutAction } from "./shortcut-section-actions";

afterEach(() => {
  cleanup();
  sidebarState.kanbanOff = true;
  sidebarState.quickChat = { activity: null, label: "Quick Chat" };
});

const node: ProjectedSidebarNode = {
  id: "group-1",
  kind: "shortcuts",
  visible: true,
  name: "Pinned",
  label: "Pinned",
  icon: IconList,
  shortcuts: [
    {
      id: "github",
      target: { kind: "destination", id: "github" },
      label: "GitHub",
      icon: IconBrandGithub,
      href: "/github",
      source: "builtin",
      available: true,
    },
    {
      id: "canvas",
      target: { kind: "canvas", id: "canvas-1" },
      label: "Canvas",
      icon: IconList,
      href: "/canvases/canvas-1",
      source: "canvas",
      available: true,
    },
    {
      id: "automation",
      target: { kind: "automation", id: "automation-1" },
      label: "Nightly",
      icon: IconList,
      href: "/automations/automation-1",
      source: "automation",
      available: true,
    },
    {
      id: "plugin",
      target: { kind: "destination", id: "plugin:slack:home" },
      label: "Slack",
      icon: IconList,
      href: "/plugins/slack",
      source: "plugin",
      available: true,
    },
    {
      id: "terminal",
      target: { kind: "host_action", id: "quick_terminal" },
      label: "Quick terminal",
      icon: IconList,
      source: "host_action",
      available: true,
    },
  ],
};

const activity: ShortcutActivity = { state: "running", loading: false, error: false };

describe("ShortcutSection", () => {
  beforeEach(() => onActivateShortcutMock.mockReset());

  it("uses the compact text size shared by expanded sidebar sections", () => {
    render(
      <TooltipProvider>
        <ShortcutAction shortcut={node.shortcuts[0]} />
      </TooltipProvider>,
    );

    expect(screen.getByTestId("sidebar-shortcut-github").className).toContain("text-[13px]");
  });

  it("uses one ordered shortcut collection for header actions and expanded rows", () => {
    render(
      <ShortcutSection
        node={node}
        mobile
        getActivity={(id) => (id === "automation-1" ? activity : undefined)}
        onActivateShortcut={() => undefined}
      />,
    );

    expect(screen.getByRole("link", { name: "GitHub" }).getAttribute("href")).toBe("/github");
    expect(screen.getByRole("link", { name: "Canvas" }).getAttribute("href")).toBe(
      "/canvases/canvas-1",
    );
    expect(screen.getByRole("link", { name: "Nightly" }).getAttribute("href")).toBe(
      "/automations/automation-1",
    );

    fireEvent.click(screen.getByRole("button", { name: "Pinned" }));
    expect(screen.getByTestId("shortcut-section-rows").getAttribute("hidden")).toBeNull();
    expect(screen.getAllByText("Nightly").length).toBeGreaterThan(0);
  });

  it("keeps overflow and host actions reachable without turning the section into a link", () => {
    const onActivateShortcut = (shortcut: { id: string }) => {
      if (shortcut.id === "terminal") onActivateShortcutMock();
    };
    render(
      <ShortcutSection
        node={node}
        mobile
        getActivity={() => undefined}
        onActivateShortcut={onActivateShortcut}
      />,
    );

    const more = screen.getByRole("button", { name: "Show more actions" });
    fireEvent.pointerDown(more);
    expect(screen.getByRole("menuitem", { name: "Quick terminal" })).toBeTruthy();
    fireEvent.click(screen.getByRole("menuitem", { name: "Quick terminal" }));
    expect(onActivateShortcutMock).toHaveBeenCalledOnce();
  });

  it("describes running activity on the mobile section trigger", () => {
    render(
      <ShortcutSection
        node={node}
        mobile
        getActivity={(id) => (id === "automation-1" ? activity : undefined)}
      />,
    );

    const trigger = screen.getByRole("button", { name: "Pinned" });
    const descriptionId = trigger.getAttribute("aria-describedby");
    expect(descriptionId).toBeTruthy();
    expect(document.getElementById(descriptionId ?? "")?.textContent).toContain("Running");
  });
});

describe("ShortcutAction pinned Quick Chat activity", () => {
  const quickChatShortcut = (overrides: Partial<ProjectedShortcut> = {}): ProjectedShortcut => ({
    id: "chat",
    target: { kind: "host_action", id: "quick_chat" },
    label: QUICK_CHAT,
    icon: IconList,
    source: "host_action",
    available: true,
    ...overrides,
  });
  const renderAction = (shortcut: ProjectedShortcut, mobile = false) =>
    render(
      <TooltipProvider>
        <ShortcutAction shortcut={shortcut} mobile={mobile} />
      </TooltipProvider>,
    );

  beforeEach(() => {
    sidebarState.kanbanOff = true;
    sidebarState.quickChat = { activity: "running", label: QUICK_CHAT_RUNNING };
  });

  it.each([false, true])(
    "announces agent activity on the Quick Chat button (mobile %s)",
    (mobile) => {
      renderAction(quickChatShortcut(), mobile);
      expect(screen.getByRole("button", { name: QUICK_CHAT_RUNNING })).toBeTruthy();
    },
  );

  it("announces agent activity on a Quick Chat link", () => {
    renderAction(quickChatShortcut({ href: "/?quick-chat=1" }));
    expect(screen.getByRole("link", { name: QUICK_CHAT_RUNNING })).toBeTruthy();
  });

  it("announces new response activity on an unavailable Quick Chat shortcut", () => {
    sidebarState.quickChat = { activity: "finished", label: QUICK_CHAT_NEW_RESPONSE };
    renderAction(quickChatShortcut({ available: false }));
    expect(screen.getByLabelText(QUICK_CHAT_NEW_RESPONSE)).toBeTruthy();
  });

  it.each([
    { label: "Kanban is on", kanbanOff: false, activity: "running" as const },
    { label: "there is no activity", kanbanOff: true, activity: null },
  ])("keeps the shortcut label when $label", ({ kanbanOff, activity }) => {
    sidebarState.kanbanOff = kanbanOff;
    sidebarState.quickChat = { activity, label: QUICK_CHAT_RUNNING };
    renderAction(quickChatShortcut());
    expect(screen.getByRole("button", { name: QUICK_CHAT, exact: true })).toBeTruthy();
  });
});

const onActivateShortcutMock = vi.fn();
