import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider } from "@/components/state-provider";
import { WORKFLOW_MOVE_LONG_PRESS_MS } from "@/components/task/workflow-move-proceed-button";
import { SHORTCUTS } from "@/lib/keyboard/constants";
import { formatShortcut } from "@/lib/keyboard/utils";
import { SubmitButton } from "./chat-input-toolbar-primitives";

const touch = vi.hoisted(() => ({ enabled: false }));

vi.mock("@/hooks/use-compact-task-chrome", () => ({ useTouchDrawer: () => touch.enabled }));
vi.mock("./composer-disclosure", () => ({ useComposerActivity: () => {} }));

const MENU = "send-options-menu";
const HOVER_OPEN_DELAY_MS = 120;
const HOVER_CLOSE_DELAY_MS = 200;

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  touch.enabled = false;
});

function renderButton({
  available = true,
  submitShortcut = SHORTCUTS.SUBMIT,
  sendNowShortcut,
}: {
  available?: boolean;
  submitShortcut?: typeof SHORTCUTS.SUBMIT;
  sendNowShortcut?: typeof SHORTCUTS.SUBMIT;
} = {}) {
  const onSubmit = vi.fn();
  const onSendNow = vi.fn();
  const view = (isAvailable: boolean) => (
    <StateProvider
      initialState={
        sendNowShortcut
          ? ({ userSettings: { keyboardShortcuts: { SEND_NOW: sendNowShortcut } } } as never)
          : undefined
      }
    >
      <TooltipProvider>
        <SubmitButton
          isAgentBusy
          sessionId={null}
          taskId={null}
          hasContent
          isDisabled={false}
          isSending={false}
          planModeEnabled={false}
          onCancel={() => {}}
          onSubmit={onSubmit}
          sendNow={isAvailable ? { onSendNow } : undefined}
          submitShortcut={submitShortcut}
        />
      </TooltipProvider>
    </StateProvider>
  );
  const { rerender } = render(view(available));
  return {
    onSubmit,
    onSendNow,
    button: screen.getByTestId("submit-message-button"),
    setAvailable: (isAvailable: boolean) => rerender(view(isAvailable)),
  };
}

function advance(ms: number) {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
}

function hover(button: HTMLElement) {
  fireEvent.pointerEnter(button);
  fireEvent.pointerMove(button);
  advance(HOVER_OPEN_DELAY_MS);
}

function hold(button: HTMLElement) {
  fireEvent.pointerDown(button, { button: 0, clientX: 5, clientY: 5 });
  advance(WORKFLOW_MOVE_LONG_PRESS_MS);
}

describe("send options on a fine pointer", () => {
  it("hides the Send now hint when it matches the ordinary submit key", () => {
    const shortcut = SHORTCUTS.SUBMIT;
    const { button } = renderButton({ submitShortcut: shortcut, sendNowShortcut: shortcut });

    hover(button);

    expect(screen.getByTestId("send-option-now").textContent).not.toContain(
      formatShortcut(shortcut),
    );
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.1
  it("offers both choices on hover without taking the focus and closes when the pointer leaves", () => {
    const { button, onSubmit, onSendNow } = renderButton();
    const draft = document.createElement("textarea");
    document.body.append(draft);
    draft.focus();

    hover(button);

    const menu = screen.getByRole("menu", { name: "Send options" });
    expect(menu.textContent).toContain("Add to queue");
    expect(menu.textContent).toContain("Stops the agent and starts again with this message.");
    expect(document.activeElement).toBe(draft);

    fireEvent.pointerLeave(button);
    advance(HOVER_CLOSE_DELAY_MS);
    expect(screen.queryByTestId(MENU)).toBeNull();
    expect(onSubmit).not.toHaveBeenCalled();
    expect(onSendNow).not.toHaveBeenCalled();
    draft.remove();
  });

  it("runs the chosen send once", () => {
    const { button, onSubmit, onSendNow } = renderButton();

    hover(button);
    fireEvent.click(screen.getByTestId("send-option-now"));
    expect(onSendNow).toHaveBeenCalledOnce();
    expect(screen.queryByTestId(MENU)).toBeNull();

    hover(button);
    fireEvent.click(screen.getByTestId("send-option-default"));
    expect(onSubmit).toHaveBeenCalledOnce();
    expect(onSendNow).toHaveBeenCalledOnce();
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.2
  it("keeps a plain click as the ordinary send, before and while the menu is open", () => {
    const { button, onSubmit, onSendNow } = renderButton();

    fireEvent.click(button);
    expect(screen.queryByTestId(MENU)).toBeNull();
    hover(button);
    fireEvent.click(button);

    expect(onSubmit).toHaveBeenCalledTimes(2);
    expect(onSendNow).not.toHaveBeenCalled();
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.1
  it("opens with the arrow keys and focuses the menu", () => {
    const { button } = renderButton();
    button.focus();

    fireEvent.keyDown(button, { key: "ArrowUp" });
    advance(0);

    expect(button.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId(MENU).contains(document.activeElement)).toBe(true);
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.2
  it("stays closed when the button appears under a pointer that does not move", () => {
    const { button } = renderButton();

    fireEvent.pointerEnter(button);
    advance(HOVER_OPEN_DELAY_MS);

    expect(screen.queryByTestId(MENU)).toBeNull();
  });

  it("keeps a menu opened from the keyboard while the pointer leaves the button", () => {
    const { button } = renderButton();
    hover(button);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByTestId(MENU)).toBeNull();
    fireEvent.pointerLeave(button);

    fireEvent.keyDown(button, { key: "ArrowDown" });
    advance(HOVER_CLOSE_DELAY_MS);
    expect(screen.getByTestId(MENU)).toBeTruthy();

    fireEvent.keyDown(document, { key: "Escape" });
    hover(button);
    fireEvent.keyDown(button, { key: "ArrowDown" });
    fireEvent.pointerLeave(button);
    advance(HOVER_CLOSE_DELAY_MS);
    expect(screen.getByTestId(MENU).contains(document.activeElement)).toBe(true);

    fireEvent.keyDown(document, { key: "Escape" });
    hover(button);
    fireEvent.pointerLeave(button);
    advance(HOVER_CLOSE_DELAY_MS);
    expect(screen.queryByTestId(MENU)).toBeNull();
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.6
  it("has no menu without a turn to replace and closes an open one when the turn ends", () => {
    const { button, setAvailable } = renderButton({ available: false });
    hover(button);
    fireEvent.keyDown(button, { key: "ArrowDown" });
    expect(screen.queryByTestId(MENU)).toBeNull();
    expect(button.getAttribute("aria-haspopup")).toBeNull();

    setAvailable(true);
    hover(button);
    expect(screen.getByTestId(MENU)).toBeTruthy();
    setAvailable(false);
    expect(screen.queryByTestId(MENU)).toBeNull();
  });
});

describe("send options on a touch screen", () => {
  // @covers AC-UI-COMPOSER-SEND-NOW-001.1, AC-UI-COMPOSER-SEND-NOW-001.2
  it("opens on a long press, swallows its click and still sends on a tap", () => {
    touch.enabled = true;
    const { button, onSubmit } = renderButton();

    hold(button);
    expect(screen.getByTestId(MENU)).toBeTruthy();
    fireEvent.pointerUp(button);
    fireEvent.click(button);
    expect(onSubmit).not.toHaveBeenCalled();

    fireEvent.pointerDown(button, { button: 0 });
    fireEvent.pointerUp(button);
    fireEvent.click(button);
    expect(onSubmit).toHaveBeenCalledOnce();
  });

  // @covers AC-UI-COMPOSER-SEND-NOW-001.2
  it("sends on the release of a hold that outlasted the turn", () => {
    touch.enabled = true;
    const { button, onSubmit, setAvailable } = renderButton();

    fireEvent.pointerDown(button, { button: 0, clientX: 5, clientY: 5 });
    setAvailable(false);
    advance(WORKFLOW_MOVE_LONG_PRESS_MS);
    fireEvent.pointerUp(button);
    fireEvent.click(button);

    expect(screen.queryByTestId(MENU)).toBeNull();
    expect(onSubmit).toHaveBeenCalledOnce();
  });

  it("takes the next tap after a hold that ended without a click and a finished turn", () => {
    touch.enabled = true;
    const { button, onSubmit, setAvailable } = renderButton();
    hold(button);
    fireEvent.pointerUp(button);
    setAvailable(false);

    fireEvent.pointerDown(button, { button: 0 });
    fireEvent.pointerUp(button);
    fireEvent.click(button);

    expect(onSubmit).toHaveBeenCalledOnce();
  });
});
