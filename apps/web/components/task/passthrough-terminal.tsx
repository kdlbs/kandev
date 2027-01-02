"use client";

import React, { useRef, useCallback, useEffect, useMemo, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { AttachAddon } from "@xterm/addon-attach";
import { WebglAddon } from "@xterm/addon-webgl";
import "@xterm/xterm/css/xterm.css";
import { PanelLoadingState } from "@/components/panel-loading-state";
import { useAppStore } from "@/components/state-provider";
import { useSession } from "@/hooks/domains/session/use-session";
import { useTheme } from "@/components/theme/app-theme";
import { isEnvironmentEnded, isSessionEnded } from "@/lib/session-environment-ended";
import { getBackendConfig } from "@/lib/config";
import { useTerminalLinkHandler } from "@/hooks/use-terminal-link-handler";
import { buildTerminalFontFamily } from "@/lib/terminal/terminal-font";
import {
  MIN_WIDTH,
  MIN_HEIGHT,
  useTerminalInit,
  useWebSocketConnection,
  useSendResize,
  useSendInput,
  useFitAndResize,
} from "./use-passthrough-terminal";
import { useTouchScroll } from "./use-touch-scroll";
import { useTerminalSearch } from "./use-terminal-search";
import { TerminalSearchBar } from "./terminal-search-bar";
import { usePanelSearch } from "@/hooks/use-panel-search";
import { useTerminalBusyTracking } from "./use-terminal-busy-tracking";
import { useTerminalFontLoad } from "./use-terminal-font-load";
import { useTerminalFontOptions } from "./use-terminal-font-options";
import { useTerminalTheme } from "./use-terminal-theme";
import { useTranslation } from "react-i18next";
import { useClarificationEscapeGuard } from "@/hooks/use-clarification-escape-guard";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  useWorkspaceRestoration,
  type WorkspaceRestorationResult,
} from "@/hooks/domains/session/use-workspace-restoration";
import { WorkspaceUnavailable } from "./workspace-unavailable";
import { isUnavailableTerminalTarget } from "./ws-reconnect";
import { useTerminalWaitingState, useWakeOnWorkspaceReady } from "./use-terminal-waiting-state";
import { TerminalJumpToLatest } from "./terminal-jump-to-latest";

type BaseProps = {
  autoFocus?: boolean;
  pendingCommand?: string | null;
  onCommandSent?: () => void;
  /** Called once the xterm instance is created. Mobile uses this to register
   * the active key-bar input target. Desktop ignores. */
  onXtermReady?: (xterm: Terminal) => void;
  /** Skip the WebGL renderer addon and use xterm's canvas renderer instead.
   * WebGL miscomputes glyph atlas scaling on mobile (notably after a
   * desktop→mobile responsive switch) and renders text at multiples of the
   * intended font size. Mobile callers should pass true. */
  disableWebgl?: boolean;
  /** When true, the AttachAddon is configured receive-only — incoming PTY
   * data still flows to the terminal display, but the consumer is responsible
   * for forwarding xterm.onData to the WebSocket. Mobile sets this so the
   * key-bar's modifier transforms can run before bytes go on the wire. */
  manualInputRouting?: boolean;
  /** Fires when the dedicated terminal WebSocket reaches the OPEN state.
   * Mobile uses this to register a key-bar sender that writes raw bytes
   * directly to this terminal's socket. */
  onWsReady?: (ws: WebSocket) => void;
  /** Optional touch-scroll override. Coarse-pointer shell terminals enable
   * touch scrolling by default, while fine pointers never install the custom
   * handler. */
  enableTouchScroll?: boolean;
};
type AgentTerminalProps = BaseProps & { mode: "agent"; sessionId?: string | null; label?: string };
type ShellTerminalProps = BaseProps & {
  mode: "shell";
  environmentId: string | null | undefined;
  terminalId: string;
  label?: string;
};
type PassthroughTerminalProps = AgentTerminalProps | ShellTerminalProps;

/**
 * PassthroughTerminal provides direct terminal interaction with an agent CLI.
 *
 * Design: Dedicated Binary WebSocket + AttachAddon
 * - Uses dedicated WebSocket routes for session-scoped agent terminals and env-scoped shells
 * - Raw binary frames bypass JSON encoding/decoding latency
 * - AttachAddon (official xterm.js addon) handles the bridging
 * - Unicode11Addon enables proper unicode character support
 * - Resize commands sent via binary protocol: [0x01][JSON {cols, rows}]
 */
function useTerminalRefs() {
  return {
    terminalRef: useRef<HTMLDivElement>(null),
    xtermRef: useRef<Terminal | null>(null),
    fitAddonRef: useRef<FitAddon | null>(null),
    wsRef: useRef<WebSocket | null>(null),
    attachAddonRef: useRef<AttachAddon | null>(null),
    isInitializedRef: useRef(false),
    lastDimensionsRef: useRef({ cols: 0, rows: 0 }),
    resizeTimeoutRef: useRef<ReturnType<typeof setTimeout> | null>(null),
    webglAddonRef: useRef<WebglAddon | null>(null),
  };
}

function useXtermSearchIntegration(
  xtermRef: React.RefObject<Terminal | null>,
  isTerminalReady: boolean,
  containerRef: React.RefObject<HTMLDivElement | null>,
) {
  const search = useTerminalSearch({ xtermRef, isTerminalReady });
  const onFindInPanelRef = useRef<(() => void) | undefined>(search.open);
  useEffect(() => {
    onFindInPanelRef.current = search.open;
  }, [search.open]);
  usePanelSearch({
    containerRef,
    isOpen: search.isOpen,
    onOpen: search.open,
    onClose: search.close,
  });
  return { search, onFindInPanelRef };
}

function useXtermSearchForContainer(
  xtermRef: ReturnType<typeof useTerminalRefs>["xtermRef"],
  isTerminalReady: boolean,
) {
  const containerRef = useRef<HTMLDivElement>(null);
  const { search, onFindInPanelRef } = useXtermSearchIntegration(
    xtermRef,
    isTerminalReady,
    containerRef,
  );
  return { containerRef, search, onFindInPanelRef };
}

const WS_BASE_URL_FALLBACK = "ws://localhost:38429";
function useWsBaseUrl() {
  return useMemo(() => {
    try {
      const url = new URL(getBackendConfig().apiBaseUrl);
      return `${url.protocol === "https:" ? "wss:" : "ws:"}//${url.host}`;
    } catch {
      return WS_BASE_URL_FALLBACK;
    }
  }, []);
}

/**
 * Decide whether the WS effect should attempt to open a terminal connection.
 *
 * Agent terminals connect as soon as the session identity is known. The
 * backend owns workspace readiness and passthrough process recovery; gating
 * on the client's one-shot agentctl status can strand cold subscribers.
 *
 * Shell terminals route by env on the backend; the env handler lazy-creates
 * the execution and waits for remote readiness server-side, so the client
 * only needs the env id. No session involvement.
 */
export function computeCanConnect(
  mode: "agent" | "shell",
  connectionID: string | null | undefined,
  sessionId: string | null | undefined,
  environmentEnded = false,
  workspaceReady = false,
): boolean {
  if (!connectionID) return false;
  if (mode === "agent") return Boolean(sessionId);
  // The env handler refuses a shell for a dead environment until the workspace
  // admission flow has recreated or reattached its retained execution.
  return workspaceReady || !environmentEnded;
}

export function resolveTouchScrollEnabled(
  mode: "agent" | "shell",
  isFinePointer: boolean,
  requested?: boolean,
): boolean {
  if (isFinePointer) return false;
  return requested ?? mode === "shell";
}

export { isEnvironmentEnded, isSessionEnded };

export function shouldGuardPassthroughEscape(
  event: KeyboardEvent,
  textarea: HTMLTextAreaElement | undefined,
  isConnected = true,
): boolean {
  if (
    !isConnected ||
    event.key !== "Escape" ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey
  ) {
    return false;
  }
  const activeElement = typeof document === "undefined" ? null : document.activeElement;
  // The activeElement fallback covers synthetic events whose target and focus diverge.
  return event.target === textarea || activeElement === textarea;
}

/**
 * What the pane should render. Exported so every state can be asserted without
 * mounting xterm.
 *
 * This is a named function rather than two inline conditions because the
 * loading overlay is opaque and full-bleed: any state that leaves
 * `isConnected` false while the terminal will never connect renders a
 * "connecting…" spinner that is actively false. Deciding it in one place makes
 * "ended outranks connecting" something a test can pin down.
 */
export function computeTerminalPaneState(
  mode: "agent" | "shell",
  environmentEnded: boolean,
  isConnected: boolean,
  workspaceReady = false,
  isUnavailable = false,
): "connected" | "connecting" | "ended" {
  if (isUnavailable) return "ended";
  if (mode === "shell" && environmentEnded && !workspaceReady) return "ended";
  return isConnected ? "connected" : "connecting";
}

function PassthroughJumpToLatest({
  terminal,
  mode,
  paneState,
  restorationStatus,
  searchOpen,
}: {
  terminal: Terminal | null;
  mode: "agent" | "shell";
  paneState: ReturnType<typeof computeTerminalPaneState>;
  restorationStatus: WorkspaceRestorationResult["status"];
  searchOpen: boolean;
}) {
  return (
    <TerminalJumpToLatest
      terminal={terminal}
      enabled={
        mode === "shell" &&
        paneState === "connected" &&
        (!restorationStatus || restorationStatus === "ready") &&
        !searchOpen
      }
    />
  );
}

/** Reads the two store slices `isEnvironmentEnded` needs. */
function useEnvironmentEnded(environmentId: string | null | undefined): boolean {
  return useAppStore((state) =>
    isEnvironmentEnded(
      environmentId,
      Object.fromEntries(Object.entries(state.taskSessions.items).map(([id, s]) => [id, s?.state])),
      state.environmentIdBySessionId,
    ),
  );
}

type PassthroughConnectionOptions = {
  mode: "agent" | "shell";
  connectionID: string | null | undefined;
  autoFocus?: boolean;
  onXtermReady?: (xterm: Terminal) => void;
  onWsReady?: (ws: WebSocket) => void;
  xtermRef: React.MutableRefObject<Terminal | null>;
  attachAddonRef: React.MutableRefObject<AttachAddon | null>;
  wsRef: React.MutableRefObject<WebSocket | null>;
};

type PassthroughConnectionState = {
  isTerminalReady: boolean;
  terminal: Terminal | null;
  isConnected: boolean;
  isUnavailable: boolean;
  isWaiting: boolean;
  onTerminalReady: () => void;
  onConnected: () => void;
  onDisconnected: (event: CloseEvent) => void;
};

function usePassthroughConnection({
  mode,
  connectionID,
  autoFocus,
  onXtermReady,
  onWsReady,
  xtermRef,
  attachAddonRef,
  wsRef,
}: PassthroughConnectionOptions): PassthroughConnectionState {
  const [isTerminalReady, setIsTerminalReady] = useState(false);
  const [terminal, setTerminal] = useState<Terminal | null>(null);
  const onWsReadyRef = useRef(onWsReady);
  useEffect(() => {
    onWsReadyRef.current = onWsReady;
  }, [onWsReady]);
  const onTerminalReady = useCallback(() => {
    setIsTerminalReady(true);
    setTerminal(xtermRef.current);
    if (xtermRef.current) onXtermReady?.(xtermRef.current);
  }, [onXtermReady, xtermRef]);

  // Track which terminal target has an active WebSocket connection. The loading
  // overlay resets on target switches without needing a separate setState effect.
  const [connectedTargetId, setConnectedTargetId] = useState<string | null>(null);
  const [unavailableTargetId, setUnavailableTargetId] = useState<string | null>(null);
  const isConnected = connectionID != null && connectedTargetId === connectionID;
  const isUnavailable = connectionID != null && unavailableTargetId === connectionID;
  const { isWaiting, confirmConnected, recordClose } = useTerminalWaitingState(
    connectionID ?? null,
    wsRef,
    mode === "shell",
  );
  const passthroughEscapeGuard = useCallback(
    (event: KeyboardEvent) =>
      shouldGuardPassthroughEscape(
        event,
        xtermRef.current?.textarea,
        isConnected &&
          attachAddonRef.current !== null &&
          wsRef.current?.readyState === WebSocket.OPEN,
      ),
    [attachAddonRef, isConnected, wsRef, xtermRef],
  );
  useClarificationEscapeGuard(passthroughEscapeGuard);

  const onConnected = useCallback(() => {
    confirmConnected(() => {
      const ws = wsRef.current;
      if (ws && ws.readyState === WebSocket.OPEN) onWsReadyRef.current?.(ws);
      setConnectedTargetId(connectionID ?? null);
      if (autoFocus) xtermRef.current?.textarea?.focus({ preventScroll: true });
    });
  }, [connectionID, autoFocus, confirmConnected, wsRef, xtermRef]);
  const onDisconnected = useCallback(
    (event: CloseEvent) => {
      const disconnectedTargetId = connectionID ?? null;
      setConnectedTargetId((current) => (current === disconnectedTargetId ? null : current));
      recordClose(event);
      if (isUnavailableTerminalTarget(event)) setUnavailableTargetId(disconnectedTargetId);
    },
    [connectionID, recordClose],
  );

  return {
    isTerminalReady,
    terminal,
    isConnected,
    isUnavailable,
    isWaiting,
    onTerminalReady,
    onConnected,
    onDisconnected,
  };
}

type PassthroughEffectsOptions = {
  props: PassthroughTerminalProps;
  terminalFontFamilyStack: string;
  refs: ReturnType<typeof useTerminalRefs>;
  terminalId: string | undefined;
  environmentId: string | null | undefined;
  taskId: string | null;
  sessionId: string | null | undefined;
  canConnect: boolean;
  wsBaseUrl: string;
  resolvedTheme: ReturnType<typeof useTheme>["resolvedTheme"];
  connection: PassthroughConnectionState;
};

function useTerminalFontSettings(
  xtermRef: ReturnType<typeof useTerminalRefs>["xtermRef"],
  fontFamily: string,
  fontSize: number | undefined,
  fitAndResize: () => void,
) {
  useTerminalFontLoad(xtermRef, fitAndResize);
  useTerminalFontOptions(xtermRef, fontFamily, fontSize, 13, fitAndResize);
}

function useKeyboardShortcutsRef() {
  const keyboardShortcuts = useAppStore((s) => s.userSettings.keyboardShortcuts);
  const keyboardShortcutsRef = useRef(keyboardShortcuts);
  useEffect(() => {
    keyboardShortcutsRef.current = keyboardShortcuts;
  }, [keyboardShortcuts]);
  return keyboardShortcutsRef;
}

function usePassthroughEffects({
  props,
  terminalFontFamilyStack,
  refs,
  terminalId,
  environmentId,
  taskId,
  sessionId,
  canConnect,
  wsBaseUrl,
  resolvedTheme,
  connection,
}: PassthroughEffectsOptions) {
  const {
    mode,
    label,
    pendingCommand,
    onCommandSent,
    disableWebgl,
    manualInputRouting,
    enableTouchScroll,
  } = props;
  const { terminalRef, xtermRef, fitAddonRef, wsRef, attachAddonRef } = refs;
  const { isTerminalReady, isConnected, onTerminalReady, onConnected, onDisconnected } = connection;
  const linkHandler = useTerminalLinkHandler();
  const terminalFontSize = useAppStore((s) => s.userSettings.terminalFontSize);
  const sendResize = useSendResize(wsRef);
  const fitAndResize = useFitAndResize({
    xtermRef,
    fitAddonRef,
    terminalRef,
    lastDimensionsRef: refs.lastDimensionsRef,
    sendResize,
  });
  const sendInput = useSendInput(wsRef);
  const toggleBottomTerminal = useAppStore((s) => s.toggleBottomTerminal);
  const keyboardShortcutsRef = useKeyboardShortcutsRef();
  const { containerRef, search, onFindInPanelRef } = useXtermSearchForContainer(
    xtermRef,
    isTerminalReady,
  );
  useTerminalInit({
    terminalRef,
    xtermRef,
    fitAddonRef,
    isInitializedRef: refs.isInitializedRef,
    lastDimensionsRef: refs.lastDimensionsRef,
    resizeTimeoutRef: refs.resizeTimeoutRef,
    webglAddonRef: refs.webglAddonRef,
    fitAndResize,
    onReady: onTerminalReady,
    linkHandler,
    fontFamily: terminalFontFamilyStack,
    fontSize: terminalFontSize ?? undefined,
    disableWebgl,
    resolvedTheme,
    onToggleBottomTerminal: toggleBottomTerminal,
    sendInput,
    keyboardShortcutsRef,
    onFindInPanelRef,
    newlineOnShiftEnter: mode === "agent",
  });
  useTerminalFontSettings(
    xtermRef,
    terminalFontFamilyStack,
    terminalFontSize ?? undefined,
    fitAndResize,
  );
  useTerminalTheme({
    terminalRef: xtermRef,
    containerRef: terminalRef,
    isTerminalReady,
    resolvedTheme,
  });
  useTerminalBusyTracking(terminalId, xtermRef, mode === "shell", isTerminalReady);
  useTouchScroll({ terminalRef, xtermRef, enabled: !!enableTouchScroll, isTerminalReady });
  const wake = useWebSocketConnection({
    taskId,
    sessionId: mode === "agent" ? sessionId : null,
    environmentId,
    canConnect: canConnect && !connection.isUnavailable,
    isTerminalReady,
    fitAndResize,
    wsBaseUrl,
    mode,
    terminalId,
    label,
    xtermRef,
    fitAddonRef,
    wsRef,
    attachAddonRef,
    onConnected,
    onDisconnected,
    manualInputRouting,
  });
  useWakeOnWorkspaceReady(environmentId, wake);
  usePendingCommand(pendingCommand, isConnected, wsRef, onCommandSent);
  return { containerRef, search, isConnected };
}

export function PassthroughTerminal(props: PassthroughTerminalProps) {
  const { mode, autoFocus, onXtermReady } = props;
  const { isFinePointer } = useResponsiveBreakpoint();
  const { resolvedTheme } = useTheme();
  const terminalFontFamily = useAppStore((state) => state.userSettings.terminalFontFamily);
  const terminalFontFamilyStack = buildTerminalFontFamily(terminalFontFamily);
  const usesDeliveredTerminalFont = terminalFontFamilyStack.includes('"NerdFontTerminalGlyphs"');
  const terminalId = mode === "shell" ? props.terminalId : undefined;
  const environmentId = mode === "shell" ? props.environmentId : undefined;
  const refs = useTerminalRefs();
  const { terminalRef, xtermRef, wsRef, attachAddonRef } = refs;
  const storeSessionId = useAppStore((state) => state.tasks.activeSessionId);
  // The shell connection remains environment-scoped, but restoration must
  // inspect and repair the conversation the user currently selected.
  const sessionId = mode === "agent" ? (props.sessionId ?? storeSessionId) : storeSessionId;
  const { session } = useSession(sessionId);
  const taskId = session?.task_id ?? null;
  const workspaceRestoration = useWorkspaceRestoration(
    mode === "shell" ? taskId : null,
    mode === "shell" ? sessionId : null,
    environmentId,
  );
  const workspaceReady = mode === "shell" && workspaceRestoration.status === "ready";
  const connectionID = mode === "agent" ? sessionId : environmentId;
  const environmentEnded = useEnvironmentEnded(environmentId);
  const canConnect =
    computeCanConnect(mode, connectionID, sessionId, environmentEnded, workspaceReady) &&
    (mode !== "shell" || !workspaceRestoration.status || workspaceRestoration.status === "ready");
  const wsBaseUrl = useWsBaseUrl();
  const connection = usePassthroughConnection({
    mode,
    connectionID,
    autoFocus,
    onXtermReady,
    onWsReady: props.onWsReady,
    xtermRef,
    attachAddonRef,
    wsRef,
  });
  const paneState = computeTerminalPaneState(
    mode,
    environmentEnded,
    connection.isConnected,
    workspaceReady,
    connection.isUnavailable,
  );
  const effectiveProps: PassthroughTerminalProps = {
    ...props,
    enableTouchScroll: resolveTouchScrollEnabled(mode, isFinePointer, props.enableTouchScroll),
  };
  const { containerRef, search } = usePassthroughEffects({
    props: effectiveProps,
    terminalFontFamilyStack,
    refs,
    terminalId,
    environmentId,
    taskId,
    sessionId,
    canConnect,
    wsBaseUrl,
    resolvedTheme,
    connection,
  });

  return (
    <div
      ref={containerRef}
      tabIndex={-1}
      data-testid={mode === "agent" ? "passthrough-terminal" : undefined}
      data-panel-kind="terminal"
      data-terminal-font-delivery={String(usesDeliveredTerminalFont)}
      className="relative h-full w-full overflow-hidden bg-background outline-none"
      style={{ minWidth: MIN_WIDTH, minHeight: MIN_HEIGHT }}
    >
      <div className="h-full w-full p-2 pb-3">
        <div ref={terminalRef} data-testid="terminal-xterm-host" className="h-full w-full" />
      </div>
      <TerminalSearchBar search={search} />
      <PassthroughJumpToLatest
        terminal={connection.terminal}
        mode={mode}
        paneState={paneState}
        restorationStatus={workspaceRestoration.status}
        searchOpen={search.isOpen}
      />
      <TerminalPaneOverlay
        paneState={paneState}
        mode={mode}
        workspaceRestoration={workspaceRestoration}
        isUnavailable={connection.isUnavailable}
        isWaiting={connection.isWaiting}
      />
    </div>
  );
}

/**
 * Covers the pane while it is not usable. Both branches are opaque and
 * full-bleed, so which one renders is the only thing the user ever sees here.
 */
function TerminalPaneOverlay({
  paneState,
  mode,
  workspaceRestoration,
  isUnavailable,
  isWaiting,
}: {
  paneState: ReturnType<typeof computeTerminalPaneState>;
  mode: "agent" | "shell";
  workspaceRestoration?: WorkspaceRestorationResult;
  isUnavailable: boolean;
  isWaiting: boolean;
}) {
  const { t } = useTranslation();
  if (
    !isUnavailable &&
    mode === "shell" &&
    workspaceRestoration?.status &&
    workspaceRestoration.status !== "ready"
  ) {
    return (
      <div className="absolute inset-0 z-10 bg-background">
        <WorkspaceUnavailable
          restoration={workspaceRestoration.attempt}
          onRetry={() => void workspaceRestoration.restore()}
          retryDisabled={workspaceRestoration.status === "pending"}
          contentKind="terminal"
        />
      </div>
    );
  }
  if (paneState === "connected") return null;
  if (paneState === "ended") {
    return (
      <div
        data-testid="passthrough-session-ended"
        className="absolute inset-0 bg-background flex items-center justify-center p-4 text-center text-xs text-muted-foreground"
      >
        {t("task:terminalSessionEnded")}
      </div>
    );
  }
  const shellLabel = isWaiting ? t("task:startingWorkspace") : t("task:connectingTerminal");
  return (
    <PanelLoadingState
      testId="passthrough-loading"
      className="absolute inset-0 bg-background"
      label={mode === "agent" ? t("task:preparingWorkspace") : shellLabel}
    />
  );
}

/** Sends a pending command to the terminal WS once connected. */
function usePendingCommand(
  pendingCommand: string | null | undefined,
  isConnected: boolean,
  wsRef: React.RefObject<WebSocket | null>,
  onCommandSent?: () => void,
) {
  React.useEffect(() => {
    if (!pendingCommand || !isConnected) return;
    const ws = wsRef.current;
    if (!ws || ws.readyState !== WebSocket.OPEN) return;
    // Small delay to ensure the shell prompt is ready after WS connect.
    const timer = setTimeout(() => {
      ws.send(new TextEncoder().encode(pendingCommand));
      onCommandSent?.();
    }, 300);
    return () => clearTimeout(timer);
  }, [pendingCommand, isConnected, wsRef, onCommandSent]);
}
