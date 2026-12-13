import { createElement, type ReactNode } from "react";
import { StateProvider } from "@/components/state-provider";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { useSecretUsage } from "./use-secret-usage";

const mocks = vi.hoisted(() => ({ listSecretUses: vi.fn() }));

vi.mock("@/lib/api/domains/secrets-api", () => ({
  listSecretUses: mocks.listSecretUses,
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, null, children);
}

describe("useSecretUsage", () => {
  it("loads uses for the selected secret and workspace", async () => {
    mocks.listSecretUses.mockResolvedValue([{ id: "use-1", env_key: "TEAM_KEY" }]);
    const { result } = renderHook(() => useSecretUsage("secret-1", "ws-1", true), { wrapper });
    await waitFor(() =>
      expect(result.current.uses).toEqual([{ id: "use-1", env_key: "TEAM_KEY" }]),
    );
    expect(mocks.listSecretUses).toHaveBeenCalledWith("secret-1", {
      workspaceId: "ws-1",
      cache: "no-store",
      init: expect.objectContaining({ signal: expect.any(AbortSignal) }),
    });
  });

  // @covers AC-WORKSPACES-ORG-SECRETS-005.4
  it("loads org usage without fabricating a workspace", async () => {
    mocks.listSecretUses.mockResolvedValue([]);
    const { result } = renderHook(() => useSecretUsage("org-secret", undefined, true), { wrapper });
    await waitFor(() => expect(result.current.uses).toEqual([]));
    expect(mocks.listSecretUses).toHaveBeenCalledWith(
      "org-secret",
      expect.objectContaining({ workspaceId: undefined }),
    );
  });

  it("does not load while closed", () => {
    renderHook(() => useSecretUsage("secret-1", "ws-1", false), { wrapper });
    expect(mocks.listSecretUses).not.toHaveBeenCalled();
  });
});

it("clears retained usage while the same dialog opening fetches fresh history", async () => {
  mocks.listSecretUses.mockResolvedValueOnce([]);
  let resolveFresh!: (value: unknown[]) => void;
  mocks.listSecretUses.mockReturnValueOnce(
    new Promise((resolve) => {
      resolveFresh = resolve;
    }),
  );
  const view = renderHook(({ open }) => useSecretUsage("org-secret", undefined, open), {
    wrapper,
    initialProps: { open: true },
  });
  await waitFor(() => expect(view.result.current.uses).toEqual([]));
  view.rerender({ open: false });
  view.rerender({ open: true });
  expect(view.result.current.uses).toBeNull();
  await act(async () => resolveFresh([{ id: "new-use", env_key: "TOKEN" }]));
  expect(view.result.current.uses).toEqual([{ id: "new-use", env_key: "TOKEN" }]);
});
