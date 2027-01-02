import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { setActiveTerminalFocus } from "./mobile-active-terminal";
import { refocusXtermTextarea } from "./refocus-xterm";

describe("refocusXtermTextarea", () => {
  let release: (() => void) | undefined;

  beforeEach(() => {
    release = undefined;
  });

  afterEach(() => {
    release?.();
  });

  it("focuses the registered visible terminal", () => {
    const hidden = document.createElement("textarea");
    hidden.className = "xterm-helper-textarea";
    const visible = document.createElement("textarea");
    visible.className = "xterm-helper-textarea";
    document.body.append(hidden, visible);
    hidden.focus();
    const focus = vi.fn(() => visible.focus({ preventScroll: true }));
    release = setActiveTerminalFocus(focus);

    refocusXtermTextarea();
    expect(focus).toHaveBeenCalledOnce();
    expect(document.activeElement).toBe(visible);
    hidden.remove();
    visible.remove();
  });

  it("does not focus the first document terminal when no target is registered", () => {
    const textarea = document.createElement("textarea");
    textarea.className = "xterm-helper-textarea";
    const other = document.createElement("input");
    document.body.append(textarea, other);
    other.focus();

    expect(() => refocusXtermTextarea()).not.toThrow();
    expect(document.activeElement).toBe(other);
    textarea.remove();
    other.remove();
  });
});
