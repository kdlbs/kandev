import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { Button } from "@kandev/ui/button";

import { SettingsConfirmDialog, SettingsDialog } from "./settings-dialog";

const mocks = vi.hoisted(() => ({ isMobile: false }));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: mocks.isMobile }),
}));

afterEach(() => {
  cleanup();
  mocks.isMobile = false;
});

describe("SettingsDialog", () => {
  it("keeps the form, scroll region, operation error, and footer in one shell", () => {
    const onSubmit = vi.fn((event: React.FormEvent<HTMLFormElement>) => event.preventDefault());
    render(
      <SettingsDialog
        open
        onOpenChange={vi.fn()}
        title="Create agent"
        description="Add a utility agent."
        onSubmit={onSubmit}
        error={<div role="alert">Could not create agent</div>}
        footer={<Button type="submit">Create agent</Button>}
      >
        <label>
          Name
          <input name="name" />
        </label>
      </SettingsDialog>,
    );

    const dialog = screen.getByRole("dialog");
    const body = screen.getByTestId("settings-dialog-body");
    const error = screen.getByRole("alert");
    const footer = screen.getByTestId("settings-dialog-footer");
    const form = dialog.querySelector("form");

    expect(dialog.textContent).toContain("Create agent");
    expect(form).not.toBeNull();
    expect(body.contains(error)).toBe(false);
    expect(footer.contains(error)).toBe(false);
    expect(body.compareDocumentPosition(error) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(error.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    fireEvent.submit(form!);
    expect(onSubmit).toHaveBeenCalledOnce();
  });

  it("uses a bottom sheet on phone layouts", () => {
    mocks.isMobile = true;
    render(
      <SettingsDialog
        open
        onOpenChange={vi.fn()}
        title="Create agent"
        footer={<Button type="button">Create agent</Button>}
      >
        <input aria-label="Name" />
      </SettingsDialog>,
    );

    const dialog = screen.getByRole("dialog");
    expect(dialog.getAttribute("data-testid")).toBe("settings-dialog-content");
    expect(dialog.className).toContain("max-h-[100dvh]");
    expect(screen.getByTestId("settings-dialog-footer").className).toContain("safe-area");
  });

  it("prefers a marked initial field over earlier controls", async () => {
    render(
      <SettingsDialog open onOpenChange={vi.fn()} title="Edit settings">
        <input aria-label="First field" />
        <input aria-label="Preferred field" data-settings-dialog-autofocus />
      </SettingsDialog>,
    );

    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByLabelText("Preferred field")),
    );
  });

  it("skips unselected tabs when choosing the initial field", async () => {
    render(
      <SettingsDialog open onOpenChange={vi.fn()} title="Edit source">
        <div role="tablist">
          <button type="button" role="tab" aria-selected="false">
            Inactive
          </button>
          <button type="button" role="tab" aria-selected="true">
            Active
          </button>
        </div>
        <input aria-label="Workspace" />
      </SettingsDialog>,
    );

    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Active" })),
    );
  });
});

describe("SettingsConfirmDialog", () => {
  function ConfirmationHarness({ onConfirm }: { onConfirm: () => Promise<boolean | void> }) {
    const [open, setOpen] = useState(true);
    return (
      <SettingsConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title="Delete profile?"
        itemName="Deep review"
        consequence="Workflow steps will use the workspace default."
        confirmLabel="Delete profile"
        destructive
        onConfirm={onConfirm}
      />
    );
  }

  it("keeps a failed confirmation open and closes only after success", async () => {
    const onConfirm = vi.fn().mockResolvedValueOnce(false).mockResolvedValueOnce(undefined);
    render(<ConfirmationHarness onConfirm={onConfirm} />);

    const confirm = screen.getByRole("button", { name: "Delete profile" });
    expect(screen.getByRole("alertdialog").textContent).toContain("Deep review");
    expect(screen.getByRole("alertdialog").textContent).toContain(
      "Workflow steps will use the workspace default.",
    );

    fireEvent.click(confirm);
    await waitFor(() => expect(onConfirm).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("alertdialog")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Delete profile" }));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(onConfirm).toHaveBeenCalledTimes(2);
  });

  it("keeps phone confirmations in a non-dismissible alert sheet", () => {
    mocks.isMobile = true;
    render(<ConfirmationHarness onConfirm={vi.fn().mockResolvedValue(undefined)} />);

    const alertDialog = screen.getByRole("alertdialog");
    expect(alertDialog.className).toContain("max-h-[100dvh]");
    expect(alertDialog.getAttribute("data-dismissible")).toBe("false");
  });

  function ConfirmationFocusHarness() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <Button type="button" onClick={() => setOpen(true)}>
          Open delete confirmation
        </Button>
        <SettingsConfirmDialog
          open={open}
          onOpenChange={setOpen}
          title="Delete profile?"
          description="This action cannot be undone."
          confirmLabel="Delete profile"
          destructive
          onConfirm={() => undefined}
        />
      </>
    );
  }

  it.each([false, true])(
    "returns focus to its opener after Cancel (phone=%s)",
    async (isMobile) => {
      mocks.isMobile = isMobile;
      render(<ConfirmationFocusHarness />);

      const opener = screen.getByRole("button", { name: "Open delete confirmation" });
      opener.focus();
      fireEvent.click(opener);
      const cancel = await screen.findByRole("button", { name: "Cancel" });
      await waitFor(() => expect(document.activeElement).toBe(cancel));

      fireEvent.click(cancel);
      if (isMobile) {
        await waitFor(() =>
          expect(
            screen.getByTestId("settings-confirm-dialog-content").getAttribute("data-state"),
          ).toBe("closed"),
        );
      } else {
        await waitFor(() =>
          expect(screen.queryByTestId("settings-confirm-dialog-content")).toBeNull(),
        );
      }
      await waitFor(() => expect(document.activeElement).toBe(opener));
    },
  );
});

describe("SettingsConfirmDialog while its action runs", () => {
  it("disables both actions and cannot be dismissed", async () => {
    let finish: () => void = () => {};
    const onOpenChange = vi.fn();
    render(
      <SettingsConfirmDialog
        open
        onOpenChange={onOpenChange}
        title="Delete watch?"
        confirmLabel="Delete"
        onConfirm={() => new Promise<void>((resolve) => (finish = resolve))}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));

    const cancel = screen.getByRole("button", { name: "Cancel" }) as HTMLButtonElement;
    await waitFor(() => expect(cancel.disabled).toBe(true));
    fireEvent.keyDown(screen.getByRole("alertdialog"), { key: "Escape" });
    expect(onOpenChange).not.toHaveBeenCalled();

    finish();
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });
});

describe("SettingsDialog keyboard on phones", () => {
  it("runs the single primary action on Enter unless the dialog opts out", () => {
    mocks.isMobile = true;
    const onDelete = vi.fn();
    const dialog = (enterConfirms: boolean) => (
      <SettingsDialog
        open
        onOpenChange={vi.fn()}
        title="Delete organization"
        enterConfirms={enterConfirms}
        footer={
          <Button type="button" variant="destructive" onClick={onDelete}>
            Delete
          </Button>
        }
      >
        <input aria-label="Slug" />
      </SettingsDialog>
    );
    const { rerender } = render(dialog(false));
    fireEvent.keyDown(screen.getByLabelText("Slug"), { key: "Enter" });
    expect(onDelete).not.toHaveBeenCalled();

    rerender(dialog(true));
    fireEvent.keyDown(screen.getByLabelText("Slug"), { key: "Enter" });
    expect(onDelete).toHaveBeenCalledOnce();
  });
});
