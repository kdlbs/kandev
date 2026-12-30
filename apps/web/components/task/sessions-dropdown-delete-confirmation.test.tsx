import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DropdownMenu, DropdownMenuContent, DropdownMenuTrigger } from "@kandev/ui/dropdown-menu";
import { DropdownSessionDeleteConfirmation } from "./sessions-dropdown-delete-confirmation";

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false }),
}));

afterEach(cleanup);

function renderConfirmation() {
  const onClose = vi.fn();
  const onConfirm = vi.fn();
  render(
    <DropdownSessionDeleteConfirmation
      session={{ id: "s1", state: "RUNNING" } as never}
      agentLabel="Sol"
      isPrimary={false}
      isOnlySession={false}
      onClose={onClose}
      onConfirm={onConfirm}
    />,
  );
  return { onClose, onConfirm };
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
describe("DropdownSessionDeleteConfirmation", () => {
  it("focuses Cancel, explains the stop and deletes nothing when cancelled", () => {
    const { onClose, onConfirm } = renderConfirmation();
    const group = screen.getByTestId("dropdown-session-delete-confirmation-s1");
    expect(group.textContent).toContain("The agent is still working. It will be stopped first.");
    const cancel = screen.getByRole("button", { name: "Cancel" });
    expect(document.activeElement).toBe(cancel);
    fireEvent.click(cancel);
    expect(onClose).toHaveBeenCalledOnce();
    expect(onConfirm).not.toHaveBeenCalled();
  });

  it("deletes once after confirmation", async () => {
    const { onConfirm } = renderConfirmation();
    fireEvent.click(screen.getByRole("button", { name: /Delete/ }));
    await vi.waitFor(() => expect(onConfirm).toHaveBeenCalledOnce());
  });

  it("keeps Tab and arrow keys inside the confirmation when it opens in a menu", () => {
    render(
      <DropdownMenu open>
        <DropdownMenuTrigger>Open</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownSessionDeleteConfirmation
            session={{ id: "s1", state: "RUNNING" } as never}
            agentLabel="Sol"
            isPrimary={false}
            isOnlySession={false}
            onClose={vi.fn()}
            onConfirm={vi.fn()}
          />
        </DropdownMenuContent>
      </DropdownMenu>,
    );
    const cancel = screen.getByRole("button", { name: "Cancel" });
    // fireEvent returns false when the menu calls preventDefault on the key.
    expect(fireEvent.keyDown(cancel, { key: "Tab" })).toBe(true);
    expect(fireEvent.keyDown(cancel, { key: "ArrowDown" })).toBe(true);
  });
});
