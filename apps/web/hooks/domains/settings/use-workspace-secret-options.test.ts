import { createElement, type ReactNode } from "react";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { SecretListItem } from "@/lib/types/http-secrets";

const { mockListSecrets } = vi.hoisted(() => ({ mockListSecrets: vi.fn() }));

vi.mock("@/lib/api/domains/secrets-api", () => ({ listSecrets: mockListSecrets }));

import { useWorkspaceSecretOptions } from "./use-workspace-secret-options";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((nextResolve) => {
    resolve = nextResolve;
  });
  return { promise, resolve };
}

function wrapper({ children }: { children: ReactNode }) {
  return createElement(StateProvider, null, children);
}

describe("useWorkspaceSecretOptions", () => {
  beforeEach(() => {
    mockListSecrets.mockReset();
  });

  // @covers AC-WORKSPACES-ORG-SECRETS-005.3
  it("requests eligible org metadata and distinguishes failure from a successful empty list", async () => {
    mockListSecrets.mockRejectedValue(new Error("denied"));
    const { result } = renderHook(() => useWorkspaceSecretOptions("workspace-a"), { wrapper });
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.failed).toBe(true);
    expect(mockListSecrets.mock.calls[0][0].includeOrg).toBe(true);
  });

  it("fences a delayed workspace response after changing account", async () => {
    const pending = deferred<SecretListItem[]>();
    mockListSecrets.mockReturnValueOnce(pending.promise);
    mockListSecrets.mockResolvedValueOnce([]);
    const view = renderHook(
      () => ({ options: useWorkspaceSecretOptions("workspace-a"), store: useAppStoreApi() }),
      { wrapper },
    );
    await act(async () =>
      view.result.current.store.getState().setAuthState({
        mode: "enabled",
        authenticated: true,
        user: {
          id: "bob",
          role: "member",
          status: "active",
          email: "bob@test.invalid",
          display_name: "Bob",
        },
      }),
    );
    await act(async () =>
      pending.resolve([
        {
          id: "alice-private",
          name: "Private",
          has_value: true,
          owner_kind: "org",
          created_at: "",
          updated_at: "",
        },
      ]),
    );
    expect(view.result.current.options.items).toEqual([]);
    expect(view.result.current.options.loaded).toBe(true);
  });

  it("clears and cancels a workspace request when the workspace is removed", () => {
    const pending = deferred<SecretListItem[]>();
    mockListSecrets.mockReturnValue(pending.promise);
    const initialProps: { workspaceId?: string } = { workspaceId: "workspace-a" };
    const view = renderHook(
      ({ workspaceId }: { workspaceId?: string }) => useWorkspaceSecretOptions(workspaceId),
      {
        initialProps,
        wrapper,
      },
    );
    const request = mockListSecrets.mock.calls[0][0] as { init?: { signal?: AbortSignal } };

    view.rerender({ workspaceId: undefined });
    expect(view.result.current.items).toEqual([]);
    expect(view.result.current.loaded).toBe(true);
    expect(view.result.current.loading).toBe(false);
    expect(request.init?.signal?.aborted).toBe(true);

    act(() => pending.resolve([]));
  });
});
