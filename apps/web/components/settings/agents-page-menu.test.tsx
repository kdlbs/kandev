import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { createRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AgentsPageMenu, type AgentsPageMenuProps } from "./agents-page-menu";

const menuMock = vi.hoisted(() => ({
  onCloseAutoFocus: undefined as ((event: Event) => void) | undefined,
}));

vi.mock("@kandev/ui/dropdown-menu", () => ({
  DropdownMenu: ({ children }: { children?: ReactNode }) => <div>{children}</div>,
  DropdownMenuTrigger: ({ children }: { children?: ReactNode }) => <>{children}</>,
  DropdownMenuContent: ({
    children,
    onCloseAutoFocus,
  }: {
    children?: ReactNode;
    onCloseAutoFocus?: (event: Event) => void;
  }) => {
    menuMock.onCloseAutoFocus = onCloseAutoFocus;
    return <div role="menu">{children}</div>;
  },
  DropdownMenuItem: ({
    children,
    onSelect,
    disabled,
    "data-testid": testId,
  }: {
    children?: ReactNode;
    onSelect?: () => void;
    disabled?: boolean;
    "data-testid"?: string;
  }) => (
    <button
      type="button"
      role="menuitem"
      disabled={disabled}
      data-testid={testId}
      onClick={onSelect}
    >
      {children}
    </button>
  ),
}));

const RUNTIME_UPDATES_ITEM = "runtime-updates-button";
const OPTIONS_ITEM = "agent-options-trigger";
const SHELL_ITEM = "open-host-shell";
const RESCAN_ITEM = "rescan-agents-button";
const CUSTOM_AGENT_ITEM = "new-agent-button";

function props(overrides: Partial<AgentsPageMenuProps> = {}): AgentsPageMenuProps {
  return {
    canManage: true,
    rescanning: false,
    runtimeUpdateCount: 0,
    triggerRef: createRef<HTMLButtonElement>(),
    onOpenRuntimeUpdates: vi.fn(),
    onOpenOptions: vi.fn(),
    onOpenShell: vi.fn(),
    onRescan: vi.fn(),
    onOpenCustomAgent: vi.fn(),
    ...overrides,
  };
}

function closeMenu() {
  const preventDefault = vi.fn();
  menuMock.onCloseAutoFocus?.({ preventDefault } as unknown as Event);
  return preventDefault;
}

afterEach(() => {
  cleanup();
  menuMock.onCloseAutoFocus = undefined;
});

describe("AgentsPageMenu", () => {
  it("shows the update count on the menu button and in its accessible name", () => {
    render(<AgentsPageMenu {...props({ runtimeUpdateCount: 2 })} />);

    const trigger = screen.getByTestId("agents-page-menu-trigger");
    expect(trigger.getAttribute("aria-label")).toBe("Agents menu, 2 updates available");
    expect(screen.getByTestId("runtime-updates-count").textContent).toBe("2");
    expect(screen.getByTestId("runtime-updates-item-count").textContent).toBe("2");
  });

  it("hides the update count and uses the plain label at zero", () => {
    render(<AgentsPageMenu {...props({ runtimeUpdateCount: 0 })} />);

    const trigger = screen.getByTestId("agents-page-menu-trigger");
    expect(trigger.getAttribute("aria-label")).toBe("Agents menu");
    expect(screen.queryByTestId("runtime-updates-count")).toBeNull();
    expect(screen.queryByTestId("runtime-updates-item-count")).toBeNull();
  });

  it("offers every page action to an administrator and hides Add custom agent from a member", () => {
    const { rerender } = render(<AgentsPageMenu {...props()} />);
    expect(screen.getAllByRole("menuitem").map((item) => item.getAttribute("data-testid"))).toEqual(
      [RUNTIME_UPDATES_ITEM, OPTIONS_ITEM, SHELL_ITEM, RESCAN_ITEM, CUSTOM_AGENT_ITEM],
    );

    rerender(<AgentsPageMenu {...props({ canManage: false })} />);
    expect(screen.getAllByRole("menuitem").map((item) => item.getAttribute("data-testid"))).toEqual(
      [RUNTIME_UPDATES_ITEM, OPTIONS_ITEM, SHELL_ITEM, RESCAN_ITEM],
    );
  });

  it.each([
    [RUNTIME_UPDATES_ITEM, "onOpenRuntimeUpdates"],
    [OPTIONS_ITEM, "onOpenOptions"],
    [SHELL_ITEM, "onOpenShell"],
    [CUSTOM_AGENT_ITEM, "onOpenCustomAgent"],
  ] as const)(
    "opens %s only after its menu closes and suppresses focus restore",
    (testId, prop) => {
      const handlers = props();
      render(<AgentsPageMenu {...handlers} />);

      fireEvent.click(screen.getByTestId(testId));
      expect(handlers[prop]).not.toHaveBeenCalled();

      expect(closeMenu()).toHaveBeenCalled();
      expect(handlers[prop]).toHaveBeenCalledTimes(1);
      if (testId === RUNTIME_UPDATES_ITEM) {
        expect(handlers.onOpenRuntimeUpdates).toHaveBeenCalledWith(
          screen.getByTestId("agents-page-menu-trigger"),
        );
      }

      // A second close without a pending selection leaves focus restoration alone.
      expect(closeMenu()).not.toHaveBeenCalled();
      expect(handlers[prop]).toHaveBeenCalledTimes(1);
    },
  );

  it("runs Rescan immediately and lets the menu restore focus", () => {
    const handlers = props();
    render(<AgentsPageMenu {...handlers} />);

    fireEvent.click(screen.getByTestId(RESCAN_ITEM));
    expect(handlers.onRescan).toHaveBeenCalledTimes(1);
    expect(closeMenu()).not.toHaveBeenCalled();
  });

  it("disables Rescan while rescanning", () => {
    render(<AgentsPageMenu {...props({ rescanning: true })} />);
    expect((screen.getByTestId(RESCAN_ITEM) as HTMLButtonElement).disabled).toBe(true);
  });
});
