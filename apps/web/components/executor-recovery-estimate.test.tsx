import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { RecoveryEstimate } from "@/lib/types/http";

const RESOURCE_LIFETIME_COPY = "Files stay until the workspace is removed";
const JOURNALED_OUTPUT_COPY = "Missed messages can be restored";
const DISCLOSURE_BUTTON_LABEL = "View recovery estimates";
const RECOVERY_ESTIMATE_TEST_ID = "executor-recovery-estimate";

const touchDrawer = vi.hoisted(() => ({ enabled: false }));
const drawerState = vi.hoisted(() => ({
  open: false,
  onOpenChange: undefined as ((open: boolean) => void) | undefined,
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => touchDrawer.enabled,
}));

vi.mock("@kandev/ui/drawer", async () => {
  const React = await import("react");
  return {
    Drawer: ({
      children,
      open,
      onOpenChange,
    }: {
      children: React.ReactNode;
      open: boolean;
      onOpenChange: (open: boolean) => void;
    }) => {
      drawerState.open = open;
      drawerState.onOpenChange = onOpenChange;
      return <>{children}</>;
    },
    DrawerNested: ({
      children,
      open,
      onOpenChange,
    }: {
      children: React.ReactNode;
      open: boolean;
      onOpenChange: (open: boolean) => void;
    }) => {
      drawerState.open = open;
      drawerState.onOpenChange = onOpenChange;
      return <>{children}</>;
    },
    DrawerTrigger: ({ children }: { children: React.ReactElement }) =>
      React.cloneElement(children, {
        onClick: () => drawerState.onOpenChange?.(!drawerState.open),
      } as React.HTMLAttributes<HTMLElement>),
    DrawerContent: ({ children }: { children: React.ReactNode }) =>
      drawerState.open ? <div role="dialog">{children}</div> : null,
    DrawerHeader: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
    DrawerTitle: ({ children }: { children: React.ReactNode }) => <h2>{children}</h2>,
    DrawerDescription: ({ children }: { children: React.ReactNode }) => <p>{children}</p>,
  };
});

import {
  ExecutorRecoveryEstimate,
  ExecutorRecoveryEstimateInfo,
} from "./executor-recovery-estimate";

afterEach(() => {
  cleanup();
  touchDrawer.enabled = false;
  drawerState.open = false;
  drawerState.onOpenChange = undefined;
});

const JOURNALED: RecoveryEstimate = {
  workspace_lifetime: "resource",
  output_recovery: "journaled",
  offline_cancellation: "supported",
};

describe("ExecutorRecoveryEstimate", () => {
  it("shows the workspace lifetime and output recovery as a single pair", () => {
    render(<ExecutorRecoveryEstimate estimate={JOURNALED} />);

    expect(screen.getByTestId(RECOVERY_ESTIMATE_TEST_ID).textContent).toContain(
      RESOURCE_LIFETIME_COPY,
    );
    expect(screen.getByTestId(RECOVERY_ESTIMATE_TEST_ID).textContent).toContain(
      JOURNALED_OUTPUT_COPY,
    );
    expect(screen.getAllByTestId(RECOVERY_ESTIMATE_TEST_ID)).toHaveLength(1);
  });
});

describe("ExecutorRecoveryEstimateInfo", () => {
  it("opens estimates on desktop click and dismisses them with Escape", async () => {
    render(
      <TooltipProvider>
        <ExecutorRecoveryEstimateInfo estimate={JOURNALED} />
      </TooltipProvider>,
    );
    const trigger = screen.getByRole("button", { name: DISCLOSURE_BUTTON_LABEL });
    fireEvent.click(trigger);
    expect((await screen.findByRole("tooltip")).textContent).toContain(JOURNALED_OUTPUT_COPY);
    fireEvent.keyDown(trigger, { key: "Escape" });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("keeps Enter activation inside the disclosure button", () => {
    const parentKeyDown = vi.fn();
    render(
      <TooltipProvider>
        <div onKeyDown={parentKeyDown}>
          <ExecutorRecoveryEstimateInfo estimate={JOURNALED} />
        </div>
      </TooltipProvider>,
    );

    fireEvent.keyDown(screen.getByRole("button", { name: DISCLOSURE_BUTTON_LABEL }), {
      key: "Enter",
    });

    expect(parentKeyDown).not.toHaveBeenCalled();
  });

  it("includes the profile name in the row disclosure label", () => {
    render(
      <TooltipProvider>
        <ExecutorRecoveryEstimateInfo estimate={JOURNALED} profileName="Journaled Sprites" />
      </TooltipProvider>,
    );

    expect(
      screen.getByRole("button", { name: "View recovery estimates for Journaled Sprites" }),
    ).toBeTruthy();
  });

  it("opens the estimate pair in a touch sheet", () => {
    touchDrawer.enabled = true;
    render(<ExecutorRecoveryEstimateInfo estimate={JOURNALED} />);

    const trigger = screen.getByRole("button", { name: "View recovery estimates" });
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(trigger);

    expect(screen.getByRole("dialog").textContent).toContain("Recovery estimates");
    expect(screen.getByTestId(RECOVERY_ESTIMATE_TEST_ID).textContent).toContain(
      RESOURCE_LIFETIME_COPY,
    );
    expect(screen.getByTestId(RECOVERY_ESTIMATE_TEST_ID).textContent).toContain(
      JOURNALED_OUTPUT_COPY,
    );
  });

  it("does not offer a disclosure without an estimate", () => {
    render(<ExecutorRecoveryEstimateInfo estimate={null} />);

    expect(screen.queryByRole("button", { name: "View recovery estimates" })).toBeNull();
    expect(screen.queryByTestId(RECOVERY_ESTIMATE_TEST_ID)).toBeNull();
  });
});
