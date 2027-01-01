import { ApiError, fetchJson, fetchResponse } from "@/lib/api/client";
import type { ChatCardRefreshAction, ChatCardState } from "./chat-card-types";

const CARD_BASE = "/api/plugins/chat-card/v1";

function cardUrl(path: string, workspaceId?: string, digest?: string): string {
  const route = digest === undefined ? path : `${path}/${encodeURIComponent(digest)}`;
  if (!workspaceId) return `${CARD_BASE}/${route}`;
  return `${CARD_BASE}/${route}?workspace_id=${encodeURIComponent(workspaceId)}`;
}

export async function fetchCardState(workspaceId: string): Promise<ChatCardState> {
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const stateUrl = cardUrl("state", workspaceId);
  const url = timeZone ? `${stateUrl}&timezone=${encodeURIComponent(timeZone)}` : stateUrl;
  const response = await fetchJson<{ value: ChatCardState }>(url, {
    cache: "no-store",
  });
  return response.value;
}

export async function postCardRefresh(
  workspaceId: string,
  id: string,
  action: ChatCardRefreshAction,
): Promise<ChatCardState> {
  return postCardValue<ChatCardState>("refresh", { workspaceId, id, action });
}

export async function fetchCardModule(
  workspaceId: string,
  digest: string,
  signal: AbortSignal,
): Promise<Response> {
  return fetchResponse(cardUrl("module", workspaceId, digest), {
    cache: "no-store",
    init: { signal },
  });
}

export async function fetchCardEntry(
  workspaceId: string,
  operation: string,
  handle: string,
  signal: AbortSignal,
): Promise<Response> {
  return fetchResponse(cardUrl("entry"), {
    init: {
      method: "POST",
      body: JSON.stringify({ workspaceId, operation, handle }),
      signal,
    },
  });
}

export async function postCardValue<T>(
  path: string,
  body: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetchJson<{ value: T }>(cardUrl(path), {
    init: { method: "POST", body: JSON.stringify(body), ...(signal ? { signal } : {}) },
  });
  return response.value;
}

export type CardDataWriteResult = {
  value: unknown;
  revision: number;
  selection?: number;
  changed?: number;
  digest?: string;
};

export type CardSendResult = {
  taskId: string;
  sessionId: string;
  status: string;
};

export type CardSendErrorCode =
  | "sendNotAllowed"
  | "chatGone"
  | "chatBusy"
  | "rateLimited"
  | "invalidMessage"
  | "unavailable";

export class CardSendError extends Error {
  readonly code: CardSendErrorCode;

  constructor(code: CardSendErrorCode, message: string) {
    super(message);
    this.code = code;
  }
}

export async function postCardSend(input: {
  workspaceId: string;
  id: string;
  digest: string;
  text: string;
  signal?: AbortSignal;
}): Promise<CardSendResult> {
  try {
    return await postCardValue<CardSendResult>(
      "send",
      {
        workspaceId: input.workspaceId,
        id: input.id,
        digest: input.digest,
        text: input.text,
      },
      input.signal,
    );
  } catch (error) {
    if (error instanceof ApiError && error.body && typeof error.body === "object") {
      const code = (error.body as { code?: unknown }).code;
      if (
        code === "sendNotAllowed" ||
        code === "chatGone" ||
        code === "chatBusy" ||
        code === "rateLimited" ||
        code === "invalidMessage"
      ) {
        throw new CardSendError(code, error.message);
      }
    }
    throw new CardSendError("unavailable", error instanceof Error ? error.message : "unavailable");
  }
}
export type CardDataWriteRequest = {
  workspaceId: string;
  id: string;
  key: string;
  digest: string;
  value: unknown;
  baseRevision: number;
  selection: number;
  changed: number;
  requestId: string;
  signal?: AbortSignal;
};

export class CardDataWriteConflict extends Error {
  readonly currentValue: unknown;
  readonly revision: number;
  readonly canReplay: boolean;
  readonly selection?: number;
  readonly changed?: number;
  readonly digest?: string;

  constructor(
    currentValue: unknown,
    revision: number,
    scope: { canReplay?: boolean; selection?: number; changed?: number; digest?: string } = {},
  ) {
    super("Saved card data changed in another place");
    this.currentValue = currentValue;
    this.revision = revision;
    this.canReplay = scope.canReplay ?? true;
    this.selection = scope.selection;
    this.changed = scope.changed;
    this.digest = scope.digest;
  }
}

function parseCardDataConflict(
  error: unknown,
  key: string,
  expected: { selection: number; changed: number; digest: string },
): CardDataWriteConflict | null {
  if (
    !(error instanceof ApiError) ||
    error.status !== 409 ||
    !error.body ||
    typeof error.body !== "object"
  )
    return null;
  const body = error.body as {
    values?: Record<string, { value?: unknown; revision?: unknown }>;
    selection?: unknown;
    changed?: unknown;
    digest?: unknown;
  };
  const current = body.values?.[key];
  if (!current || typeof current.revision !== "number") return null;
  return new CardDataWriteConflict(current.value ?? null, current.revision, {
    canReplay:
      body.selection === expected.selection &&
      body.changed === expected.changed &&
      body.digest === expected.digest,
    selection: typeof body.selection === "number" ? body.selection : undefined,
    changed: typeof body.changed === "number" ? body.changed : undefined,
    digest: typeof body.digest === "string" ? body.digest : undefined,
  });
}

export type CardRuntimeErrorReport = {
  workspaceId: string;
  id: string;
  digest: string;
  name?: string;
  message: string;
};

function sanitizeRuntimeErrorText(raw: string, maxChars: number): string {
  const firstLine = raw.split(/\r?\n/, 1)[0] ?? "";
  let cleaned = "";
  for (let i = 0; i < firstLine.length; i += 1) {
    const code = firstLine.charCodeAt(i);
    if (code === 9) {
      cleaned += " ";
    } else if (code >= 0x20 && code !== 0x7f) {
      cleaned += firstLine[i];
    }
  }
  return cleaned.replace(/\s+/g, " ").trim().slice(0, maxChars).trim();
}

export async function reportCardRuntimeError(input: CardRuntimeErrorReport): Promise<void> {
  const message = sanitizeRuntimeErrorText(input.message, 240);
  if (!input.workspaceId || !input.id || !input.digest || !message) return;
  const name = input.name ? sanitizeRuntimeErrorText(input.name, 64) : "";
  try {
    await postCardValue<{ recorded: boolean }>("runtime-error", {
      workspaceId: input.workspaceId,
      id: input.id,
      digest: input.digest,
      name,
      message,
    });
  } catch {
    // Reporting is best-effort and must never interfere with the card error fallback.
  }
}

export async function postCardData(request: CardDataWriteRequest): Promise<CardDataWriteResult> {
  const {
    workspaceId,
    id,
    key,
    digest,
    value,
    baseRevision,
    selection,
    changed,
    requestId,
    signal,
  } = request;
  try {
    const response = await fetchJson<{ value: CardDataWriteResult }>(cardUrl("data"), {
      init: {
        method: "POST",
        body: JSON.stringify({
          workspaceId,
          id,
          key,
          digest,
          value,
          baseRevision,
          selection,
          changed,
          requestId,
        }),
        keepalive: true,
        ...(signal ? { signal } : {}),
      },
    });
    return response.value;
  } catch (error) {
    const conflict = parseCardDataConflict(error, key, { selection, changed, digest });
    if (conflict) throw conflict;
    throw error;
  }
}
