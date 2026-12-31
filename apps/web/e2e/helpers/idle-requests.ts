import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";
import { dwell } from "./causal-waits";
import { attachGatewayTrafficCapture, type GatewayTrafficFrame } from "./ws-traffic";

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const LONG_HEX_ID_PATTERN = /^[0-9a-f]{12,}$/i;
const NUMERIC_ID_PATTERN = /^\d+$/;

export type IdleHttpRequestCount = {
  method: string;
  path: string;
  count: number;
};

export type IdleWsRequestCount = {
  action: string;
  count: number;
};

export type IdleRequestReport = {
  windowMs: number;
  elapsedMs: number;
  http: IdleHttpRequestCount[];
  wsRequests: IdleWsRequestCount[];
  httpTotal: number;
  wsRequestTotal: number;
};

export type IdleRequestCounter = {
  reset: () => void;
  snapshot: () => IdleRequestReport;
  measure: (durationMs: number, reason: string) => Promise<IdleRequestReport>;
};

type CounterState = {
  http: Map<string, IdleHttpRequestCount>;
  frameStart: number;
  startedAt: number;
};

/** Replaces generated IDs in a pathname so one endpoint is one row. */
export function normalizeRequestPath(pathname: string): string {
  return pathname
    .split("/")
    .map((segment) =>
      UUID_PATTERN.test(segment) ||
      LONG_HEX_ID_PATTERN.test(segment) ||
      NUMERIC_ID_PATTERN.test(segment)
        ? ":id"
        : segment,
    )
    .join("/");
}

function requestKey(method: string, path: string): string {
  return `${method} ${path}`;
}

function isHttpUrl(rawUrl: string): URL | null {
  try {
    const url = new URL(rawUrl);
    return url.protocol === "http:" || url.protocol === "https:" ? url : null;
  } catch {
    return null;
  }
}

function recordHttpRequest(state: CounterState, method: string, url: URL): void {
  const path = normalizeRequestPath(url.pathname);
  const key = requestKey(method, path);
  const current = state.http.get(key);
  if (current) {
    current.count += 1;
    return;
  }
  state.http.set(key, { method, path, count: 1 });
}

function isSentRequestFrame(frame: GatewayTrafficFrame): frame is GatewayTrafficFrame & {
  action: string;
} {
  return frame.direction === "sent" && frame.type === "request" && Boolean(frame.action);
}

function buildReport(
  state: CounterState,
  frames: readonly GatewayTrafficFrame[],
  windowMs: number,
  elapsedMs: number,
): IdleRequestReport {
  const http = [...state.http.values()]
    .map((row) => ({ ...row }))
    .sort((left, right) =>
      requestKey(left.method, left.path).localeCompare(requestKey(right.method, right.path)),
    );
  const wsCounts = new Map<string, number>();
  for (const frame of frames.slice(state.frameStart)) {
    if (!isSentRequestFrame(frame)) continue;
    wsCounts.set(frame.action, (wsCounts.get(frame.action) ?? 0) + 1);
  }
  const wsRequests = [...wsCounts.entries()]
    .map(([action, count]) => ({ action, count }))
    .sort((left, right) => left.action.localeCompare(right.action));
  return {
    windowMs,
    elapsedMs,
    http,
    wsRequests,
    httpTotal: http.reduce((total, row) => total + row.count, 0),
    wsRequestTotal: wsRequests.reduce((total, row) => total + row.count, 0),
  };
}

/**
 * Captures every page HTTP request and every gateway WebSocket request frame.
 * Attach before the first navigation so the gateway socket is observed too.
 */
export function attachIdleRequestCounter(page: Page): IdleRequestCounter {
  const traffic = attachGatewayTrafficCapture(page);
  const state: CounterState = {
    http: new Map(),
    frameStart: 0,
    startedAt: Date.now(),
  };

  page.on("request", (request) => {
    if (request.resourceType() === "websocket") return;
    const url = isHttpUrl(request.url());
    if (!url) return;
    recordHttpRequest(state, request.method(), url);
  });

  const reset = () => {
    state.http.clear();
    state.frameStart = traffic.frames.length;
    state.startedAt = Date.now();
  };

  const snapshot = () => buildReport(state, traffic.frames, 0, Date.now() - state.startedAt);

  return {
    reset,
    snapshot,
    async measure(durationMs, reason) {
      reset();
      await dwell(page, durationMs, "negative-assertion", reason);
      return buildReport(state, traffic.frames, durationMs, Date.now() - state.startedAt);
    },
  };
}

export type NavigationRead = {
  transport: "http" | "websocket";
  name: string;
  method?: string;
  count: number;
};

function isCanvasPath(path: string): boolean {
  return /(^|\/)canvases(\/|$)/.test(path);
}

function isAutomationHttpPath(path: string): boolean {
  return /(^|\/)automations(\/|$)/.test(path);
}

/** Lists automation and canvas reads from both HTTP and gateway request frames. */
export function navigationReads(report: IdleRequestReport): NavigationRead[] {
  const reads: NavigationRead[] = [];
  for (const row of report.http) {
    if (!isCanvasPath(row.path) && !isAutomationHttpPath(row.path)) continue;
    reads.push({
      transport: "http",
      method: row.method,
      name: row.path,
      count: row.count,
    });
  }
  for (const row of report.wsRequests) {
    if (!row.action.startsWith("automation.")) continue;
    reads.push({ transport: "websocket", name: row.action, count: row.count });
  }
  return reads;
}

export function formatIdleRequestReport(report: IdleRequestReport): string {
  const lines = [
    `window=${report.windowMs}ms elapsed=${report.elapsedMs}ms`,
    `HTTP requests (${report.httpTotal}):`,
  ];
  for (const row of report.http) {
    lines.push(`  ${row.method} ${row.path} x${row.count}`);
  }
  if (report.http.length === 0) lines.push("  (none)");
  lines.push(`WebSocket request frames (${report.wsRequestTotal}):`);
  for (const row of report.wsRequests) {
    lines.push(`  ${row.action} x${row.count}`);
  }
  if (report.wsRequests.length === 0) lines.push("  (none)");
  return lines.join("\n");
}

export function formatIdleRequestTables(report: IdleRequestReport): string {
  const httpRows = report.http.map((row) => `| ${row.method} | \`${row.path}\` | ${row.count} |`);
  const wsRows = report.wsRequests.map((row) => `| \`${row.action}\` | ${row.count} |`);
  return [
    "HTTP requests:",
    "| Method | Normalized path | Requests |",
    "| --- | --- | ---: |",
    ...(httpRows.length > 0 ? httpRows : ["| - | (none) | 0 |"]),
    "",
    `WebSocket request frames (total ${report.wsRequestTotal}):`,
    "| Action | Requests |",
    "| --- | ---: |",
    ...(wsRows.length > 0 ? wsRows : ["| (none) | 0 |"]),
  ].join("\n");
}

export function automationReads(report: IdleRequestReport): NavigationRead[] {
  return navigationReads(report).filter((read) =>
    read.transport === "websocket"
      ? read.name.startsWith("automation.")
      : isAutomationHttpPath(read.name),
  );
}

export function expectNoAutomationReads(report: IdleRequestReport): void {
  const reads = automationReads(report);
  expect(
    reads,
    `Deleted automation detail page continued automation reads:\n${JSON.stringify(
      reads,
      null,
      2,
    )}\n${formatIdleRequestReport(report)}`,
  ).toEqual([]);
}

export function expectNoAutomationOrCanvasReads(report: IdleRequestReport): void {
  const reads = navigationReads(report);
  expect(
    reads,
    `Idle navigation surface sent automation or canvas reads:\n${JSON.stringify(
      reads,
      null,
      2,
    )}\n${formatIdleRequestReport(report)}`,
  ).toEqual([]);
}
