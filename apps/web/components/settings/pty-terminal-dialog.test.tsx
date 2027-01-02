import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PtyTerminalDialog } from "./pty-terminal-dialog";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@kandev/ui/dialog", () => {
  const Content = ({ children }: { children: ReactNode }) => <div>{children}</div>;
  return {
    Dialog: ({ open, children }: { open: boolean; children: ReactNode }) =>
      open ? <div>{children}</div> : null,
    DialogContent: Content,
    DialogHeader: Content,
    DialogTitle: Content,
    DialogDescription: Content,
    DialogFooter: Content,
    DialogClose: ({ children }: { children: ReactNode }) => <>{children}</>,
  };
});

vi.mock("./pty-terminal-view", () => ({
  PtyTerminalView: () => <div data-testid="pty-terminal-view" />,
}));

afterEach(cleanup);

function deferred() {
  let resolve!: () => void;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function renderDialog(onOpenChange: (open: boolean) => void, onDone: () => Promise<void>) {
  return render(
    <PtyTerminalDialog
      open
      onOpenChange={onOpenChange}
      title="Sign in"
      doneLabel="Check sign-in"
      startSession={vi.fn()}
      onDone={onDone}
    />,
  );
}

describe("PtyTerminalDialog completion", () => {
  it("announces the pending sign-in check without changing the button name", async () => {
    const pending = deferred();
    const onOpenChange = vi.fn();
    renderDialog(onOpenChange, () => pending.promise);

    fireEvent.click(screen.getByTestId("pty-done"));

    expect(screen.getByRole("status").textContent).toBe("agents:hostSetupChecking");
    expect(screen.getByTestId("pty-done").textContent).toContain("Check sign-in");

    await act(async () => {
      pending.resolve();
    });
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
  });

  it("does not close a newer opening when an earlier completion resolves", async () => {
    const pending = deferred();
    const onOpenChange = vi.fn();
    const page = renderDialog(onOpenChange, () => pending.promise);

    fireEvent.click(screen.getByTestId("pty-done"));
    page.rerender(
      <PtyTerminalDialog
        open={false}
        onOpenChange={onOpenChange}
        title="Sign in"
        doneLabel="Check sign-in"
        startSession={vi.fn()}
        onDone={() => pending.promise}
      />,
    );
    page.rerender(
      <PtyTerminalDialog
        open
        onOpenChange={onOpenChange}
        title="Sign in"
        doneLabel="Check sign-in"
        startSession={vi.fn()}
        onDone={() => pending.promise}
      />,
    );

    expect((screen.getByTestId("pty-done") as HTMLButtonElement).disabled).toBe(false);
    await act(async () => {
      pending.resolve();
    });
    expect(onOpenChange).not.toHaveBeenCalledWith(false);
  });
});
