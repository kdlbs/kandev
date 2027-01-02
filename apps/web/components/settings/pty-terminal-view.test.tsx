import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { StrictMode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => {
  const sockets: MockWebSocket[] = [];
  const terminals: MockTerminal[] = [];
  const fits: Array<{ fit: ReturnType<typeof vi.fn> }> = [];
  const nextFitSize: { current: { cols: number; rows: number } | null } = { current: null };
  class MockTerminal {
    cols = 80;
    rows = 24;
    options = { fontFamily: '"Monaspace Neon", "Geist Mono", monospace' };
    unicode = { activeVersion: "6" };
    loadAddon = vi.fn();
    open = vi.fn();
    write = vi.fn();
    dispose = vi.fn();
    focus = vi.fn();
    clearTextureAtlas = vi.fn();
    onData = vi.fn((_listener: (data: string) => void) => ({ dispose: vi.fn() }));
    constructor() {
      terminals.push(this);
    }
  }
  class MockWebSocket {
    static readonly OPEN = 1;
    static readonly CLOSED = 3;
    static autoOpen = true;
    readyState = MockWebSocket.OPEN;
    binaryType = "";
    onmessage: ((event: MessageEvent) => void) | null = null;
    onclose: (() => void) | null = null;
    onerror: (() => void) | null = null;
    send = vi.fn();
    openListeners: EventListener[] = [];
    close = vi.fn(() => {
      this.readyState = MockWebSocket.CLOSED;
      this.onclose?.();
    });
    addEventListener = vi.fn((type: string, listener: EventListener) => {
      if (type !== "open") return;
      this.openListeners.push(listener);
      if (MockWebSocket.autoOpen) queueMicrotask(() => listener(new Event("open")));
    });

    constructor() {
      sockets.push(this);
    }
  }
  class MockFitAddon {
    fit = vi.fn(() => {
      const size = nextFitSize.current;
      const terminal = terminals.at(-1);
      if (!size || !terminal) return;
      terminal.cols = size.cols;
      terminal.rows = size.rows;
      nextFitSize.current = null;
    });

    constructor() {
      fits.push(this);
    }
  }
  return {
    stopAgentLogin: vi.fn().mockResolvedValue(undefined),
    getAgentLoginStatus: vi.fn(),
    resizeAgentLogin: vi.fn().mockResolvedValue(undefined),
    sockets,
    terminals,
    resizeCallbacks: [] as ResizeObserverCallback[],
    fits,
    nextFitSize,
    MockFitAddon,
    MockTerminal,
    MockWebSocket,
  };
});

vi.mock("@xterm/xterm", () => ({ Terminal: mocks.MockTerminal }));
vi.mock("@xterm/addon-fit", () => ({ FitAddon: mocks.MockFitAddon }));
vi.mock("@xterm/addon-unicode11", () => ({ Unicode11Addon: class {} }));
vi.mock("@xterm/addon-web-links", () => ({ WebLinksAddon: class {} }));
vi.mock("@/lib/desktop/external-links", () => ({ openExternalLink: vi.fn() }));
vi.mock("@/lib/api", () => ({
  agentLoginStreamUrl: vi.fn((sessionId: string) => `ws://api.test/${sessionId}`),
  getAgentLoginStatus: mocks.getAgentLoginStatus,
  resizeAgentLogin: mocks.resizeAgentLogin,
  stopAgentLogin: mocks.stopAgentLogin,
}));

import { PtyTerminalView, type StartPtySession } from "./pty-terminal-view";
import { cancelPtyTerminalStart } from "./pty-terminal-lifecycle";
import { useShellModifiersStore } from "@/lib/terminal/shell-modifiers";

const session = {
  session_id: "session-1",
  agent_id: "_host_shell",
  cmd: ["/bin/bash"],
  running: true,
  started_at: "2026-08-04T00:00:00Z",
};

function startSession(): ReturnType<StartPtySession> {
  return Promise.resolve(session);
}

function finishLoading(...families: string[]) {
  const event = Object.assign(new Event("loadingdone"), {
    fontfaces: families.map((family) => ({ family })) as FontFace[],
  });
  document.fonts.dispatchEvent(event as FontFaceSetLoadEvent);
}

beforeEach(() => {
  useShellModifiersStore.getState().reset();
  mocks.stopAgentLogin.mockClear();
  mocks.getAgentLoginStatus.mockReset();
  mocks.resizeAgentLogin.mockClear();
  mocks.sockets.length = 0;
  mocks.terminals.length = 0;
  mocks.fits.length = 0;
  mocks.nextFitSize.current = null;
  mocks.resizeCallbacks.length = 0;
  mocks.MockWebSocket.autoOpen = true;
  Object.defineProperty(document, "fonts", {
    configurable: true,
    value: new EventTarget(),
  });
  vi.stubGlobal("WebSocket", mocks.MockWebSocket);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe = vi.fn();
      disconnect = vi.fn();
      constructor(callback: ResizeObserverCallback) {
        mocks.resizeCallbacks.push(callback);
      }
    },
  );
});

describe("PtyTerminalView mobile input", () => {
  it("leaves unrelated modifiers armed for standard PTY views", async () => {
    useShellModifiersStore.getState().toggleCtrl();
    const view = render(<PtyTerminalView startSession={startSession} />);
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    mocks.terminals[0].onData.mock.calls[0][0]("c");
    expect(new TextDecoder().decode(mocks.sockets[0].send.mock.calls[0][0])).toBe("c");
    view.unmount();
    expect(useShellModifiersStore.getState().ctrl.latched).toBe(true);
  });

  it("clears modifiers when mobile control ownership starts, changes, or ends", async () => {
    mocks.getAgentLoginStatus.mockResolvedValue(session);
    useShellModifiersStore.getState().toggleCtrl();
    const view = render(
      <PtyTerminalView
        startSession={startSession}
        sessionId="session-1"
        ownerId="tab-1"
        mobileControls
      />,
    );
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    expect(useShellModifiersStore.getState().ctrl.latched).toBe(false);
    fireEvent.click(screen.getByTestId("keybar-key-ctrl"));
    view.rerender(
      <PtyTerminalView
        startSession={startSession}
        sessionId="session-1"
        ownerId="tab-2"
        mobileControls
      />,
    );
    expect(useShellModifiersStore.getState().ctrl.latched).toBe(false);
    fireEvent.click(screen.getByTestId("keybar-key-shift"));
    view.unmount();
    expect(useShellModifiersStore.getState().shift.latched).toBe(false);
  });

  it("routes shortcut and modified physical input through its own socket and focus target", async () => {
    mocks.getAgentLoginStatus.mockResolvedValue(session);
    render(<PtyTerminalView startSession={startSession} sessionId="session-1" mobileControls />);
    // This instance attaches through the provided identity.
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    mocks.sockets[0].send.mockClear();
    fireEvent.click(screen.getByTestId("keybar-key-ctrl-c"));
    expect(new TextDecoder().decode(mocks.sockets[0].send.mock.calls[0][0])).toBe("\x03");
    expect(mocks.terminals[0].focus).toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("keybar-key-ctrl"));
    mocks.terminals[0].onData.mock.calls[0][0]("u");
    expect(new TextDecoder().decode(mocks.sockets[0].send.mock.calls[1][0])).toBe("\x15");
    expect(useShellModifiersStore.getState().ctrl.latched).toBe(false);
  });
});

afterEach(() => {
  cleanup();
  Reflect.deleteProperty(document, "fonts");
  vi.unstubAllGlobals();
});

describe("PtyTerminalView lifecycle", () => {
  it("stops a standard-dialog session when the view unmounts", async () => {
    const view = render(<PtyTerminalView startSession={startSession} />);

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    view.unmount();

    await waitFor(() => expect(mocks.stopAgentLogin).toHaveBeenCalledWith("session-1"));
  });

  it("detaches a quick-tab session without stopping it", async () => {
    const view = render(
      <PtyTerminalView
        startSession={startSession}
        lifecycle="detach-on-unmount"
        ownerId="tab-1"
        clientId="6f2d7f2d-0d0c-4c9b-8b73-1c53a5ed5b6b"
      />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    view.unmount();
    await act(async () => {});

    expect(mocks.stopAgentLogin).not.toHaveBeenCalled();
    expect(mocks.sockets[0]?.close).toHaveBeenCalledTimes(1);
  });

  it("reports a detached late start so the tab retains its session identity", async () => {
    let resolveStart: ((value: typeof session) => void) | undefined;
    const start = vi.fn(
      () =>
        new Promise<typeof session>((resolve) => {
          resolveStart = resolve;
        }),
    );
    const onStateChange = vi.fn();
    const view = render(
      <PtyTerminalView
        startSession={start}
        lifecycle="detach-on-unmount"
        ownerId="tab-late-start"
        onStateChange={onStateChange}
      />,
    );

    await waitFor(() => expect(start).toHaveBeenCalled());
    view.unmount();
    await act(async () => resolveStart?.(session));

    expect(onStateChange).toHaveBeenLastCalledWith({
      status: "running",
      sessionId: "session-1",
      exitCode: null,
      error: null,
    });
    expect(mocks.stopAgentLogin).not.toHaveBeenCalled();
  });

  it("attaches to an existing session without starting or stopping it on detach", async () => {
    mocks.getAgentLoginStatus.mockResolvedValueOnce(session);
    const start = vi.fn(startSession);
    const view = render(
      <PtyTerminalView
        startSession={start}
        sessionId="session-1"
        lifecycle="detach-on-unmount"
        ownerId="tab-1"
      />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    expect(start).not.toHaveBeenCalled();
    expect(mocks.getAgentLoginStatus).toHaveBeenCalledWith("session-1");
    // The session still has the size of its previous viewer.
    await waitFor(() =>
      expect(mocks.resizeAgentLogin).toHaveBeenCalledWith("session-1", {
        cols: mocks.terminals[0].cols,
        rows: mocks.terminals[0].rows,
      }),
    );
    view.unmount();
    expect(mocks.stopAgentLogin).not.toHaveBeenCalled();
  });
});

describe("PtyTerminalView lifecycle races", () => {
  it("stops a detached start that is explicitly cancelled after unmount", async () => {
    let resolveStart: ((value: typeof session) => void) | undefined;
    const start = vi.fn(
      () =>
        new Promise<typeof session>((resolve) => {
          resolveStart = resolve;
        }),
    );
    const view = render(
      <PtyTerminalView startSession={start} lifecycle="detach-on-unmount" ownerId="tab-pending" />,
    );
    await waitFor(() => expect(start).toHaveBeenCalled());

    view.unmount();
    cancelPtyTerminalStart("tab-pending");
    await act(async () => resolveStart?.(session));

    await waitFor(() => expect(mocks.stopAgentLogin).toHaveBeenCalledWith("session-1"));
  });

  it("does not claim the first StrictMode mount after a detached replay", async () => {
    const start = vi.fn(startSession);
    const view = render(
      <StrictMode>
        <PtyTerminalView startSession={start} lifecycle="detach-on-unmount" ownerId="tab-1" />
      </StrictMode>,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    expect(start).toHaveBeenCalledTimes(2);
    expect(mocks.stopAgentLogin).not.toHaveBeenCalled();
    view.unmount();
  });

  it("stops a superseded StrictMode start in the standard dialog lifecycle", async () => {
    const resolvers: Array<(value: typeof session) => void> = [];
    const start = vi.fn(
      () =>
        new Promise<typeof session>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const view = render(
      <StrictMode>
        <PtyTerminalView startSession={start} />
      </StrictMode>,
    );

    await waitFor(() => expect(start).toHaveBeenCalledTimes(2));
    await act(async () => resolvers[0]?.(session));
    await waitFor(() => expect(mocks.stopAgentLogin).toHaveBeenCalledWith("session-1"));

    await act(async () => resolvers[1]?.(session));
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    view.unmount();
  });

  it("reports a missing attached session without attempting replacement", async () => {
    mocks.getAgentLoginStatus.mockRejectedValueOnce({ status: 404 });
    const onStateChange = vi.fn();
    const start = vi.fn(startSession);
    const view = render(
      <PtyTerminalView
        startSession={start}
        sessionId="missing-session"
        lifecycle="detach-on-unmount"
        onStateChange={onStateChange}
      />,
    );

    await waitFor(() =>
      expect(onStateChange).toHaveBeenLastCalledWith({
        status: "exited",
        sessionId: "missing-session",
        exitCode: null,
        error: "Session is no longer available.",
      }),
    );
    expect(start).not.toHaveBeenCalled();
    expect(mocks.sockets).toHaveLength(0);
    view.unmount();
  });
});

describe("PtyTerminalView resize lifecycle", () => {
  it("disarms resize after a WebSocket exit", async () => {
    const onStateChange = vi.fn();
    const view = render(
      <PtyTerminalView startSession={startSession} onStateChange={onStateChange} />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    act(() => {
      mocks.sockets[0]?.onmessage?.({
        data: JSON.stringify({ type: "exit", exit_code: 7 }),
      } as MessageEvent);
    });

    expect(onStateChange).toHaveBeenLastCalledWith({
      status: "exited",
      sessionId: "session-1",
      exitCode: 7,
      error: null,
    });

    mocks.resizeAgentLogin.mockClear();
    act(() => mocks.resizeCallbacks[0]?.([], {} as ResizeObserver));
    expect(mocks.resizeAgentLogin).not.toHaveBeenCalled();
    view.unmount();
  });

  it("disarms resize after the WebSocket closes", async () => {
    const view = render(<PtyTerminalView startSession={startSession} />);

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    mocks.sockets[0]?.onclose?.();
    act(() => mocks.resizeCallbacks[0]?.([], {} as ResizeObserver));

    expect(mocks.resizeAgentLogin).not.toHaveBeenCalled();
    view.unmount();
  });

  it("preserves live stream error handling", async () => {
    const onStateChange = vi.fn();
    const view = render(
      <PtyTerminalView startSession={startSession} onStateChange={onStateChange} />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    act(() => mocks.sockets[0]?.onerror?.());

    expect(onStateChange).toHaveBeenLastCalledWith({
      status: "error",
      sessionId: "session-1",
      exitCode: null,
      error: expect.any(String),
    });
    mocks.resizeAgentLogin.mockClear();
    act(() => mocks.resizeCallbacks[0]?.([], {} as ResizeObserver));
    expect(mocks.resizeAgentLogin).not.toHaveBeenCalled();
    view.unmount();
  });
});

describe("PtyTerminalView stream generation", () => {
  it("ignores disposed stream events after cleanup and replacement", async () => {
    mocks.MockWebSocket.autoOpen = false;
    const onStateChange = vi.fn();
    const firstStart = vi.fn(startSession);
    const replacementSession = { ...session, session_id: "session-2" };
    const replacementStart = vi.fn(() => Promise.resolve(replacementSession));
    const view = render(
      <PtyTerminalView
        startSession={firstStart}
        initialInput="echo stale-input\n"
        lifecycle="detach-on-unmount"
        ownerId="tab-old"
        onStateChange={onStateChange}
      />,
    );
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    await waitFor(() => expect(onStateChange).toHaveBeenCalled());
    const oldSocket = mocks.sockets[0]!;
    const oldTerminal = mocks.terminals[0]!;
    const oldOpenListener = oldSocket.openListeners[0]!;
    const oldError = oldSocket.onerror;
    const oldClose = oldSocket.onclose;
    const oldMessage = oldSocket.onmessage;
    view.rerender(
      <PtyTerminalView
        startSession={replacementStart}
        initialInput="echo stale-input\n"
        lifecycle="detach-on-unmount"
        ownerId="tab-old"
        onStateChange={onStateChange}
      />,
    );
    await waitFor(() => expect(mocks.sockets).toHaveLength(2));
    await waitFor(() => expect(replacementStart).toHaveBeenCalled());
    onStateChange.mockClear();
    const replacementSocket = mocks.sockets[1]!;
    const replacementTerminal = mocks.terminals[1]!;

    act(() => {
      oldError?.();
      oldClose?.();
      oldMessage?.({ data: Uint8Array.from([1, 2, 3]).buffer } as MessageEvent);
      oldMessage?.({ data: JSON.stringify({ type: "exit", exit_code: 7 }) } as MessageEvent);
      oldOpenListener(new Event("open"));
    });

    expect(onStateChange).not.toHaveBeenCalled();
    expect(oldTerminal.write).not.toHaveBeenCalled();
    expect(replacementTerminal.write).not.toHaveBeenCalled();
    expect(oldSocket.send).not.toHaveBeenCalled();
    expect(replacementSocket.send).not.toHaveBeenCalled();

    mocks.resizeAgentLogin.mockClear();
    act(() => mocks.resizeCallbacks[1]?.([], {} as ResizeObserver));
    expect(mocks.resizeAgentLogin).toHaveBeenCalledWith("session-2", {
      cols: 80,
      rows: 24,
    });
    view.unmount();
  });
});

describe("PtyTerminalView initial input", () => {
  it("sends initial input only when a new session is started", async () => {
    const view = render(
      <PtyTerminalView startSession={startSession} initialInput={"echo NEW_SESSION\n"} />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    await waitFor(() =>
      expect(mocks.sockets[0]?.send).toHaveBeenCalledWith(
        new TextEncoder().encode("echo NEW_SESSION\n"),
      ),
    );
    view.unmount();

    mocks.sockets.length = 0;
    mocks.getAgentLoginStatus.mockResolvedValueOnce(session);
    const attached = render(
      <PtyTerminalView
        startSession={startSession}
        sessionId="session-1"
        lifecycle="detach-on-unmount"
        initialInput={"echo SHOULD_NOT_SEND\n"}
      />,
    );

    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    expect(mocks.sockets[0]?.send.mock.calls).toEqual([
      [JSON.stringify({ type: "resize", cols: 80, rows: 24 })],
    ]);
    attached.unmount();
  });
});

describe("PtyTerminalView late application font", () => {
  it("refits and resizes the PTY after its application font loads", async () => {
    render(<PtyTerminalView startSession={startSession} />);
    await waitFor(() => expect(mocks.sockets).toHaveLength(1));
    expect(mocks.fits[0]?.fit).toHaveBeenCalledTimes(1);

    mocks.nextFitSize.current = { cols: 92, rows: 21 };
    act(() => finishLoading("Monaspace Neon"));

    await waitFor(() =>
      expect(mocks.resizeAgentLogin).toHaveBeenCalledWith("session-1", {
        cols: 92,
        rows: 21,
      }),
    );
    expect(mocks.fits[0]?.fit).toHaveBeenCalledTimes(2);
    expect(mocks.sockets[0]?.send).toHaveBeenCalledWith(
      JSON.stringify({ type: "resize", cols: 92, rows: 21 }),
    );
  });

  it("sends the corrected size when the application font loads before shell startup resolves", async () => {
    let resolveStart: ((value: typeof session) => void) | undefined;
    const start = vi.fn(
      () =>
        new Promise<typeof session>((resolve) => {
          resolveStart = resolve;
        }),
    );
    render(<PtyTerminalView startSession={start} />);
    await waitFor(() => expect(start).toHaveBeenCalledOnce());

    mocks.nextFitSize.current = { cols: 96, rows: 19 };
    act(() => finishLoading("Monaspace Neon"));
    expect(mocks.resizeAgentLogin).not.toHaveBeenCalled();

    await act(async () => resolveStart?.(session));
    await waitFor(() =>
      expect(mocks.resizeAgentLogin).toHaveBeenCalledWith("session-1", {
        cols: 96,
        rows: 19,
      }),
    );
  });
});
