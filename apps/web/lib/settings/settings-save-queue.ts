import { getWebSocketClient } from "@/lib/ws/connection";
import { updateUserSettings } from "@/lib/api";

const HTTP_FALLBACK_TIMEOUT_MS = 10_000;

type Transport = (payload: Record<string, unknown>) => Promise<unknown>;

async function defaultTransport(payload: Record<string, unknown>): Promise<unknown> {
  const client = getWebSocketClient();
  if (client) {
    try {
      return await client.request("user.settings.update", payload);
    } catch {
      // fall through to HTTP with the same payload
    }
  }
  return updateUserSettings(payload, {
    cache: "no-store",
    init: { signal: AbortSignal.timeout(HTTP_FALLBACK_TIMEOUT_MS) },
  });
}

let transport: Transport = defaultTransport;
let buildPayload: (() => Record<string, unknown> | null) | null = null;
let inFlight = false;
let dirty = false;

/** True while a display-settings save is in flight or waiting to be sent. */
export function isSettingsSavePending(): boolean {
  return inFlight || dirty;
}

/**
 * Marks display settings dirty. At most one request is in flight; changes made
 * meanwhile coalesce into one next request whose payload is built from the
 * store at send time. A failed save is dropped silently.
 */
export function enqueueSettingsSave(build: () => Record<string, unknown> | null): void {
  buildPayload = build;
  dirty = true;
  if (!inFlight) void drain();
}

async function drain(): Promise<void> {
  inFlight = true;
  try {
    while (dirty) {
      dirty = false;
      const payload = buildPayload?.() ?? null;
      if (!payload) continue;
      try {
        await transport(payload);
      } catch {
        /* the displayed value stays; the next save carries the full state */
      }
    }
  } finally {
    inFlight = false;
  }
}

/** @internal Test seam. */
export function resetSettingsSaveQueueForTest(next?: Transport): void {
  transport = next ?? defaultTransport;
  buildPayload = null;
  inFlight = false;
  dirty = false;
}
