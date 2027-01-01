import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useInboxListKeys } from "./use-inbox-list-keys";

afterEach(cleanup);

function KeyList({
  rows,
  disabledSnoozeKey,
  onSnooze,
}: {
  rows: string[];
  disabledSnoozeKey?: string;
  onSnooze?: (rowKey: string) => void;
}) {
  const keys = useInboxListKeys(rows);
  return (
    <div
      ref={keys.listRef}
      onFocusCapture={keys.onFocusCapture}
      onBlurCapture={keys.onBlurCapture}
      onKeyDown={keys.onKeyDown}
      data-testid="list"
    >
      {rows.map((rowKey) => (
        <div
          key={rowKey}
          data-inbox-row=""
          data-inbox-row-key={rowKey}
          tabIndex={keys.focusedKey === rowKey ? 0 : -1}
          role="group"
          aria-label={`Row ${rowKey}`}
        >
          <button data-inbox-main-action="" aria-label={`Main ${rowKey}`}>
            Main
          </button>
          <button data-inbox-enter-focus="" aria-label={`Choice ${rowKey}`}>
            Choice
          </button>
          <button data-inbox-open-task="" aria-label={`Open ${rowKey}`}>
            Open
          </button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                disabled={disabledSnoozeKey === rowKey}
                data-inbox-snooze-trigger=""
                aria-label={`Snooze ${rowKey}`}
              >
                Snooze
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem onSelect={() => onSnooze?.(rowKey)}>1 hour</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <input aria-label={`Text ${rowKey}`} />
        </div>
      ))}
    </div>
  );
}

describe("useInboxListKeys row actions", () => {
  it("moves between rows, activates main and open actions, and opens the snooze menu", async () => {
    const main = vi.fn();
    const opened = vi.fn();
    render(
      <div>
        <KeyList rows={["one", "two"]} />
      </div>,
    );
    screen.getByRole("button", { name: "Main two" }).onclick = main;
    screen.getByRole("button", { name: "Open two" }).onclick = opened;
    const second = screen.getByRole("group", { name: "Row two" });
    screen.getByLabelText("Row one").focus();
    fireEvent.keyDown(screen.getByLabelText("Row one"), { key: "j" });
    expect(document.activeElement).toBe(second);
    fireEvent.keyDown(second, { key: "ArrowUp" });
    expect(document.activeElement).toBe(screen.getByLabelText("Row one"));
    fireEvent.keyDown(screen.getByLabelText("Row one"), { key: "ArrowDown" });
    const enter = new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true });
    second.dispatchEvent(enter);
    expect(enter.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Choice two" }));
    expect(main).not.toHaveBeenCalled();
    second.focus();
    fireEvent.keyDown(second, { key: "o" });
    fireEvent.keyDown(second, { key: "s" });
    expect(opened).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole("menu")).not.toBeNull();
  });

  it("ignores repeated row action keydowns", () => {
    const main = vi.fn();
    const opened = vi.fn();
    render(<KeyList rows={["one"]} />);
    const row = screen.getByLabelText("Row one");
    screen.getByRole("button", { name: "Main one" }).onclick = main;
    screen.getByRole("button", { name: "Open one" }).onclick = opened;

    fireEvent.keyDown(row, { key: "Enter", repeat: true });
    fireEvent.keyDown(row, { key: "o", repeat: true });

    expect(main).not.toHaveBeenCalled();
    expect(opened).not.toHaveBeenCalled();
  });
});

describe("useInboxListKeys focus recovery", () => {
  it("keeps one row tabbable after an inactive list refresh removes the focused row", () => {
    const view = render(<KeyList rows={["one", "two"]} />);
    view.rerender(<KeyList rows={["two"]} />);

    expect(screen.getByLabelText("Row two").getAttribute("tabindex")).toBe("0");
  });

  // @covers AC-UI-INBOX-TRIAGE-004.5
  it("returns focus to the next row after a snoozed row leaves", async () => {
    let finishSnooze: (() => void) | null = null;
    function StatefulKeyList() {
      const [rows, setRows] = useState(["one", "two"]);
      const [disabledSnoozeKey, setDisabledSnoozeKey] = useState<string>();
      return (
        <KeyList
          rows={rows}
          disabledSnoozeKey={disabledSnoozeKey}
          onSnooze={(rowKey) => {
            setDisabledSnoozeKey(rowKey);
            finishSnooze = () => setRows((current) => current.filter((key) => key !== rowKey));
          }}
        />
      );
    }

    render(<StatefulKeyList />);
    const removedRow = screen.getByLabelText("Row two");
    removedRow.focus();
    fireEvent.keyDown(removedRow, { key: "s" });
    expect(await screen.findByRole("menu")).not.toBeNull();
    fireEvent.click(screen.getByRole("menuitem", { name: "1 hour" }));
    const trigger = screen.getByRole("button", { name: "Snooze two" }) as HTMLButtonElement;
    await waitFor(() => expect(trigger.disabled).toBe(true));
    removedRow.focus();
    fireEvent.keyDown(removedRow, { key: "s" });
    expect(screen.queryByRole("menu")).toBeNull();

    await act(async () => finishSnooze?.());
    await waitFor(() => expect(screen.queryByLabelText("Row two")).toBeNull());
    expect(document.activeElement).toBe(screen.getByLabelText("Row one"));
  });

  it("moves focus to the next surviving row, or the previous row at the end", () => {
    const view = render(<KeyList rows={["one", "two", "three"]} />);
    screen.getByLabelText("Row two").focus();
    view.rerender(<KeyList rows={["one", "three"]} />);
    expect(document.activeElement).toBe(screen.getByLabelText("Row three"));
    screen.getByLabelText("Row three").focus();
    view.rerender(<KeyList rows={["one"]} />);
    expect(document.activeElement).toBe(screen.getByLabelText("Row one"));
  });
});

describe("useInboxListKeys typing", () => {
  it("leaves typing and open overlays alone", async () => {
    const main = vi.fn();
    render(
      <div>
        <KeyList rows={["one", "two"]} />
      </div>,
    );
    screen.getByRole("button", { name: "Main one" }).onclick = main;
    const input = screen.getByRole("textbox", { name: "Text one" });
    input.focus();
    const typing = new KeyboardEvent("keydown", { key: "j", bubbles: true, cancelable: true });
    input.dispatchEvent(typing);
    expect(typing.defaultPrevented).toBe(false);
    expect(main).not.toHaveBeenCalled();

    const menu = document.createElement("div");
    menu.setAttribute("role", "menu");
    menu.dataset.state = "open";
    document.body.append(menu);
    const overlayKey = new KeyboardEvent("keydown", { key: "j", bubbles: true, cancelable: true });
    await act(async () => screen.getByLabelText("Row one").dispatchEvent(overlayKey));
    expect(overlayKey.defaultPrevented).toBe(false);
    expect(document.activeElement).toBe(input);
    menu.remove();
  });
});
