import { cleanup, render, screen } from "@testing-library/react";
import { IconHome } from "@tabler/icons-react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProjectedSidebarNode } from "@/lib/sidebar/layout-projection";
import { MobilePluginRow } from "./mobile-sidebar-layout-navigation";

let pathname = "/";

vi.mock("@/lib/routing/client-router", () => ({
  usePathname: () => pathname,
}));

const PAGE_ID = "plugin:kandev-card-page:chat-1";
const PAGE_NODE = {
  id: PAGE_ID,
  kind: "plugin",
  visible: true,
  destinationId: PAGE_ID,
  pluginItemId: "chat-1",
  label: "Task board",
  icon: IconHome,
  shortcuts: [],
  available: true,
} satisfies ProjectedSidebarNode;

afterEach(() => {
  cleanup();
  pathname = "/";
});

describe("MobilePluginRow", () => {
  it("marks the active card-page row as the current page", () => {
    pathname = "/pages/chat-1";
    render(<MobilePluginRow node={PAGE_NODE} href="/pages/chat-1" onNavigate={() => {}} />);

    const row = screen.getByTestId("mobile-plugin-nav-item-chat-1");
    expect(row.getAttribute("aria-current")).toBe("page");
  });

  it("leaves an installed plugin's row as it was", () => {
    pathname = "/reports";
    const node = { ...PAGE_NODE, destinationId: "plugin:reports:main", pluginItemId: "main" };
    render(<MobilePluginRow node={node} href="/reports" onNavigate={() => {}} />);

    const row = screen.getByTestId("mobile-plugin-nav-item-main");
    expect(row.getAttribute("aria-current")).toBeNull();
    expect(row.className).not.toContain("bg-primary/10");
  });
});
