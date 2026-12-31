import { createServer } from "node:http";
import { mkdtemp, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { PROTOCOL_VERSION } from "../../src/protocol.js";

/**
 * Minimal in-process host used by the plugin unit tests. It implements only the
 * three protocol operations and records what the plugin sent.
 */
export async function startFakeBridge(options = {}) {
  const behaviorVersions = options.behaviorVersions ?? { "shell-outcomes": 1 };
  const claims = options.claims ?? [];
  const behaviorConfigs = options.behaviorConfigs ?? { "shell-outcomes": { claims } };
  const state = {
    hellos: [],
    activations: 0,
    activateQueries: [],
    configPolls: [],
    configRequests: [],
    configErrors: [],
    events: [],
    eventRequests: [],
    eventBodies: [],
    releases: [],
    revision: options.revision ?? 1,
    rejectEvents: options.rejectEvents ?? false,
  };
  const readyResponse = () => ({
    protocolVersion: PROTOCOL_VERSION,
    leaseId: options.leaseId ?? "lease-test",
    ready: true,
    lastSequence: options.lastSequence ?? 0,
    behaviors: Object.entries(behaviorVersions).map(([id, version]) => ({ id, version })),
  });
  const server = createServer(async (request, response) => {
    if (
      request.headers.authorization !== `Bearer ${options.credential ?? "test-credential-0001"}`
    ) {
      response.writeHead(401).end();
      return;
    }
    const url = new URL(request.url ?? "/", "http://127.0.0.1");
    if (request.method === "POST" && url.pathname === "/v1/hello") {
      const body = await readJSON(request);
      state.hellos.push(body);
      if (options.holdHello) await options.holdHello;
      if (options.dropHello?.(state.hellos.length - 1)) {
        request.socket.destroy();
        return;
      }
      const override = options.helloResponse
        ? await options.helloResponse(state.hellos.length - 1, body)
        : undefined;
      if (override?.error) {
        sendJSON(response, 409, { error: override.error });
        return;
      }
      sendJSON(response, 200, {
        ...readyResponse(),
        ...(override?.lastSequence === undefined ? {} : { lastSequence: override.lastSequence }),
      });
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/activate") {
      state.activations += 1;
      state.activateQueries.push({
        lease: url.searchParams.get("lease"),
        instanceId: url.searchParams.get("instanceId"),
      });
      if (options.dropActivate?.(state.activations - 1)) {
        request.socket.destroy();
        return;
      }
      if (options.failActivate) {
        sendJSON(response, 503, { error: "activation_failed" });
        return;
      }
      sendJSON(response, 200, readyResponse());
      return;
    }
    if (request.method === "GET" && url.pathname === "/v1/config") {
      const revision = Number(url.searchParams.get("revision") ?? "0");
      state.configPolls.push(revision);
      state.configRequests.push({
        lease: url.searchParams.get("lease"),
        revision,
        instanceId: url.searchParams.get("instanceId"),
      });
      const override = options.configResponse
        ? await options.configResponse(state.configPolls.length - 1, revision)
        : undefined;
      if (override?.error) {
        state.configErrors.push(override.error);
        sendJSON(response, 409, { error: override.error });
        return;
      }
      sendJSON(response, 200, {
        protocolVersion: PROTOCOL_VERSION,
        leaseId: options.leaseId ?? "lease-test",
        revision: state.revision,
        behaviors: Object.fromEntries(
          Object.entries(behaviorVersions).map(([id, version]) => [
            id,
            { version, data: behaviorConfigs[id] },
          ]),
        ),
      });
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/events") {
      const body = await readJSON(request);
      state.eventBodies.push(body);
      const events = body.events ?? [];
      state.events.push(...events);
      state.eventRequests.push(events);
      if (state.rejectEvents) {
        response.writeHead(503).end();
        return;
      }
      const eventError = options.eventError
        ? await options.eventError(body, state.eventRequests.length - 1)
        : undefined;
      if (eventError) {
        sendJSON(response, 409, { error: eventError });
        return;
      }
      const result = options.eventResponse
        ? await options.eventResponse(events)
        : { accepted: events.map((event) => event.eventId), rejected: [] };
      sendJSON(response, 200, result);
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/release") {
      const body = await readJSON(request);
      state.releases.push(body);
      if (options.releaseError) {
        sendJSON(response, 503, { error: options.releaseError });
        return;
      }
      sendJSON(response, 200, { released: true });
      return;
    }
    response.writeHead(404).end();
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("fake bridge did not bind");
  const endpoint = `http://127.0.0.1:${address.port}`;

  const root = await mkdtemp(join(tmpdir(), "kandev-plugin-test-"));
  const bootstrapFile = join(root, "bootstrap.json");
  const bootstrap = {
    protocolVersion: PROTOCOL_VERSION,
    endpoint,
    credential: options.credential ?? "test-credential-0001",
    leaseId: options.leaseId ?? "lease-test",
    artifactHash: "test-artifact",
    behaviors:
      options.bootstrapBehaviors ??
      Object.entries(behaviorVersions).map(([id, version]) => ({ id, version })),
  };
  await writeFile(bootstrapFile, JSON.stringify(bootstrap), { mode: 0o600 });

  return {
    endpoint,
    bootstrapFile,
    state,
    async close() {
      server.closeAllConnections();
      await new Promise((resolve) => server.close(resolve));
    },
  };
}

export function makeContext({
  bootstrapFile,
  version = "2.2.0",
  eventSource,
  directory = "/workspace/test",
}) {
  return {
    app: { version },
    location: { directory },
    options: { bootstrapFile },
    event: {
      subscribe({ signal }) {
        return eventSource(signal);
      },
    },
  };
}

export function makeEventSource() {
  const listeners = new Set();
  return {
    push(event) {
      for (const listener of [...listeners]) listener(event);
    },
    stream(signal) {
      const queue = [];
      let resolveNext;
      const emit = (event) => {
        if (resolveNext) {
          const resolve = resolveNext;
          resolveNext = undefined;
          resolve({ value: event, done: false });
        } else {
          queue.push(event);
        }
      };
      listeners.add(emit);
      const onAbort = () => {
        listeners.delete(emit);
        if (resolveNext) {
          const resolve = resolveNext;
          resolveNext = undefined;
          resolve({ value: undefined, done: true });
        }
      };
      signal.addEventListener("abort", onAbort, { once: true });
      return {
        [Symbol.asyncIterator]() {
          return {
            next() {
              if (queue.length > 0) return Promise.resolve({ value: queue.shift(), done: false });
              if (signal.aborted) return Promise.resolve({ value: undefined, done: true });
              return new Promise((resolve) => {
                resolveNext = resolve;
              });
            },
          };
        },
      };
    },
  };
}

export function makeDeferredEventSource() {
  let resolveFirst;
  let rejectFirst;
  const first = new Promise((resolve, reject) => {
    resolveFirst = resolve;
    rejectFirst = reject;
  });
  let calls = 0;
  return {
    push(event) {
      resolveFirst({ value: event, done: false });
    },
    close() {
      resolveFirst({ value: undefined, done: true });
    },
    reject(error) {
      rejectFirst(error);
    },
    stream() {
      return {
        [Symbol.asyncIterator]() {
          return {
            next() {
              calls += 1;
              if (calls === 1) return first;
              return new Promise(() => {});
            },
          };
        },
      };
    },
  };
}

function sendJSON(response, status, value) {
  response.writeHead(status, { "content-type": "application/json" });
  response.end(JSON.stringify(value));
}

async function readJSON(request) {
  let body = "";
  for await (const chunk of request) body += chunk;
  return JSON.parse(body);
}
