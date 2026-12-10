import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createTaskCreationReceipt, type TaskCreationReceipt } from "@/lib/task-creation-receipt";
import type { TaskCreateRecoveryView } from "./task-create-dialog-recovery";
import {
  TaskCreateDialogRecoveryFooter,
  TaskCreateDialogRecoveryPanel,
} from "./task-create-dialog-recovery-panel";

function receipt(overrides: Partial<TaskCreationReceipt> = {}): TaskCreationReceipt {
  return {
    ...createTaskCreationReceipt({
      scope: { userId: "user-1", workspaceId: "ws-1", draftId: "task" },
      payload: {
        workspace_id: "ws-1",
        workflow_id: "wf-1",
        title: "Incident task",
        description: "Task brief",
        state: "IN_PROGRESS",
        start_agent: true,
      } as Parameters<typeof createTaskCreationReceipt>[0]["payload"],
      runtimeId: "runtime-1",
    }),
    ...overrides,
  };
}

function recoveryView(overrides: Partial<TaskCreateRecoveryView> = {}): TaskCreateRecoveryView {
  return {
    receipt: receipt({ state: "unknown" }),
    busy: false,
    storageUnavailable: false,
    checkStatus: vi.fn(async () => undefined),
    retry: vi.fn(async () => undefined),
    openTask: vi.fn(async () => undefined),
    close: vi.fn(),
    beginDiscard: vi.fn(),
    cancelDiscard: vi.fn(),
    discard: vi.fn(),
    discardConfirming: false,
    canRetry: true,
    canOpen: false,
    canCheck: true,
    canDiscard: true,
    ...overrides,
  };
}

afterEach(cleanup);

describe("TaskCreateDialogRecoveryPanel discard confirmation", () => {
  it("keeps recovery without discarding when the confirmation is cancelled", () => {
    const recovery = recoveryView({ discardConfirming: true });
    render(<TaskCreateDialogRecoveryPanel recovery={recovery} />);

    expect(screen.getByTestId("task-create-recovery-status").textContent).toContain(
      "Discard the earlier submission?",
    );
    fireEvent.click(screen.getByTestId("task-create-recovery-discard-cancel"));
    expect(recovery.cancelDiscard).toHaveBeenCalledTimes(1);
    expect(recovery.discard).not.toHaveBeenCalled();
  });

  it("discards only when the confirmation is accepted", () => {
    const recovery = recoveryView({ discardConfirming: true });
    render(<TaskCreateDialogRecoveryPanel recovery={recovery} />);

    fireEvent.click(screen.getByTestId("task-create-recovery-discard-confirm"));
    expect(recovery.discard).toHaveBeenCalledTimes(1);
    expect(recovery.cancelDiscard).not.toHaveBeenCalled();
  });

  it("warns that the earlier submission may already have created a task", () => {
    render(<TaskCreateDialogRecoveryPanel recovery={recoveryView({ discardConfirming: true })} />);

    expect(screen.getByRole("alert").textContent).toContain(
      "It may already have created a task. A new submission can create a separate task.",
    );
  });

  it("warns that a known task remains when the receipt has a task ID", () => {
    render(
      <TaskCreateDialogRecoveryPanel
        recovery={recoveryView({
          discardConfirming: true,
          receipt: receipt({ state: "incomplete", taskId: "task-1" }),
        })}
      />,
    );

    expect(screen.getByRole("alert").textContent).toContain(
      "The earlier task stays in Kandev. A new submission creates a separate task.",
    );
  });
});

describe("TaskCreateDialogRecoveryFooter discard action", () => {
  it("opens the confirmation without discarding", () => {
    const recovery = recoveryView();
    render(<TaskCreateDialogRecoveryFooter recovery={recovery} />);

    fireEvent.click(screen.getByTestId("task-create-recovery-discard"));
    expect(recovery.beginDiscard).toHaveBeenCalledTimes(1);
    expect(recovery.discard).not.toHaveBeenCalled();
  });

  it("disables discard while a recovery operation is pending", () => {
    render(<TaskCreateDialogRecoveryFooter recovery={recoveryView({ busy: true })} />);

    expect((screen.getByTestId("task-create-recovery-discard") as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByTestId("task-create-recovery-check") as HTMLButtonElement).disabled).toBe(
      true,
    );
  });

  it("disables discard and other recovery actions during the confirmation", () => {
    render(<TaskCreateDialogRecoveryFooter recovery={recoveryView({ discardConfirming: true })} />);

    expect((screen.getByTestId("task-create-recovery-discard") as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByTestId("task-create-recovery-retry") as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByTestId("task-create-recovery-check") as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByTestId("task-create-recovery-close") as HTMLButtonElement).disabled).toBe(
      false,
    );
  });
});
