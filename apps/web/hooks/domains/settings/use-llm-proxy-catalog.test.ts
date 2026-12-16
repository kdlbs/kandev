import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { useLLMProxyCatalog } from "./use-llm-proxy-catalog";

const transport = vi.hoisted(() => ({ fetchCatalog: vi.fn() }));
vi.mock("@/lib/api/domains/llm-proxy-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/llm-proxy-api")>()),
  fetchLLMProxyCatalog: transport.fetchCatalog,
}));

const catalog = {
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
};

beforeEach(() => transport.fetchCatalog.mockReset());
afterEach(cleanup);

describe("useLLMProxyCatalog", () => {
  it("loads the typed response and normalizes older shapes", async () => {
    transport.fetchCatalog.mockResolvedValueOnce({ routes: undefined, adapters: undefined });
    const { result } = renderHook(() => useLLMProxyCatalog());

    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.catalog).toEqual({
      routes: [],
      adapters: [],
      limits: { max_agents: 16, max_routes_per_agent: 16, max_config_bytes: 8192 },
    });
    expect(result.current.error).toBeNull();
  });

  it("maps an unavailable backend to a retryable state", async () => {
    transport.fetchCatalog.mockRejectedValueOnce(new ApiError("unavailable", 503, null));
    const { result } = renderHook(() => useLLMProxyCatalog());

    await waitFor(() => expect(result.current.error).toBe("unavailable"));
    expect(result.current.catalog).toBeNull();

    transport.fetchCatalog.mockResolvedValueOnce(catalog);
    act(() => result.current.retry());
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.catalog?.adapters[0]?.qualified).toBe(false);
  });

  it("reports a non-availability read failure separately", async () => {
    transport.fetchCatalog.mockRejectedValueOnce(new ApiError("failed", 500, null));
    const { result } = renderHook(() => useLLMProxyCatalog());
    await waitFor(() => expect(result.current.error).toBe("failed"));
    expect(result.current.catalog).toBeNull();
  });

  it("does not fetch when disabled", async () => {
    renderHook(() => useLLMProxyCatalog({ enabled: false }));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(transport.fetchCatalog).not.toHaveBeenCalled();
  });
});
