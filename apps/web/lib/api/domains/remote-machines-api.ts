import { fetchJson, type ApiRequestOptions } from "../client";
import type {
  CreateRemoteMachineLinkRequest,
  CreatedRemoteMachineLink,
  RemoteMachineDecision,
  RemoteMachineLink,
  RemoteMachinesOverview,
} from "@/lib/types/http-remote-machines";

const root = "/api/v1/remote-machines";

function send<T>(path: string, method: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method };
  if (body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }
  return fetchJson<T>(`${root}${path}`, { cache: "no-store", init });
}

export function listRemoteMachines(options?: ApiRequestOptions): Promise<RemoteMachinesOverview> {
  return fetchJson(root, { ...options, cache: "no-store" });
}

export function createRemoteMachineLink(
  request: CreateRemoteMachineLinkRequest,
): Promise<CreatedRemoteMachineLink> {
  return send("/links", "POST", request);
}

export function getRemoteMachineLinkSecret(id: string): Promise<{ secret: string }> {
  return send(`/links/${encodeURIComponent(id)}/secret`, "GET");
}

export function closeRemoteMachineLink(id: string): Promise<RemoteMachineLink> {
  return send(`/links/${encodeURIComponent(id)}/close`, "POST");
}

export function decideRemoteMachine(id: string, decision: RemoteMachineDecision): Promise<unknown> {
  return send(`/machines/${encodeURIComponent(id)}/${decision}`, "POST");
}

export function dismissRemoteMachine(id: string): Promise<unknown> {
  return send(`/machines/${encodeURIComponent(id)}`, "DELETE");
}
