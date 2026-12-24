import { Terminal } from "@xterm/xterm";
import { AttachAddon } from "@xterm/addon-attach";
import { log } from "./terminal-debug";

export function teardownWebSocket(
  stopReconnectLoop: () => void,
  attachAddonRef: React.MutableRefObject<AttachAddon | null>,
  wsRef: React.MutableRefObject<WebSocket | null>,
): void {
  log("WebSocket cleanup");
  stopReconnectLoop();
  if (attachAddonRef.current) {
    attachAddonRef.current.dispose();
    attachAddonRef.current = null;
  }
  // Only close if the connection is actually open or has completed opening.
  // Closing a CONNECTING WebSocket triggers a browser warning ("WebSocket is
  // closed before the connection is established").
  const ws = wsRef.current;
  if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CLOSING)) {
    ws.close();
  }
  wsRef.current = null;
}

export const STABLE_CONNECTION_MS = 500;
const INITIAL_COMMAND_COMPLETED_CLOSE_REASON = "initial_command_completed";

export function isUnavailableTerminalTarget(event: Pick<CloseEvent, "code" | "reason">): boolean {
  return (
    event.code === 1000 &&
    (event.reason === "environment_not_found" ||
      event.reason === "terminal_runtime_upgrade_required")
  );
}

function isPermanentClose(event: CloseEvent): boolean {
  return (
    isUnavailableTerminalTarget(event) ||
    (event.code === 1000 && event.reason === INITIAL_COMMAND_COMPLETED_CLOSE_REASON)
  );
}

export function isWorkspaceNotReady(event: Pick<CloseEvent, "code" | "reason">): boolean {
  return event.code === 1013 && event.reason === "workspace_not_ready";
}

const MAX_RECONNECT_DELAY_MS = 2000;

export function reconnectDelayMs(attempt: number): number {
  return Math.min(MAX_RECONNECT_DELAY_MS, 300 * 2 ** Math.min(attempt, 3));
}

type ConnectWebSocketFn = (opts: {
  sessionId?: string;
  environmentId?: string;
  wsBaseUrl: string;
  mode: "agent" | "shell";
  terminalId: string | undefined;
  label: string | undefined;
  terminal: Terminal;
  fitAndResize: (force?: boolean) => void;
  wsRef: React.MutableRefObject<WebSocket | null>;
  attachAddonRef: React.MutableRefObject<AttachAddon | null>;
  isMountedCheck: () => boolean;
  onTimeout: (id: ReturnType<typeof setTimeout>) => void;
  onConnected: () => void;
  onSocketClose: (event: CloseEvent) => void;
  manualInputRouting?: boolean;
  onWsReady?: (ws: WebSocket) => void;
}) => void;

export type ReconnectLoopOptions = {
  sessionId?: string;
  environmentId?: string;
  wsBaseUrl: string;
  mode: "agent" | "shell";
  terminalId: string | undefined;
  label: string | undefined;
  terminal: Terminal;
  fitAndResize: (force?: boolean) => void;
  wsRef: React.MutableRefObject<WebSocket | null>;
  attachAddonRef: React.MutableRefObject<AttachAddon | null>;
  onConnected: () => void;
  onDisconnected?: (event: CloseEvent) => void;
  connectWebSocket: ConnectWebSocketFn;
  manualInputRouting?: boolean;
  onWsReady?: (ws: WebSocket) => void;
};

export type ReconnectLoop = {
  stop: () => void;
  /** Attempts now if the terminal is waiting and the page is visible. */
  wake: () => void;
};

function isPageVisible(): boolean {
  return document.visibilityState !== "hidden";
}

export function startReconnectLoop(options: ReconnectLoopOptions): ReconnectLoop {
  const { terminal, onConnected, onDisconnected, connectWebSocket } = options;
  let isMounted = true;
  let connectTimeout: ReturnType<typeof setTimeout> | null = null;
  let settleTimeout: ReturnType<typeof setTimeout> | null = null;
  let stableOpenTimeout: ReturnType<typeof setTimeout> | null = null;
  let retryAttempt = 0;
  let hasAttempted = false;
  // True from the start of an attempt until its socket closes.
  let hasSocket = false;

  const cancelPendingConnect = () => {
    if (connectTimeout) clearTimeout(connectTimeout);
    connectTimeout = null;
  };

  const cancelStableTimer = () => {
    if (stableOpenTimeout) clearTimeout(stableOpenTimeout);
    stableOpenTimeout = null;
  };

  const wake = () => {
    if (!isMounted || hasSocket || !hasAttempted || !isPageVisible()) return;
    retryAttempt = 0;
    connect();
  };

  const handleVisibilityChange = () => {
    // A hidden page still makes its first attempt so script terminals start.
    if (!isPageVisible() && hasAttempted) cancelPendingConnect();
    else wake();
  };

  const stop = () => {
    isMounted = false;
    cancelPendingConnect();
    cancelStableTimer();
    if (settleTimeout) clearTimeout(settleTimeout);
    document.removeEventListener("visibilitychange", handleVisibilityChange);
    window.removeEventListener("focus", wake);
  };

  const handleSocketClose = (event: CloseEvent) => {
    if (!isMounted) return;
    hasSocket = false;
    onDisconnected?.(event);
    cancelStableTimer();
    if (isPermanentClose(event)) {
      log("Terminal target ended; stopping reconnect loop", {
        code: event.code,
        reason: event.reason,
      });
      stop();
      return;
    }
    if (!isPageVisible()) return;
    const nextDelay = reconnectDelayMs(retryAttempt);
    retryAttempt += 1;
    log("Scheduling reconnect", { attempt: retryAttempt, delayMs: nextDelay, code: event.code });
    connectTimeout = setTimeout(connect, nextDelay);
  };

  function connect() {
    cancelPendingConnect();
    hasAttempted = true;
    hasSocket = true;
    // The backend replays the PTY buffer whenever a terminal WebSocket
    // reconnects. Clear the existing xterm contents first so replay replaces
    // the visible terminal instead of appending duplicate prompt lines.
    terminal.reset();
    connectWebSocket({
      ...options,
      isMountedCheck: () => isMounted,
      onTimeout: (id) => {
        settleTimeout = id;
      },
      onConnected: () => {
        cancelStableTimer();
        stableOpenTimeout = setTimeout(() => {
          retryAttempt = 0;
          stableOpenTimeout = null;
        }, STABLE_CONNECTION_MS);
        onConnected();
      },
      onSocketClose: handleSocketClose,
    });
  }

  document.addEventListener("visibilitychange", handleVisibilityChange);
  window.addEventListener("focus", wake);
  connectTimeout = setTimeout(connect, 150);

  return { stop, wake };
}
