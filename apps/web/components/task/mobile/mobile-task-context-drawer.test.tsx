import type { ComponentProps, HTMLAttributes, ReactNode } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MobileTaskContextDrawer } from "./mobile-task-context-drawer";

vi.mock("@kandev/ui/drawer", () => ({
  Drawer: ({ children, open }: { children: ReactNode; open: boolean }) =>
    open ? <div>{children}</div> : null,
  DrawerContent: ({ children, ...props }: HTMLAttributes<HTMLDivElement>) => (
    <div {...props}>{children}</div>
  ),
  DrawerHeader: ({ children }: { children: ReactNode }) => <header>{children}</header>,
  DrawerTitle: ({ children }: { children: ReactNode }) => <h2>{children}</h2>,
}));
vi.mock("@/components/confirmation/mobile-confirmation-host", () => ({
  MobileConfirmationHost: ({
    children,
    open,
  }: {
    children: (props: { contentProps: object }) => ReactNode;
    open: boolean;
  }) => (open ? children({ contentProps: {} }) : null),
  MobileConfirmationHostBody: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock("./mobile-sessions-section", () => ({
  MobileSessionsList: () => <div data-testid="context-sessions" />,
}));

function renderContext(overrides: Partial<ComponentProps<typeof MobileTaskContextDrawer>> = {}) {
  const props: ComponentProps<typeof MobileTaskContextDrawer> = {
    open: true,
    onOpenChange: vi.fn(),
    triggerRef: { current: document.createElement("button") },
    taskId: "task-1",
    taskTitle: "Backup failure",
    workflowStepTitle: "Review",
    sessionId: "session-1",
    activePanel: "chat",
    changesCount: 0,
    hasReview: false,
    hasSession: true,
    onSelectPanel: vi.fn(),
    onSwitchTask: vi.fn(),
    onOpenTaskActions: vi.fn(),
    onOpenAppMenu: vi.fn(),
    ...overrides,
  };
  return { props, ...render(<MobileTaskContextDrawer {...props} />) };
}

describe("mobile task context drawer", () => {
  afterEach(cleanup);

  it("keeps the task context and session list above quick and expanded views", () => {
    renderContext();
    expect(screen.getByText("Backup failure")).toBeTruthy();
    expect(screen.getByTestId("context-sessions")).toBeTruthy();
    expect(screen.getByTestId("mobile-context-view-chat")).toBeTruthy();
    expect(screen.queryByTestId("mobile-context-view-plan")).toBeNull();

    fireEvent.click(screen.getByTestId("mobile-context-more-views"));
    expect(screen.getByTestId("mobile-context-view-plan")).toBeTruthy();
    expect(screen.getByTestId("mobile-context-view-environment")).toBeTruthy();
  });

  it("closes before selecting a view or opening task actions", () => {
    const { props } = renderContext();
    fireEvent.click(screen.getByTestId("mobile-context-view-files"));
    expect(props.onOpenChange).toHaveBeenCalledWith(false);
    expect(props.onSelectPanel).toHaveBeenCalledWith("files");

    fireEvent.click(screen.getByTestId("mobile-context-task-actions"));
    expect(props.onOpenChange).toHaveBeenCalledTimes(2);
    expect(props.onOpenTaskActions).toHaveBeenCalledOnce();
  });
});
