import { act, renderHook } from "@testing-library/react";
import type { FitAddon } from "@xterm/addon-fit";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  buildTerminalWsUrl,
  createKeyEventHandler,
  useFitAndResize,
} from "./use-passthrough-terminal";
import {
  computeCanConnect,
  computeTerminalPaneState,
  isEnvironmentEnded,
  resolveTouchScrollEnabled,
  shouldGuardPassthroughEscape,
} from "./passthrough-terminal";
import { reconnectDelayMs, startReconnectLoop } from "./ws-reconnect";
import type { Terminal } from "@xterm/xterm";

const WS_BASE_URL = "ws://localhost:38429";

function keyboardEvent(key: string, target: EventTarget, modifiers: KeyboardEventInit = {}) {
  const event = new KeyboardEvent("keydown", { key, cancelable: true, ...modifiers });
  Object.defineProperty(event, "target", { value: target });
  return event;
}

describe("createKeyEventHandler", () => {
  it("routes agent Shift+Enter through xterm as ESC then carriage return", () => {
    const terminal = { input: vi.fn() } as unknown as Terminal;
    const handler = createKeyEventHandler({ newlineOnShiftEnter: true }, terminal);
    const event = keyboardEvent("Enter", document.createElement("textarea"), { shiftKey: true });

    expect(handler(event)).toBe(false);
    expect(event.defaultPrevented).toBe(true);
    expect(terminal.input).toHaveBeenCalledOnce();
    expect(terminal.input).toHaveBeenCalledWith("\x1b\r");
  });

  it.each([
    ["without Shift", { shiftKey: false }],
    ["with Control", { shiftKey: true, ctrlKey: true }],
    ["with Alt", { shiftKey: true, altKey: true }],
    ["with Meta", { shiftKey: true, metaKey: true }],
    ["during composition", { shiftKey: true, isComposing: true }],
    ["during legacy IME composition", { shiftKey: true, keyCode: 229 }],
  ])("leaves Enter alone %s", (_label, modifiers) => {
    const terminal = { input: vi.fn() } as unknown as Terminal;
    const handler = createKeyEventHandler({ newlineOnShiftEnter: true }, terminal);

    expect(handler(keyboardEvent("Enter", document.createElement("textarea"), modifiers))).toBe(
      true,
    );
    expect(terminal.input).not.toHaveBeenCalled();
  });

  it("keeps Shift+Enter unchanged when the terminal is not an agent", () => {
    const terminal = { input: vi.fn() } as unknown as Terminal;
    const handler = createKeyEventHandler({ newlineOnShiftEnter: false }, terminal);

    expect(
      handler(keyboardEvent("Enter", document.createElement("textarea"), { shiftKey: true })),
    ).toBe(true);
    expect(terminal.input).not.toHaveBeenCalled();
  });
});

describe("shouldGuardPassthroughEscape", () => {
  afterEach(() => {
    document.body.replaceChildren();
  });

  it("@covers AC-UI-QUICK-TERMINAL-001.11 claims unmodified Escape from xterm", () => {
    const textarea = document.createElement("textarea");
    document.body.append(textarea);
    textarea.focus();

    expect(shouldGuardPassthroughEscape(keyboardEvent("Escape", textarea), textarea)).toBe(true);
  });

  it("does not claim modified Escape or Escape from another focused control", () => {
    const textarea = document.createElement("textarea");
    const button = document.createElement("button");
    document.body.append(textarea, button);

    expect(
      shouldGuardPassthroughEscape(keyboardEvent("Escape", textarea, { ctrlKey: true }), textarea),
    ).toBe(false);

    button.focus();
    expect(shouldGuardPassthroughEscape(keyboardEvent("Escape", button), textarea)).toBe(false);
  });

  it("lets the dialog handle Escape after the passthrough connection ends", () => {
    const textarea = document.createElement("textarea");
    document.body.append(textarea);
    textarea.focus();

    expect(shouldGuardPassthroughEscape(keyboardEvent("Escape", textarea), textarea, false)).toBe(
      false,
    );
  });
});

describe("computeCanConnect", () => {
  it("lets the backend wait for an agent passthrough session that is not cached as ready", () => {
    expect(computeCanConnect("agent", "session-1", "session-1")).toBe(true);
  });
});

describe("resolveTouchScrollEnabled", () => {
  it("enables shell terminals by default for a coarse pointer", () => {
    expect(resolveTouchScrollEnabled("shell", false)).toBe(true);
  });

  it("keeps the custom handler disabled for a fine pointer", () => {
    expect(resolveTouchScrollEnabled("shell", true, true)).toBe(false);
    expect(resolveTouchScrollEnabled("agent", true, true)).toBe(false);
  });

  it("keeps an explicit coarse-pointer opt-out", () => {
    expect(resolveTouchScrollEnabled("shell", false, false)).toBe(false);
  });

  it("does not opt agent terminals in unless their caller requests it", () => {
    expect(resolveTouchScrollEnabled("agent", false)).toBe(false);
    expect(resolveTouchScrollEnabled("agent", false, true)).toBe(true);
  });
});

describe("reconnectDelayMs", () => {
  it("returns 300ms for attempt 0", () => {
    expect(reconnectDelayMs(0)).toBe(300);
  });

  it("doubles delay for each attempt", () => {
    expect(reconnectDelayMs(0)).toBe(300);
    expect(reconnectDelayMs(1)).toBe(600);
    expect(reconnectDelayMs(2)).toBe(1200);
  });

  it("caps at 2000ms", () => {
    expect(reconnectDelayMs(3)).toBe(2000);
    expect(reconnectDelayMs(100)).toBe(2000);
  });
});

describe("buildTerminalWsUrl", () => {
  it("routes shell terminals by task environment ID", () => {
    expect(
      buildTerminalWsUrl(WS_BASE_URL, {
        mode: "shell",
        environmentId: "env-1",
        terminalId: "terminal with spaces",
      }),
    ).toBe("ws://localhost:38429/terminal/environment/env-1?terminalId=terminal%20with%20spaces");
  });

  it("routes agent terminals by session ID", () => {
    expect(
      buildTerminalWsUrl(WS_BASE_URL, {
        mode: "agent",
        sessionId: "session-1",
      }),
    ).toBe("ws://localhost:38429/terminal/session/session-1?mode=agent");
  });
});

describe("useFitAndResize", () => {
  it("sends a valid initial size when a forced resize precedes panel layout", () => {
    const container = document.createElement("div");
    vi.spyOn(container, "getBoundingClientRect").mockReturnValue({
      width: 0,
      height: 0,
    } as DOMRect);
    const terminal = { cols: 80, rows: 24, refresh: vi.fn() } as unknown as Terminal;
    const sendResize = vi.fn();
    const options = {
      xtermRef: { current: terminal },
      fitAddonRef: { current: { fit: vi.fn() } as unknown as FitAddon },
      terminalRef: { current: container },
      lastDimensionsRef: { current: { cols: 0, rows: 0 } },
      sendResize,
    };

    const { result } = renderHook(() => useFitAndResize(options));
    act(() => result.current(true));

    expect(sendResize).toHaveBeenCalledWith(80, 24);
  });
});

describe("startReconnectLoop", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("notifies disconnects so the terminal can show the reconnecting state", () => {
    vi.useFakeTimers();

    const onDisconnected = vi.fn();
    const connectWebSocket = vi.fn(({ onSocketClose }) => {
      onSocketClose({ code: 1006 } as CloseEvent);
    });

    const { stop } = startReconnectLoop({
      environmentId: "env-1",
      wsBaseUrl: WS_BASE_URL,
      mode: "shell",
      terminalId: "shell-1",
      label: undefined,
      terminal: { reset: vi.fn() } as unknown as Terminal,
      fitAndResize: vi.fn(),
      wsRef: { current: null },
      attachAddonRef: { current: null },
      onConnected: vi.fn(),
      onDisconnected,
      connectWebSocket,
    });

    vi.advanceTimersByTime(150);

    expect(connectWebSocket).toHaveBeenCalledTimes(1);
    expect(onDisconnected).toHaveBeenCalledTimes(1);
    stop();
  });

  it("resets xterm before each connection so replayed PTY buffers do not append duplicates", () => {
    vi.useFakeTimers();

    const terminal = { reset: vi.fn() } as unknown as Terminal;
    let closes = 0;
    const connectWebSocket = vi.fn(({ onSocketClose }) => {
      if (closes < 1) {
        closes += 1;
        onSocketClose({ code: 1006 } as CloseEvent);
      }
    });

    const { stop } = startReconnectLoop({
      environmentId: "env-1",
      wsBaseUrl: WS_BASE_URL,
      mode: "shell",
      terminalId: "shell-1",
      label: undefined,
      terminal,
      fitAndResize: vi.fn(),
      wsRef: { current: null },
      attachAddonRef: { current: null },
      onConnected: vi.fn(),
      onDisconnected: vi.fn(),
      connectWebSocket,
    });

    vi.advanceTimersByTime(150);

    expect(connectWebSocket).toHaveBeenCalledTimes(1);
    expect(terminal.reset).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(300);

    expect(connectWebSocket).toHaveBeenCalledTimes(2);
    expect(terminal.reset).toHaveBeenCalledTimes(2);
    stop();
  });
});

describe("startReconnectLoop one-shot terminal completion", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  const permanentCloseReasons = [
    "initial_command_completed",
    "environment_not_found",
    "terminal_runtime_upgrade_required",
  ];

  it.each(permanentCloseReasons)(
    "stops automatic reconnect on permanent close reason %s",
    (reason) => {
      vi.useFakeTimers();

      const connectWebSocket = vi.fn(({ onSocketClose }) => {
        onSocketClose({ code: 1000, reason } as CloseEvent);
      });
      const onDisconnected = vi.fn();
      const { stop } = startReconnectLoop({
        environmentId: "env-1",
        wsBaseUrl: WS_BASE_URL,
        mode: "shell",
        terminalId: "shell-1",
        label: undefined,
        terminal: { reset: vi.fn() } as unknown as Terminal,
        fitAndResize: vi.fn(),
        wsRef: { current: null },
        attachAddonRef: { current: null },
        onConnected: vi.fn(),
        onDisconnected,
        connectWebSocket,
      });

      vi.advanceTimersByTime(150);
      vi.advanceTimersByTime(10_000);

      expect(connectWebSocket).toHaveBeenCalledTimes(1);
      expect(onDisconnected).toHaveBeenCalledTimes(1);
      expect(onDisconnected).toHaveBeenCalledWith({ code: 1000, reason });
      stop();
    },
  );

  it("continues retrying for other normal WebSocket closes", () => {
    vi.useFakeTimers();

    const connectWebSocket = vi.fn(({ onSocketClose }) => {
      if (connectWebSocket.mock.calls.length === 1) {
        onSocketClose({ code: 1000, reason: "normal close" } as CloseEvent);
      }
    });
    const { stop } = startReconnectLoop({
      environmentId: "env-1",
      wsBaseUrl: WS_BASE_URL,
      mode: "shell",
      terminalId: "shell-1",
      label: undefined,
      terminal: { reset: vi.fn() } as unknown as Terminal,
      fitAndResize: vi.fn(),
      wsRef: { current: null },
      attachAddonRef: { current: null },
      onConnected: vi.fn(),
      connectWebSocket,
    });

    vi.advanceTimersByTime(150);
    vi.advanceTimersByTime(300);

    expect(connectWebSocket).toHaveBeenCalledTimes(2);
    stop();
  });
});

const HOUR_MS = 3_600_000;
let visibility: DocumentVisibilityState = "visible";
let stopLoop: (() => void) | undefined;

function setVisibility(next: DocumentVisibilityState) {
  visibility = next;
  document.dispatchEvent(new Event("visibilitychange"));
}

function startLoop() {
  const attemptTimes: number[] = [];
  let closeSocket: (() => void) | undefined;
  const loop = startReconnectLoop({
    environmentId: "env-1",
    wsBaseUrl: WS_BASE_URL,
    mode: "shell",
    terminalId: "shell-1",
    label: undefined,
    terminal: { reset: vi.fn() } as unknown as Terminal,
    fitAndResize: vi.fn(),
    wsRef: { current: null },
    attachAddonRef: { current: null },
    onConnected: vi.fn(),
    connectWebSocket: ({ onSocketClose }) => {
      attemptTimes.push(Date.now());
      closeSocket = () => onSocketClose({ code: 1006, reason: "" } as CloseEvent);
    },
  });
  stopLoop = loop.stop;
  return { ...loop, attemptTimes, closeSocket: () => closeSocket?.() };
}

// @covers AC-TASKS-TERMINAL-TARGET-004.1, .4, .5, .7
describe("startReconnectLoop scheduling", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    visibility = "visible";
    vi.spyOn(document, "visibilityState", "get").mockImplementation(() => visibility);
  });

  afterEach(() => {
    stopLoop?.();
    stopLoop = undefined;
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("never waits more than 2 seconds while visible", () => {
    const { attemptTimes, closeSocket } = startLoop();
    vi.advanceTimersByTime(150);
    for (let attempt = 1; attempt < 10; attempt += 1) {
      closeSocket();
      vi.advanceTimersByTime(2_000);
      expect(attemptTimes).toHaveLength(attempt + 1);
    }
  });

  it("makes only the first attempt when mounted hidden", () => {
    visibility = "hidden";
    const { attemptTimes, closeSocket } = startLoop();
    vi.advanceTimersByTime(150);
    closeSocket();
    vi.advanceTimersByTime(HOUR_MS);
    expect(attemptTimes).toHaveLength(1);
  });

  it("cancels a pending retry when the page becomes hidden", () => {
    const { attemptTimes, closeSocket } = startLoop();
    vi.advanceTimersByTime(150);
    closeSocket();
    setVisibility("hidden");
    vi.advanceTimersByTime(HOUR_MS);
    expect(attemptTimes).toHaveLength(1);
  });

  it("keeps the first attempt when the page hides before it starts", () => {
    const { attemptTimes } = startLoop();
    setVisibility("hidden");
    vi.advanceTimersByTime(150);
    expect(attemptTimes).toHaveLength(1);
  });

  it("ignores wake before the initial mount delay elapses", () => {
    const { attemptTimes, wake } = startLoop();
    wake();
    window.dispatchEvent(new Event("focus"));
    expect(attemptTimes).toHaveLength(0);
    vi.advanceTimersByTime(150);
    expect(attemptTimes).toHaveLength(1);
  });

  it("starts one immediate attempt when visibility and focus arrive together", () => {
    const { attemptTimes, closeSocket } = startLoop();
    vi.advanceTimersByTime(150);
    closeSocket();
    setVisibility("hidden");
    window.dispatchEvent(new Event("focus"));
    expect(attemptTimes).toHaveLength(1);
    setVisibility("visible");
    window.dispatchEvent(new Event("focus"));
    expect(attemptTimes).toHaveLength(2);
    vi.advanceTimersByTime(HOUR_MS);
    expect(attemptTimes).toHaveLength(2);
  });

  it("wakes a visible waiting loop and restarts its delay sequence", () => {
    const { attemptTimes, closeSocket, wake } = startLoop();
    vi.advanceTimersByTime(150);
    for (let i = 0; i < 4; i += 1) {
      closeSocket();
      vi.advanceTimersByTime(2_000);
    }
    closeSocket();
    wake();
    expect(attemptTimes).toHaveLength(6);
    closeSocket();
    vi.advanceTimersByTime(300);
    expect(attemptTimes).toHaveLength(7);
  });

  it("starts nothing after it stops", () => {
    const { attemptTimes, closeSocket, stop, wake } = startLoop();
    vi.advanceTimersByTime(150);
    closeSocket();
    stop();
    setVisibility("visible");
    window.dispatchEvent(new Event("focus"));
    wake();
    vi.advanceTimersByTime(HOUR_MS);
    expect(attemptTimes).toHaveLength(1);
  });
});

// The env handler refuses a shell on an ended session, identically every time.
// Opening the socket anyway only restarts the retry timer.
describe("computeCanConnect on ended sessions", () => {
  it("refuses a shell terminal for an ended environment", () => {
    expect(computeCanConnect("shell", "env-1", "session-1", true)).toBe(false);
  });

  it("connects a shell terminal after workspace restoration", () => {
    expect(computeCanConnect("shell", "env-1", "session-1", true, true)).toBe(true);
  });

  it("still connects a shell terminal for a live environment", () => {
    expect(computeCanConnect("shell", "env-1", "session-1", false)).toBe(true);
  });

  it("connects when nothing is known about the environment", () => {
    expect(computeCanConnect("shell", "env-1", "session-1")).toBe(true);
  });

  // Agent terminals resolve readiness server-side and must keep waiting.
  it("leaves agent terminals alone even for a dead environment", () => {
    expect(computeCanConnect("agent", "session-1", "session-1", true)).toBe(true);
  });
});

// Shell terminals are environment-scoped, but useEnvironmentSessionId caches
// the first session seen for an environment. Gating on that cached session's
// state would refuse a shell on a live environment as soon as a second session
// reused it — worse than the loop this exists to stop.
describe("isEnvironmentEnded", () => {
  it("is not ended while any session sharing the environment is live", () => {
    expect(
      isEnvironmentEnded(
        "env-1",
        { "session-a": "COMPLETED", "session-b": "RUNNING" },
        { "session-a": "env-1", "session-b": "env-1" },
      ),
    ).toBe(false);
  });

  it("is ended only when every session for the environment is terminal", () => {
    expect(
      isEnvironmentEnded(
        "env-1",
        { "session-a": "FAILED", "session-b": "CANCELLED" },
        { "session-a": "env-1", "session-b": "env-1" },
      ),
    ).toBe(true);
  });

  it("ignores sessions belonging to other environments", () => {
    expect(
      isEnvironmentEnded(
        "env-1",
        { "session-a": "FAILED", "session-b": "RUNNING" },
        { "session-a": "env-1", "session-b": "env-2" },
      ),
    ).toBe(true);
  });

  it("never refuses without positive knowledge", () => {
    expect(isEnvironmentEnded("env-1", {}, {})).toBe(false);
    expect(isEnvironmentEnded(null, { "session-a": "FAILED" }, { "session-a": "env-1" })).toBe(
      false,
    );
    expect(isEnvironmentEnded("env-1", {}, { "session-a": "env-1" })).toBe(false);
  });
});

// The loading overlay is opaque and full-bleed. A dead terminal that leaves
// isConnected false therefore renders a "Connecting terminal…" spinner that is
// actively false, and hides anything written into the pane behind it. "Ended"
// has to outrank "connecting", or the user is told the opposite of the truth.
describe("computeTerminalPaneState", () => {
  it("shows confirmed removal even when cached workspace state says ready", () => {
    expect(computeTerminalPaneState("shell", false, false, true, true)).toBe("ended");
  });
  it("reports ended instead of connecting when the session is over", () => {
    expect(computeTerminalPaneState("shell", true, false)).toBe("ended");
  });

  it("still reports ended when a socket happens to be open", () => {
    expect(computeTerminalPaneState("shell", true, true)).toBe("ended");
  });

  it("reports a restored shell as connected or connecting instead of ended", () => {
    expect(computeTerminalPaneState("shell", true, false, true)).toBe("connecting");
    expect(computeTerminalPaneState("shell", true, true, true)).toBe("connected");
  });

  it("reports connecting only while a live session is not yet attached", () => {
    expect(computeTerminalPaneState("shell", false, false)).toBe("connecting");
    expect(computeTerminalPaneState("shell", false, true)).toBe("connected");
  });

  it("never reports ended for agent terminals", () => {
    expect(computeTerminalPaneState("agent", true, false)).toBe("connecting");
  });
});
