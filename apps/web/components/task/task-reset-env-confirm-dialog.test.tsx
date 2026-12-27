import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { TaskResetEnvConfirmDialog } from "./task-reset-env-confirm-dialog";

afterEach(cleanup);

const CONFIRM_ID = "reset-env-confirm";

describe("TaskResetEnvConfirmDialog", () => {
  it("renders structured warning copy through one left-aligned description", () => {
    render(
      <TaskResetEnvConfirmDialog open onOpenChange={vi.fn()} hasWorktreePath onConfirm={vi.fn()} />,
    );

    const dialog = screen.getByRole("alertdialog", { name: "Reset environment?" });
    const description = dialog.querySelector('[data-slot="alert-dialog-description"]');
    expect(description).not.toBeNull();
    expect(description?.id).toBe(dialog.getAttribute("aria-describedby"));
    expect(description?.classList.contains("min-w-0")).toBe(true);
    expect(description?.classList.contains("text-left")).toBe(true);
    expect(description?.querySelectorAll("p")).toHaveLength(2);
    expect(description?.textContent).toContain("Any uncommitted or unpushed changes");
  });

  it("requires acknowledgment and passes the push-branch choice to confirmation", () => {
    const onConfirm = vi.fn();
    render(
      <TaskResetEnvConfirmDialog
        open
        onOpenChange={vi.fn()}
        hasWorktreePath
        onConfirm={onConfirm}
      />,
    );

    const confirm = screen.getByTestId(CONFIRM_ID) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);

    fireEvent.click(
      screen.getByRole("checkbox", {
        name: /push the current branch to its remote before resetting/i,
      }),
    );
    fireEvent.click(
      screen.getByRole("checkbox", {
        name: /I understand any uncommitted changes will be lost/i,
      }),
    );

    expect(confirm.disabled).toBe(false);
    fireEvent.click(confirm);
    expect(onConfirm).toHaveBeenCalledWith({ pushBranch: true });
  });

  it("starts every opening unacknowledged after its parent closes it", () => {
    const props = { onOpenChange: vi.fn(), hasWorktreePath: true, onConfirm: vi.fn() };
    const { rerender } = render(<TaskResetEnvConfirmDialog open {...props} />);
    for (const checkbox of screen.getAllByRole("checkbox")) fireEvent.click(checkbox);
    expect((screen.getByTestId(CONFIRM_ID) as HTMLButtonElement).disabled).toBe(false);

    rerender(<TaskResetEnvConfirmDialog open={false} {...props} />);
    rerender(<TaskResetEnvConfirmDialog open {...props} />);

    for (const checkbox of screen.getAllByRole("checkbox")) {
      expect(checkbox.getAttribute("aria-checked")).toBe("false");
    }
    expect((screen.getByTestId(CONFIRM_ID) as HTMLButtonElement).disabled).toBe(true);
  });

  it("locks both choices and confirmation while resetting", () => {
    render(
      <TaskResetEnvConfirmDialog
        open
        onOpenChange={vi.fn()}
        hasWorktreePath
        isResetting
        onConfirm={vi.fn()}
      />,
    );

    for (const checkbox of screen.getAllByRole("checkbox")) {
      expect((checkbox as HTMLButtonElement).disabled).toBe(true);
    }
    expect((screen.getByTestId(CONFIRM_ID) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("TaskResetEnvConfirmDialog with known git status", () => {
  it("names uncommitted files and hides the push option when nothing can be pushed", () => {
    const onConfirm = vi.fn();
    render(
      <TaskResetEnvConfirmDialog
        open
        onOpenChange={vi.fn()}
        hasWorktreePath
        gitSummary={{ uncommittedFiles: 3, hasCommitsToPush: false }}
        onConfirm={onConfirm}
      />,
    );

    expect(screen.getByTestId("reset-env-uncommitted").textContent).toContain(
      "3 uncommitted files",
    );
    expect(screen.queryByRole("checkbox", { name: /push the current branch/i })).toBeNull();
    fireEvent.click(screen.getByRole("checkbox", { name: /I understand/i }));
    fireEvent.click(screen.getByTestId(CONFIRM_ID));
    expect(onConfirm).toHaveBeenCalledWith({ pushBranch: false });
  });

  it("drops the loss warning for a clean workspace and keeps push for unpushed commits", () => {
    render(
      <TaskResetEnvConfirmDialog
        open
        onOpenChange={vi.fn()}
        hasWorktreePath
        gitSummary={{ uncommittedFiles: 0, hasCommitsToPush: true }}
        onConfirm={vi.fn()}
      />,
    );

    expect(screen.queryByTestId("reset-env-uncommitted")).toBeNull();
    expect(screen.queryByText(/Any uncommitted or unpushed changes/)).toBeNull();
    expect(screen.getByRole("checkbox", { name: /push the current branch/i })).toBeTruthy();
  });
});
