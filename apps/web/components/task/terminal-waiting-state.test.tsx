import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { PassthroughTerminal } from "./passthrough-terminal";

const STARTING = "task:startingWorkspace";
const CONNECTING = "task:connectingTerminal";
const NOT_READY = { code: 1013, reason: "workspace_not_ready" };

const { store, terminal, restoration } = vi.hoisted(() => {
  const listeners = new Set<() => void>();
  const store = {
    state: {} as Record<string, unknown>,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    patch: (next: Record<string, unknown>) => {
      store.state = { ...store.state, ...next };
      listeners.forEach((listener) => listener());
    },
  };
  const subscribe = () => ({ dispose: () => {} });
  const terminal = {
    rows: 24,
    options: { fontFamily: "monospace", fontSize: 13 },
    clearTextureAtlas: vi.fn(),
    textarea: { focus: vi.fn() },
    buffer: { active: { type: "normal", viewportY: 0, baseY: 0 }, onBufferChange: subscribe },
    onScroll: subscribe,
    onWriteParsed: subscribe,
    onResize: subscribe,
    reset: vi.fn(),
    refresh: vi.fn(),
    loadAddon: vi.fn(),
  };
  return { store, terminal, restoration: { status: null as string | null } };
});

vi.mock("@xterm/addon-attach", () => ({
  AttachAddon: class {
    dispose = vi.fn();
  },
}));
vi.mock("@/components/state-provider", async () => {
  const { useSyncExternalStore } = await import("react");
  return {
    useAppStore: (selector: (state: unknown) => unknown) =>
      useSyncExternalStore(store.subscribe, () => selector(store.state)),
  };
});
vi.mock("@/components/theme/app-theme", () => ({ useTheme: () => ({ resolvedTheme: "dark" }) }));
vi.mock("@/hooks/domains/session/use-session", () => ({ useSession: () => ({}) }));
vi.mock("@/hooks/domains/session/use-workspace-restoration", () => ({
  useWorkspaceRestoration: () => restoration,
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: true }),
}));
vi.mock("@/hooks/use-clarification-escape-guard", () => ({
  useClarificationEscapeGuard: () => {},
}));
vi.mock("@/hooks/use-terminal-link-handler", () => ({ useTerminalLinkHandler: () => undefined }));
vi.mock("@/hooks/use-panel-search", () => ({ usePanelSearch: () => {} }));
vi.mock("./use-terminal-busy-tracking", () => ({ useTerminalBusyTracking: () => {} }));
vi.mock("./use-touch-scroll", () => ({ useTouchScroll: () => {} }));
vi.mock("./use-terminal-theme", () => ({ useTerminalTheme: () => {} }));
vi.mock("./use-terminal-search", () => ({
  useTerminalSearch: () => ({ isOpen: false, open: vi.fn(), close: vi.fn() }),
}));
vi.mock("./terminal-search-bar", () => ({ TerminalSearchBar: () => null }));
vi.mock("./workspace-unavailable", () => ({ WorkspaceUnavailable: () => null }));
vi.mock("./use-passthrough-terminal", async (importOriginal) => {
  const { useEffect } = await import("react");
  return {
    ...(await importOriginal<typeof import("./use-passthrough-terminal")>()),
    useTerminalInit: (options: {
      xtermRef: { current: unknown };
      fitAddonRef: { current: unknown };
      onReady: () => void;
    }) => {
      useEffect(() => {
        options.xtermRef.current = terminal;
        options.fitAddonRef.current = { fit: () => {} };
        options.onReady();
      }, []);
    },
    useFitAndResize: () => terminal.refresh,
  };
});
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

class ControlledSocket extends EventTarget {
  static OPEN = 1;
  static CLOSING = 2;
  static instances: ControlledSocket[] = [];
  readyState = 0;
  onopen: (() => void) | null = null;
  onclose: ((event: CloseEvent) => void) | null = null;
  close = vi.fn(() => {
    this.readyState = 3;
  });
  constructor() {
    super();
    ControlledSocket.instances.push(this);
  }
  open() {
    this.readyState = ControlledSocket.OPEN;
    this.onopen?.();
  }
  drop(event: { code: number; reason: string }) {
    this.readyState = 3;
    this.onclose?.(event as CloseEvent);
  }
}

const sockets = () => ControlledSocket.instances;
const latest = () => sockets()[sockets().length - 1];
const advance = (ms: number) => act(() => void vi.advanceTimersByTime(ms));
const label = () => screen.queryByTestId("passthrough-loading")?.textContent ?? null;

function markReady(sessionId: string, updatedAt: string) {
  const agentctl = store.state.sessionAgentctl as { itemsBySessionId: object };
  act(() =>
    store.patch({
      sessionAgentctl: {
        itemsBySessionId: {
          ...agentctl.itemsBySessionId,
          [sessionId]: { status: "ready", agentExecutionId: "exec-1", updatedAt },
        },
      },
    }),
  );
}

function renderWaitingShell() {
  render(<PassthroughTerminal mode="shell" environmentId="env-1" terminalId="shell-1" />);
  advance(150);
  act(() => {
    latest().open();
    latest().drop(NOT_READY);
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("WebSocket", ControlledSocket);
  restoration.status = null;
  terminal.options = { fontFamily: "monospace", fontSize: 13 };
  store.state = {
    tasks: { activeSessionId: "session-1" },
    taskSessions: { items: {} },
    userSettings: {},
    environmentIdBySessionId: { "session-1": "env-1", "session-2": "env-2" },
    sessionAgentctl: { itemsBySessionId: {} },
  };
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  terminal.textarea.focus.mockClear();
  ControlledSocket.instances = [];
});

it("keeps the starting label through not-ready attempts until the shell sends output", () => {
  renderWaitingShell();
  expect(label()).toBe(STARTING);
  for (let i = 0; i < 3; i += 1) {
    advance(2_000);
    act(() => latest().open());
    expect(label()).toBe(STARTING);
    act(() => latest().drop(NOT_READY));
    expect(label()).toBe(STARTING);
  }
  advance(2_000);
  act(() => latest().open());
  act(() => void latest().dispatchEvent(new Event("message")));
  expect(label()).toBeNull();
});

it("treats a silent connection as usable once it is stable", () => {
  renderWaitingShell();
  advance(300);
  act(() => latest().open());
  advance(499);
  expect(label()).toBe(STARTING);
  advance(1);
  expect(label()).toBeNull();
});

it("returns to the connecting label after an abnormal close", () => {
  renderWaitingShell();
  advance(300);
  act(() => latest().drop({ code: 1006, reason: "" }));
  expect(label()).toBe(CONNECTING);
});

it("attempts at once when its own environment becomes ready", () => {
  renderWaitingShell();
  markReady("session-2", "t1");
  expect(sockets()).toHaveLength(1);
  markReady("session-1", "t1");
  expect(sockets()).toHaveLength(2);

  act(() => latest().open());
  act(() => void latest().dispatchEvent(new Event("message")));
  markReady("session-1", "t2");
  advance(5_000);
  expect(sockets()).toHaveLength(2);
  expect(latest().close).not.toHaveBeenCalled();
});

it("does not focus, clear loading, or call onWsReady on an unconfirmed first 1013 attempt", () => {
  const onWsReady = vi.fn();
  render(
    <PassthroughTerminal
      mode="shell"
      environmentId="env-1"
      terminalId="shell-1"
      autoFocus
      onWsReady={onWsReady}
    />,
  );
  advance(150);
  act(() => latest().open());
  expect(label()).toBe(CONNECTING);
  expect(terminal.textarea.focus).not.toHaveBeenCalled();
  expect(onWsReady).not.toHaveBeenCalled();

  act(() => latest().drop(NOT_READY));
  expect(label()).toBe(STARTING);
  expect(terminal.textarea.focus).not.toHaveBeenCalled();
  expect(onWsReady).not.toHaveBeenCalled();

  advance(300);
  act(() => latest().open());
  act(() => void latest().dispatchEvent(new Event("message")));
  expect(label()).toBeNull();
  expect(terminal.textarea.focus).toHaveBeenCalledTimes(1);
  expect(onWsReady).toHaveBeenCalledTimes(1);
  expect(onWsReady).toHaveBeenCalledWith(latest());
});

it("resets waiting state when switching targets and returning", () => {
  const view = render(
    <PassthroughTerminal mode="shell" environmentId="env-1" terminalId="shell-1" />,
  );
  advance(150);
  act(() => {
    latest().open();
    latest().drop(NOT_READY);
  });
  expect(label()).toBe(STARTING);

  view.rerender(<PassthroughTerminal mode="shell" environmentId="env-2" terminalId="shell-1" />);
  expect(label()).toBe(CONNECTING);

  view.rerender(<PassthroughTerminal mode="shell" environmentId="env-1" terminalId="shell-1" />);
  expect(label()).toBe(CONNECTING);
});

it("keeps the initial mount delay when the environment is already ready in the store", () => {
  markReady("session-1", "t0");
  render(<PassthroughTerminal mode="shell" environmentId="env-1" terminalId="shell-1" />);
  expect(sockets()).toHaveLength(0);
  advance(149);
  expect(sockets()).toHaveLength(0);
  advance(1);
  expect(sockets()).toHaveLength(1);
});
