import { expect, type Page } from "@playwright/test";
import type { RecoverySummary } from "../../lib/types/http";

type Frame = {
  id?: string;
  type?: string;
  action?: string;
  payload?: Record<string, unknown>;
};

export type RecoverySocketRequest = {
  id: string;
  action: string;
  sessionId: string;
  payload: Record<string, unknown>;
  released: boolean;
};

export type MessageAddRecord = {
  sessionId: string;
  content: string;
  attachments: unknown[];
};

export type RecoveryTransport = {
  setBase(sessionId: string, summary: RecoverySummary): void;
  bump(sessionId: string, overrides: Partial<RecoverySummary>): RecoverySummary;
  current(sessionId: string): RecoverySummary | undefined;
  sendCurrent(): void;
  waitForConnection(afterGeneration?: number): Promise<void>;
  connectionGeneration(): number;
  requests: RecoverySocketRequest[];
  messageAdds: MessageAddRecord[];
  waitForRequestCount(count: number): Promise<void>;
  releaseRequest(index: number, payload?: Record<string, unknown>): void;
  attachedPayload(sessionId: string): Record<string, unknown>;
};

function parseFrame(data: string | Buffer): Frame | null {
  try {
    return JSON.parse(typeof data === "string" ? data : data.toString()) as Frame | null;
  } catch {
    return null;
  }
}

function isManagedSummaryNotification(frame: Frame | null, sessionIds: Set<string>): boolean {
  if (!frame || frame.type !== "notification") return false;
  if (frame.action !== "task_session.recovery_summary_changed") return false;
  const sessionId = frame.payload?.session_id;
  return typeof sessionId === "string" && sessionIds.has(sessionId);
}

function recoverRequestPayload(frame: Frame): Record<string, unknown> | null {
  if (frame.type !== "request" || frame.action !== "session.recover") return null;
  if (typeof frame.id !== "string" || !frame.payload) return null;
  const sessionId = frame.payload.session_id;
  if (typeof sessionId !== "string") return null;
  return frame.payload;
}

function messageAddPayload(frame: Frame): MessageAddRecord | null {
  if (frame.type !== "request" || frame.action !== "message.add" || !frame.payload) return null;
  const sessionId = frame.payload.task_session_id ?? frame.payload.session_id;
  if (typeof sessionId !== "string") return null;
  const attachments = Array.isArray(frame.payload.attachments) ? frame.payload.attachments : [];
  return {
    sessionId,
    content: typeof frame.payload.content === "string" ? frame.payload.content : "",
    attachments,
  };
}

export async function installRecoveryTransport(
  page: Page,
  managedSessions: string[],
): Promise<RecoveryTransport> {
  const managed = new Set(managedSessions);
  const bases = new Map<string, RecoverySummary>();
  const current = new Map<string, RecoverySummary>();
  const requests: RecoverySocketRequest[] = [];
  const messageAdds: MessageAddRecord[] = [];
  let socket: import("@playwright/test").WebSocketRoute | undefined;
  let generation = 0;

  const sendSummary = (summary: RecoverySummary) => {
    if (!socket) return;
    socket.send(
      JSON.stringify({
        id: `e2e-recovery-${summary.session_id}-${summary.generation}-${summary.revision}`,
        type: "notification",
        action: "task_session.recovery_summary_changed",
        payload: summary,
      }),
    );
  };

  const sendCurrent = () => {
    if (!socket) return;
    for (const summary of current.values()) sendSummary(summary);
  };

  const handleClientFrame = (
    part: string,
    routeSocket: import("@playwright/test").WebSocketRoute,
    server: import("@playwright/test").WebSocketRoute,
  ) => {
    const frame = parseFrame(part);
    if (!frame) {
      server.send(part);
      return;
    }
    const recover = recoverRequestPayload(frame);
    if (
      recover &&
      recover.action === "retry_connection" &&
      managed.has(String(recover.session_id))
    ) {
      requests.push({
        id: frame.id ?? "",
        action: String(recover.action),
        sessionId: String(recover.session_id),
        payload: recover,
        released: false,
      });
      return;
    }
    const add = messageAddPayload(frame);
    if (add && managed.has(add.sessionId)) messageAdds.push(add);
    server.send(part);
  };

  await page.routeWebSocket(/\/ws$/, (routeSocket) => {
    const server = routeSocket.connectToServer();
    socket = routeSocket;
    generation += 1;
    routeSocket.onMessage((data) => {
      const raw = typeof data === "string" ? data : data.toString();
      for (const part of raw.split("\n").filter(Boolean)) {
        handleClientFrame(part, routeSocket, server);
      }
    });
    server.onMessage((data) => {
      const raw = typeof data === "string" ? data : data.toString();
      const parsed = parseFrame(raw);
      if (isManagedSummaryNotification(parsed, managed)) {
        sendCurrent();
        return;
      }
      routeSocket.send(data);
    });
  });

  const transport: RecoveryTransport = {
    setBase(sessionId, summary) {
      const base: RecoverySummary = {
        ...summary,
        generation: summary.generation + 1_000_000,
      };
      bases.set(sessionId, base);
      current.set(sessionId, base);
    },
    bump(sessionId, overrides) {
      const base = bases.get(sessionId);
      if (!base) throw new Error(`Missing recovery summary base for ${sessionId}`);
      const previous = current.get(sessionId) ?? base;
      const next: RecoverySummary = {
        ...base,
        ...overrides,
        session_id: sessionId,
        revision: previous.revision + 1,
      };
      current.set(sessionId, next);
      sendSummary(next);
      return next;
    },
    current: (sessionId) => current.get(sessionId),
    sendCurrent,
    async waitForConnection(afterGeneration = 0) {
      await expect
        .poll(() => generation > afterGeneration && Boolean(socket), {
          timeout: 15_000,
          message: "recovery transport WebSocket should connect",
        })
        .toBe(true);
    },
    connectionGeneration: () => generation,
    requests,
    messageAdds,
    async waitForRequestCount(count) {
      await expect
        .poll(() => requests.length, {
          timeout: 15_000,
          message: `expected ${count} retry_connection request(s)`,
        })
        .toBeGreaterThanOrEqual(count);
    },
    releaseRequest(index, payload) {
      const request = requests[index];
      if (!request) throw new Error(`No held recovery request at index ${index}`);
      if (request.released) throw new Error(`Recovery request ${index} was already released`);
      if (!socket) throw new Error("Recovery WebSocket is not connected");
      request.released = true;
      const summary = current.get(request.sessionId);
      const body = {
        task_id: summary?.task_id ?? "",
        session_id: request.sessionId,
        recovery_revision: summary?.revision ?? 1,
        ...payload,
      };
      socket.send(
        JSON.stringify({
          id: request.id,
          type: "response",
          action: "session.recover",
          payload: body,
        }),
      );
    },
    attachedPayload(sessionId) {
      const summary = current.get(sessionId);
      return {
        outcome: "attached",
        task_id: summary?.task_id ?? "",
        session_id: sessionId,
        recovery_revision: (summary?.revision ?? 0) + 1,
      };
    },
  };
  return transport;
}
