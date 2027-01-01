import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useInboxListKeys } from "./use-inbox-list-keys";

afterEach(cleanup);

function KeyList({ rows }: { rows: string[] }) {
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
          <button data-inbox-snooze-trigger="" aria-label={`Snooze ${rowKey}`}>
            Snooze
          </button>
          <input aria-label={`Text ${rowKey}`} />
        </div>
      ))}
    </div>
  );
}

describe("useInboxListKeys", () => {
  it("moves between rows and activates main, open, and snooze actions", () => {
    const main = vi.fn();
    const opened = vi.fn();
    const snoozed = vi.fn();
    render(
      <div>
        <KeyList rows={["one", "two"]} />
      </div>,
    );
    screen.getByRole("button", { name: "Main two" }).onclick = main;
    screen.getByRole("button", { name: "Open two" }).onclick = opened;
    screen.getByRole("button", { name: "Snooze two" }).onkeydown = (event) => {
      if (event.key === "Enter") snoozed();
    };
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
    expect(snoozed).toHaveBeenCalledTimes(1);
  });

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
