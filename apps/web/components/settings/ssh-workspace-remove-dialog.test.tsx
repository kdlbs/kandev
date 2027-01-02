import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SSHWorkspaceRemoveDialog } from "./ssh-workspace-remove-dialog";
import type { SSHWorkspace } from "@/lib/types/http-ssh";

afterEach(cleanup);

const row = { root: "/work", name: "old-task", state: "archived" } as SSHWorkspace;

describe("SSHWorkspaceRemoveDialog", () => {
  it("does not remove the directory when Enter is pressed on Cancel", () => {
    const onConfirm = vi.fn();
    render(
      <SSHWorkspaceRemoveDialog
        row={row}
        executorName="vm"
        onClose={vi.fn()}
        onConfirm={onConfirm}
      />,
    );

    const cancel = document.querySelector('[data-testid="settings-dialog-footer"] button');
    fireEvent.keyDown(cancel!, { key: "Enter" });

    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("ssh-workspace-remove-confirm"));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});
