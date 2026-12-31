import {
  PROTOCOL_VERSION,
  ProtocolError,
  RELEASE_TIMEOUT_MS,
  decodeConfigResponse,
  decodeEventResponse,
  decodeHelloResponse,
  type ConfigResponse,
  type EventRequest,
  type EventResponse,
  type HelloRequest,
  type HelloResponse,
  type Observation,
  type ReleaseRequest,
} from "../protocol.js";

export interface BridgeClientOptions {
  readonly endpoint: string;
  readonly credential: string;
  readonly leaseId: string;
  readonly artifactHash: string;
  readonly runtimeVersion: string;
  readonly instanceId: string;
  readonly processId: number;
  readonly directory: string;
  readonly requestTimeoutMs?: number;
}

const CONFIG_POLL_TIMEOUT_MS = 20_000;

/**
 * Small loopback client for the launch host. Redirects are rejected and every
 * request carries the launch-scoped bearer credential.
 */
export class BridgeClient {
  private readonly endpoint: string;
  private readonly credential: string;
  private readonly leaseId: string;
  private readonly artifactHash: string;
  private readonly runtimeVersion: string;
  private readonly instanceId: string;
  private readonly processId: number;
  private readonly directory: string;
  private readonly requestTimeoutMs: number;

  constructor(options: BridgeClientOptions) {
    this.endpoint = options.endpoint;
    this.credential = options.credential;
    this.leaseId = options.leaseId;
    this.artifactHash = options.artifactHash;
    this.runtimeVersion = options.runtimeVersion;
    this.instanceId = options.instanceId;
    this.processId = options.processId;
    this.directory = options.directory;
    this.requestTimeoutMs = options.requestTimeoutMs ?? 10_000;
  }

  async hello(
    behaviors: readonly { id: string; version: number }[],
    signal?: AbortSignal,
  ): Promise<HelloResponse> {
    const body: HelloRequest = {
      protocolVersion: PROTOCOL_VERSION,
      leaseId: this.leaseId,
      artifactHash: this.artifactHash,
      instanceId: this.instanceId,
      processId: this.processId,
      directory: this.directory,
      runtime: { family: "opencode", version: this.runtimeVersion },
      behaviors,
    };
    const value = await this.request("/v1/hello", {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    });
    return decodeHelloResponse(value, this.leaseId);
  }

  async activate(signal: AbortSignal): Promise<HelloResponse> {
    const query = new URLSearchParams({ lease: this.leaseId, instanceId: this.instanceId });
    const value = await this.request(`/v1/activate?${query.toString()}`, {
      method: "POST",
      signal,
    });
    const response = decodeHelloResponse(value, this.leaseId);
    if (!response.ready) {
      throw new ProtocolError("host_not_ready", "host did not activate the launch");
    }
    return response;
  }

  async config(revision: number, signal: AbortSignal): Promise<ConfigResponse> {
    const query = new URLSearchParams({
      lease: this.leaseId,
      revision: String(revision),
      instanceId: this.instanceId,
    });
    const value = await this.request(`/v1/config?${query.toString()}`, {
      method: "GET",
      signal,
      timeoutMs: CONFIG_POLL_TIMEOUT_MS,
    });
    return decodeConfigResponse(value, this.leaseId);
  }

  async events(events: readonly Observation[], signal?: AbortSignal): Promise<EventResponse> {
    const body: EventRequest = {
      protocolVersion: PROTOCOL_VERSION,
      leaseId: this.leaseId,
      instanceId: this.instanceId,
      producerId: this.leaseId,
      events,
    };
    const value = await this.request("/v1/events", {
      method: "POST",
      body: JSON.stringify(body),
      signal,
    });
    return decodeEventResponse(value);
  }

  async release(): Promise<void> {
    const body: ReleaseRequest = { instanceId: this.instanceId };
    await this.request("/v1/release", {
      method: "POST",
      body: JSON.stringify(body),
      timeoutMs: RELEASE_TIMEOUT_MS,
    });
  }

  private async request(
    path: string,
    options: {
      method: string;
      body?: string | undefined;
      signal?: AbortSignal | undefined;
      timeoutMs?: number;
    },
  ): Promise<unknown> {
    const controller = new AbortController();
    const timeout = setTimeout(
      () => controller.abort(),
      options.timeoutMs ?? this.requestTimeoutMs,
    );
    const onAbort = () => controller.abort();
    if (options.signal) {
      if (options.signal.aborted) controller.abort();
      else options.signal.addEventListener("abort", onAbort, { once: true });
    }
    try {
      const response = await fetch(`${this.endpoint}${path}`, {
        method: options.method,
        headers: {
          authorization: `Bearer ${this.credential}`,
          "content-type": "application/json",
        },
        ...(options.body !== undefined ? { body: options.body } : {}),
        redirect: "error",
        signal: controller.signal,
      });
      if (!response.ok) {
        let code = "request_rejected";
        try {
          const payload: unknown = await response.json();
          if (payload && typeof payload === "object" && !Array.isArray(payload)) {
            const error = (payload as { error?: unknown }).error;
            if (typeof error === "string" && error.trim() !== "") code = error;
          }
        } catch {
          // Keep the generic code when the rejection has no JSON body.
        }
        throw new ProtocolError(code, `host returned HTTP ${response.status}`);
      }
      return await response.json();
    } catch (error) {
      if (error instanceof ProtocolError) throw error;
      if (options.signal?.aborted) {
        throw new ProtocolError("request_aborted", "request was cancelled");
      }
      throw new ProtocolError("request_failed", "launch host request failed");
    } finally {
      clearTimeout(timeout);
      options.signal?.removeEventListener("abort", onAbort);
    }
  }
}
