import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  getActiveTerminalSender,
  getActiveTerminalTarget,
  focusActiveTerminal,
  setActiveTerminalFocus,
  setActiveTerminalSender,
} from "./mobile-active-terminal";

beforeEach(() => {
  setActiveTerminalSender(null);
  setActiveTerminalFocus(null);
});

describe("mobile terminal ownership", () => {
  it("does not send keys to another session", () => {
    const sender = vi.fn();
    setActiveTerminalSender(sender, "first-session");
    expect(getActiveTerminalSender("second-session")).toBeNull();
    expect(getActiveTerminalSender("first-session")).toBe(sender);
  });

  it("keeps a successor sender when an old terminal releases ownership", () => {
    const release = setActiveTerminalSender(vi.fn(), "session", () => false);
    const successor = vi.fn();
    setActiveTerminalSender(successor, "session", () => true);
    expect(typeof release).toBe("function");
    release();
    expect(getActiveTerminalSender("session")).toBe(successor);
    expect(getActiveTerminalTarget("session")?.applicationCursorMode?.()).toBe(true);
    expect(getActiveTerminalTarget("another-session")).toBeNull();
  });

  it("keeps a successor focus target when an old terminal releases ownership", () => {
    const first = vi.fn();
    const releaseFirst = setActiveTerminalFocus(first);
    const visible = vi.fn();
    setActiveTerminalFocus(visible);

    releaseFirst();
    focusActiveTerminal();

    expect(first).not.toHaveBeenCalled();
    expect(visible).toHaveBeenCalledOnce();
  });
});
