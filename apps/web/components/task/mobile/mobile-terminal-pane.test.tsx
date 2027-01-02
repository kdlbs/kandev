import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Terminal } from "@xterm/xterm";
import { getActiveTerminalSender } from "@/lib/terminal/mobile-active-terminal";
import { MobileTerminalKeybar } from "./mobile-terminal-keybar";
import { MobileTerminalPane } from "./mobile-terminal-pane";

const harness = vi.hoisted(() => ({
  closeListeners: [] as Array<(event: Event) => void>,
  deliverWebSocket: null as ((socket: WebSocket) => void) | null,
  fallbackSend: vi.fn(),
}));

vi.mock("@/hooks/domains/session/use-mobile-terminals", () => ({
  useMobileTerminals: () => ({
    terminals: [{ id: "terminal-1", label: "Terminal 1" }],
    terminalTabValue: "terminal-1",
    environmentId: "environment-1",
  }),
}));

vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ send: harness.fallbackSend }),
}));

vi.mock("../passthrough-terminal", async () => {
  const React = await import("react");
  return {
    PassthroughTerminal: ({
      onXtermReady,
      onWsReady,
    }: {
      onXtermReady?: (xterm: Terminal) => void;
      onWsReady?: (socket: WebSocket) => void;
    }) => {
      const inputRef = React.useRef<HTMLTextAreaElement>(null);
      React.useEffect(() => {
        onXtermReady?.({
          focus: () => inputRef.current?.focus(),
          onData: () => ({ dispose: () => undefined }),
        } as unknown as Terminal);
        harness.deliverWebSocket = onWsReady ?? null;
      }, [onXtermReady, onWsReady]);
      return React.createElement("textarea", {
        ref: inputRef,
        "data-testid": "terminal-input",
      });
    },
  };
});

vi.mock("./mobile-terminals-section", () => ({
  MobileTerminalsPicker: () => null,
}));

const SESSION_ID = "session-1";

function makeSocket() {
  const send = vi.fn();
  const socket = {
    readyState: WebSocket.OPEN,
    send,
    addEventListener: (type: string, listener: (event: Event) => void) => {
      if (type === "close") harness.closeListeners.push(listener);
    },
  } as unknown as WebSocket;
  return { socket, send };
}

beforeEach(() => {
  cleanup();
  harness.closeListeners = [];
  harness.deliverWebSocket = null;
  harness.fallbackSend.mockReset();
});

describe("MobileTerminalPane WebSocket reconnect", () => {
  // @covers AC-CLI-MOBILE-PASSTHROUGH-NAV-001.12
  it("keeps keybar focus and routes input while the dedicated terminal socket reconnects", () => {
    render(
      <>
        <MobileTerminalPane sessionId={SESSION_ID} />
        <MobileTerminalKeybar sessionId={SESSION_ID} visible />
      </>,
    );

    const first = makeSocket();
    act(() => harness.deliverWebSocket?.(first.socket));
    expect(harness.closeListeners).toHaveLength(1);
    expect(getActiveTerminalSender(SESSION_ID)).not.toBeNull();

    act(() => harness.closeListeners[0]?.(new Event("close")));
    expect(getActiveTerminalSender(SESSION_ID)).toBeNull();
    fireEvent.click(screen.getByTestId("keybar-key-enter"));

    expect(document.activeElement).toBe(screen.getByTestId("terminal-input"));
    expect(first.send).not.toHaveBeenCalled();
    expect(harness.fallbackSend).toHaveBeenCalledWith({
      type: "request",
      action: "shell.input",
      payload: { session_id: SESSION_ID, data: "\r" },
    });

    const replacement = makeSocket();
    act(() => harness.deliverWebSocket?.(replacement.socket));
    fireEvent.click(screen.getByTestId("keybar-key-enter"));

    expect(replacement.send).toHaveBeenCalledWith(new TextEncoder().encode("\r"));
    expect(harness.fallbackSend).toHaveBeenCalledTimes(1);
  });
});
