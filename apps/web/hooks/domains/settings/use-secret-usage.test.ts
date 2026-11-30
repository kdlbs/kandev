import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { useSecretUsage } from "./use-secret-usage";

const mocks = vi.hoisted(() => ({ listSecretUses: vi.fn() }));

vi.mock("@/lib/api/domains/secrets-api", () => ({
  listSecretUses: mocks.listSecretUses,
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("useSecretUsage", () => {
  it("loads uses for the selected secret and workspace", async () => {
    mocks.listSecretUses.mockResolvedValue([{ id: "use-1", env_key: "TEAM_KEY" }]);
    const { result } = renderHook(() => useSecretUsage("secret-1", "ws-1", true));
    await waitFor(() =>
      expect(result.current.uses).toEqual([{ id: "use-1", env_key: "TEAM_KEY" }]),
    );
    expect(mocks.listSecretUses).toHaveBeenCalledWith("secret-1", {
      workspaceId: "ws-1",
      cache: "no-store",
      init: expect.objectContaining({ signal: expect.any(AbortSignal) }),
    });
  });

  it("does not load while closed", () => {
    renderHook(() => useSecretUsage("secret-1", "ws-1", false));
    expect(mocks.listSecretUses).not.toHaveBeenCalled();
  });
});
