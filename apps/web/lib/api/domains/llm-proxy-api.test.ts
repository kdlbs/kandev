import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/config", () => ({
  getBackendConfig: () => ({ apiBaseUrl: "http://api.test" }),
}));

import {
  createLLMProxySecretHandle,
  fetchLLMProxyCatalog,
  listLLMProxySecretHandles,
  revokeLLMProxySecretHandle,
} from "./llm-proxy-api";

const fetchSpy = vi.fn<typeof fetch>();
const API_BASE_URL = "http://api.test";
const WORKSPACE_ID = "ws 1";
const HANDLE_ID = "handle/1";

beforeEach(() => {
  fetchSpy.mockReset();
  vi.stubGlobal("fetch", fetchSpy);
});

afterEach(() => vi.unstubAllGlobals());

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("llm proxy catalog API", () => {
  it("reads the catalog with no-store and exposes only the typed fields", async () => {
    fetchSpy.mockResolvedValue(
      jsonResponse({
        routes: [
          {
            route_id: "/openai",
            allowed_auth_kinds: ["authorization_bearer"],
            default_auth_kind: "authorization_bearer",
          },
        ],
        adapters: [
          {
            agent_id: "codex-acp",
            display_name: "Codex",
            qualified: false,
            route_groups: [["/openai"]],
          },
        ],
        limits: { max_agents: 16, max_routes_per_agent: 16, max_config_bytes: 8192 },
      }),
    );

    const catalog = await fetchLLMProxyCatalog();

    const [input, init] = fetchSpy.mock.calls[0] ?? [];
    expect(String(input)).toBe(`${API_BASE_URL}/api/v1/llm-proxy/catalog`);
    expect(init?.cache).toBe("no-store");
    expect(catalog.adapters[0]?.qualified).toBe(false);
  });

  it("surfaces a failed catalog read as an ApiError", async () => {
    fetchSpy.mockResolvedValue(jsonResponse({ error: "unavailable" }, 503));

    await expect(fetchLLMProxyCatalog()).rejects.toMatchObject({ status: 503 });
  });
});

describe("llm proxy handle API", () => {
  it("lists metadata with an encoded workspace path and no-store", async () => {
    fetchSpy.mockResolvedValue(jsonResponse([]));

    await listLLMProxySecretHandles(WORKSPACE_ID);

    const [input, init] = fetchSpy.mock.calls[0] ?? [];
    expect(String(input)).toBe(`${API_BASE_URL}/api/v1/workspaces/ws%201/llm-proxy-secret-handles`);
    expect(init?.cache).toBe("no-store");
  });

  it("sends the write-only value exactly once in the create body", async () => {
    fetchSpy.mockResolvedValue(
      jsonResponse({
        id: "handle-1",
        workspace_id: WORKSPACE_ID,
        name: "Team key",
        route_id: "/anthropic",
        auth_kind: "x_api_key",
        created_at: "2026-01-01T00:00:00Z",
        updated_at: "2026-01-01T00:00:00Z",
      }),
    );

    await createLLMProxySecretHandle(WORKSPACE_ID, {
      name: "Team key",
      route_id: "/anthropic",
      auth_kind: "x_api_key",
      value: "upstream-value",
    });

    const [input, init] = fetchSpy.mock.calls[0] ?? [];
    expect(String(input)).toBe(`${API_BASE_URL}/api/v1/workspaces/ws%201/llm-proxy-secret-handles`);
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe(
      JSON.stringify({
        name: "Team key",
        route_id: "/anthropic",
        auth_kind: "x_api_key",
        value: "upstream-value",
      }),
    );
  });

  it("revokes through DELETE with an encoded handle id", async () => {
    fetchSpy.mockResolvedValue(new Response(null, { status: 204 }));
    await revokeLLMProxySecretHandle(WORKSPACE_ID, HANDLE_ID);
    const [input, init] = fetchSpy.mock.calls[0] ?? [];
    expect(String(input)).toBe(
      `${API_BASE_URL}/api/v1/workspaces/ws%201/llm-proxy-secret-handles/handle%2F1`,
    );
    expect(init?.method).toBe("DELETE");
  });

  it("does not retry a failed create", async () => {
    fetchSpy.mockResolvedValue(jsonResponse({ error: "invalid payload" }, 400));
    await expect(
      createLLMProxySecretHandle(WORKSPACE_ID, {
        name: "Team key",
        route_id: "/openai",
        value: "upstream-value",
      }),
    ).rejects.toMatchObject({ status: 400 });
    expect(fetchSpy).toHaveBeenCalledTimes(1);
  });
});
