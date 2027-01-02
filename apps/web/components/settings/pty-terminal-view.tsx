"use client";

import { useCallback, useEffect, useRef, type MutableRefObject } from "react";
import type { Terminal } from "@xterm/xterm";
import type { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { t as translate } from "@/lib/i18n";
import {
  agentLoginStreamUrl,
  getAgentLoginStatus,
  resizeAgentLogin,
  stopAgentLogin,
  type AgentLoginSession,
  type ApiRequestOptions,
} from "@/lib/api";
import { openExternalLink } from "@/lib/desktop/external-links";
import { clearBufferReader, exposeBufferReader } from "@/components/task/terminal-buffer-reader";
import { pendingPtyStarts, type PendingPtyStart } from "./pty-terminal-lifecycle";
import { FONT } from "@/lib/theme/colors";
import { MobileTerminalKeybar } from "@/components/task/mobile/mobile-terminal-keybar";
import { sendPtyInput } from "@/lib/terminal/send-pty-input";
import { useShellModifiersStore } from "@/lib/terminal/shell-modifiers";
import { getFixedDarkTerminalTheme } from "@/lib/theme/terminal-theme";
import { createTerminal as createTerminalInstance } from "@/lib/terminal/create-terminal";
import { useTerminalFontLoad } from "@/components/task/use-terminal-font-load";

export type PtySessionStatus = "connecting" | "running" | "exited" | "error";

export type PtyTerminalState = {
  status: PtySessionStatus;
  sessionId: string | null;
  exitCode: number | null;
  error: string | null;
};

export type PtyStartOptions = ApiRequestOptions & { clientId?: string };

export type StartPtySession = (
  size: { cols: number; rows: number },
  options?: PtyStartOptions,
) => Promise<AgentLoginSession>;

export type PtyTerminalLifecycle = "stop-on-unmount" | "detach-on-unmount";

type TerminalSize = { cols: number; rows: number };

type PtyTerminalViewProps = {
  startSession: StartPtySession;
  sessionId?: string | null;
  clientId?: string;
  /** Stable owner key used to cancel a start when a tab is explicitly closed. */
  ownerId?: string;
  lifecycle?: PtyTerminalLifecycle;
  initialInput?: string;
  testIdPrefix?: string;
  className?: string;
  onStateChange?: (state: PtyTerminalState) => void;
  mobileControls?: boolean;
};

function createTerminal(container: HTMLDivElement): { term: Terminal; fit: FitAddon } {
  const { terminal, fitAddon } = createTerminalInstance(container, {
    convertEol: true,
    cursorBlink: true,
    fontFamily: FONT.mono,
    fontSize: FONT.size,
    clipboard: true,
    theme: getFixedDarkTerminalTheme(),
    linkHandler: (event, uri) => {
      event.preventDefault();
      void openExternalLink(uri).catch(() => undefined);
    },
  });
  exposeBufferReader(container, terminal);
  fitAddon.fit();
  return { term: terminal, fit: fitAddon };
}

function sendTerminalSize(sessionId: string, term: Terminal, ws: WebSocket | null): void {
  const size = { cols: term.cols, rows: term.rows };
  void resizeAgentLogin(sessionId, size).catch(() => undefined);
  if (ws?.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify({ type: "resize", ...size }));
  }
}

function sameTerminalSize(left: TerminalSize, right: TerminalSize): boolean {
  return left.cols === right.cols && left.rows === right.rows;
}

function wireResize(container: HTMLDivElement, fitAndResize: () => void): ResizeObserver {
  const observer = new ResizeObserver(fitAndResize);
  observer.observe(container);
  return observer;
}

type SessionStreamContext = {
  sessionId: string;
  term: Terminal;
  initialInput?: string;
  report: (state: PtyTerminalState) => void;
  disarm: () => void;
  cancelledRef: { value: boolean };
};

function reportExit(context: SessionStreamContext, exitCode: number | null): void {
  if (context.cancelledRef.value) return;
  context.disarm();
  context.report({ status: "exited", sessionId: context.sessionId, exitCode, error: null });
}

function openSessionWebSocket(context: SessionStreamContext): WebSocket {
  const ws = new WebSocket(agentLoginStreamUrl(context.sessionId));
  ws.binaryType = "arraybuffer";
  ws.onmessage = (event) => {
    if (context.cancelledRef.value) return;
    if (typeof event.data === "string") {
      try {
        const message = JSON.parse(event.data) as { type: string; exit_code?: number };
        if (message.type === "exit") {
          reportExit(context, message.exit_code ?? null);
        }
      } catch {
        // Ignore non-JSON text frames.
      }
      return;
    }
    context.term.write(new Uint8Array(event.data as ArrayBuffer));
  };
  ws.onerror = () => {
    if (context.cancelledRef.value) return;
    context.disarm();
    context.report({
      status: "error",
      sessionId: context.sessionId,
      exitCode: null,
      error: translate("agents:ptyConnectionError"),
    });
  };
  ws.onclose = () => {
    if (!context.cancelledRef.value) context.disarm();
  };
  if (context.initialInput) {
    ws.addEventListener(
      "open",
      () => {
        if (context.cancelledRef.value) return;
        ws.send(new TextEncoder().encode(context.initialInput));
      },
      {
        once: true,
      },
    );
  }
  return ws;
}

type MountArgs = {
  container: HTMLDivElement;
  startSession: StartPtySession;
  initialSessionId: string | null;
  clientId?: string;
  ownerId?: string;
  lifecycle: PtyTerminalLifecycle;
  initialInput?: string;
  report: (state: PtyTerminalState) => void;
  termRef: MutableRefObject<Terminal | null>;
  fitRef: MutableRefObject<FitAddon | null>;
  wsRef: MutableRefObject<WebSocket | null>;
  sessionIdRef: MutableRefObject<string | null>;
  requestedSizeRef: MutableRefObject<TerminalSize | null>;
  fitAndResize: () => void;
  mountGenerationRef: MutableRefObject<number>;
  sendInput: (data: string) => void;
};

type LateStartContext = {
  mountGeneration: number;
  currentGeneration: number;
  hasAttachIdentity: boolean;
};

function shouldStopLateStart(
  lifecycle: PtyTerminalLifecycle,
  pending: PendingPtyStart | null,
  cancelled: boolean,
  context: LateStartContext,
): boolean {
  if (pending?.cancelled) return true;
  if (lifecycle !== "stop-on-unmount" || !cancelled) return false;
  return !context.hasAttachIdentity || context.mountGeneration === context.currentGeneration;
}

function registerPendingStart(ownerId?: string): PendingPtyStart | null {
  if (!ownerId) return null;
  const pending: PendingPtyStart = { cancelled: false };
  pendingPtyStarts.set(ownerId, pending);
  return pending;
}

function clearPendingStart(ownerId: string | undefined, pending: PendingPtyStart | null): void {
  if (ownerId && pendingPtyStarts.get(ownerId) === pending) pendingPtyStarts.delete(ownerId);
}

async function resolveSession(
  args: MountArgs,
  term: Terminal,
  isAttached: boolean,
): Promise<AgentLoginSession> {
  if (isAttached) return getAgentLoginStatus(args.initialSessionId as string);
  const size = { cols: term.cols, rows: term.rows };
  args.requestedSizeRef.current = size;
  return args.startSession(size, args.clientId ? { clientId: args.clientId } : undefined);
}

async function stopIfLateStart(
  args: MountArgs,
  pending: PendingPtyStart | null,
  cancelled: boolean,
  mountGeneration: number,
  sessionId: string,
): Promise<boolean> {
  const shouldStop = shouldStopLateStart(args.lifecycle, pending, cancelled, {
    mountGeneration,
    currentGeneration: args.mountGenerationRef.current,
    hasAttachIdentity: Boolean(args.ownerId ?? args.initialSessionId),
  });
  if (!shouldStop) return false;
  await stopAgentLogin(sessionId).catch(() => undefined);
  return true;
}

function reportSession(
  args: MountArgs,
  session: AgentLoginSession,
  term: Terminal,
  isAttached: boolean,
  cancelledRef: { value: boolean },
): void {
  args.sessionIdRef.current = session.session_id;
  reportSessionState(args, session);
  args.wsRef.current = openSessionWebSocket({
    sessionId: session.session_id,
    term,
    initialInput: isAttached ? undefined : args.initialInput,
    report: args.report,
    disarm: () => {
      args.sessionIdRef.current = null;
    },
    cancelledRef,
  });
  if (!session.running) return;
  const currentSize = { cols: term.cols, rows: term.rows };
  const requestedSize = args.requestedSizeRef.current;
  // An attached session keeps the size of its previous viewer until it gets a new one.
  if (!requestedSize || !sameTerminalSize(requestedSize, currentSize)) {
    sendTerminalSize(session.session_id, term, args.wsRef.current);
  }
}

function reportSessionState(args: MountArgs, session: AgentLoginSession): void {
  args.report({
    status: session.running ? "running" : "exited",
    sessionId: session.session_id,
    exitCode: session.exit_code ?? null,
    error: null,
  });
}

function reportSessionError(args: MountArgs, error: unknown, cancelled: boolean): void {
  if (cancelled) return;
  const isMissing = isNotFoundError(error);
  args.report({
    status: isMissing ? "exited" : "error",
    sessionId: args.initialSessionId,
    exitCode: null,
    error: isMissing ? translate("agents:sessionUnavailable") : errorMessage(error),
  });
}

async function attachOrStart(args: MountArgs, cancelledRef: { value: boolean }): Promise<void> {
  const term = args.termRef.current;
  if (!term) return;

  const pending = registerPendingStart(args.ownerId);
  const mountGeneration = ++args.mountGenerationRef.current;
  const isAttached = Boolean(args.initialSessionId);

  try {
    const session = await resolveSession(args, term, isAttached);
    if (
      await stopIfLateStart(args, pending, cancelledRef.value, mountGeneration, session.session_id)
    ) {
      clearPendingStart(args.ownerId, pending);
      return;
    }
    clearPendingStart(args.ownerId, pending);
    // A detached mount that finished after cleanup leaves the session alive
    // for its tab owner, but must not attach a WebSocket or xterm instance to
    // the disposed StrictMode generation. A later mount will reattach through
    // the stable client/session identity.
    if (cancelledRef.value) {
      // A Quick Chat terminal may detach while its start request is in
      // flight. Keep the resolved identity in the tab store so an explicit
      // close can still stop the PTY. Do not attach a socket to the disposed
      // terminal; a later mount will reattach through the stored identity.
      if (args.lifecycle === "detach-on-unmount") reportSessionState(args, session);
      return;
    }

    reportSession(args, session, term, isAttached, cancelledRef);
  } catch (error) {
    clearPendingStart(args.ownerId, pending);
    const detachedQuickTab =
      args.lifecycle === "detach-on-unmount" && cancelledRef.value && !pending?.cancelled;
    reportSessionError(args, error, cancelledRef.value && !detachedQuickTab);
  }
}

function isNotFoundError(error: unknown): boolean {
  return typeof error === "object" && error !== null && "status" in error
    ? (error as { status?: unknown }).status === 404
    : false;
}

function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function mountSession(args: MountArgs): () => void {
  args.requestedSizeRef.current = null;
  const terminal = createTerminal(args.container);
  args.termRef.current = terminal.term;
  args.fitRef.current = terminal.fit;
  const cancelledRef = { value: false };

  void attachOrStart(args, cancelledRef);
  const resizeObserver = wireResize(args.container, args.fitAndResize);
  const dataDisposable = terminal.term.onData(args.sendInput);

  return () => {
    cancelledRef.value = true;
    resizeObserver.disconnect();
    dataDisposable.dispose();
    if (args.lifecycle === "stop-on-unmount" && args.sessionIdRef.current) {
      void stopAgentLogin(args.sessionIdRef.current).catch(() => undefined);
    }
    args.wsRef.current?.close();
    args.wsRef.current = null;
    clearBufferReader(args.container);
    terminal.term.dispose();
    args.termRef.current = null;
    args.fitRef.current = null;
  };
}

export function PtyTerminalView({
  startSession,
  sessionId,
  clientId,
  ownerId,
  lifecycle = "stop-on-unmount",
  initialInput,
  testIdPrefix = "pty",
  className = "h-[420px] rounded-md bg-[#0b0b0c] p-2 overflow-hidden",
  onStateChange,
  mobileControls = false,
}: PtyTerminalViewProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const sessionIdRef = useRef<string | null>(null);
  const requestedSizeRef = useRef<TerminalSize | null>(null);
  const initialSessionIdRef = useRef(sessionId ?? null);
  const mountGenerationRef = useRef(0);
  const reportRef = useRef(onStateChange);
  reportRef.current = onStateChange;
  const mobileControlsRef = useRef(mobileControls);
  mobileControlsRef.current = mobileControls;
  const sendInput = useCallback((data: string) => {
    sendPtyInput(wsRef.current, data, mobileControlsRef.current);
  }, []);
  const focusTerminal = useCallback(() => termRef.current?.focus(), []);
  const fitAndResize = useCallback(() => {
    const fit = fitRef.current;
    const terminal = termRef.current;
    if (!fit || !terminal) return;
    try {
      fit.fit();
    } catch {
      return;
    }
    const activeSessionId = sessionIdRef.current;
    if (!activeSessionId) return;
    sendTerminalSize(activeSessionId, terminal, wsRef.current);
  }, []);

  useTerminalFontLoad(termRef, fitAndResize);

  useEffect(() => {
    if (!mobileControls) return;
    const reset = useShellModifiersStore.getState().reset;
    reset();
    return reset;
  }, [mobileControls, ownerId]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    return mountSession({
      container,
      startSession,
      initialSessionId: initialSessionIdRef.current,
      clientId,
      ownerId,
      lifecycle,
      initialInput,
      report: (state) => reportRef.current?.(state),
      termRef,
      fitRef,
      wsRef,
      sessionIdRef,
      requestedSizeRef,
      fitAndResize,
      mountGenerationRef,
      sendInput,
    });
  }, [clientId, initialInput, lifecycle, ownerId, startSession, sendInput]);

  return (
    <>
      <div ref={containerRef} data-testid={`${testIdPrefix}-terminal`} className={className} />
      {mobileControls && (
        <MobileTerminalKeybar
          sessionId={sessionId}
          visible
          inline
          onSend={sendInput}
          onFocus={focusTerminal}
        />
      )}
    </>
  );
}
