import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AuthSliceState } from "@/lib/state/slices/auth/types";
import { useSecrets } from "./use-secrets";
import { useOrgSecretOptions } from "./use-org-secret-options";

const transport = vi.hoisted(() => ({ list: vi.fn() }));
vi.mock("@/lib/api/domains/secrets-api", () => ({ listSecrets: transport.list }));
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});
function wrapper({ children }: { children: ReactNode }) {
  return <StateProvider>{children}</StateProvider>;
}
function identity(id: string): AuthSliceState["auth"] {
  return {
    mode: "enabled",
    authenticated: true,
    user: { id, role: "admin", status: "active", email: `${id}@test.invalid`, display_name: id },
  };
}

// @covers AC-WORKSPACES-ORG-SECRETS-006.1 AC-WORKSPACES-ORG-SECRETS-005.3
it("isolates account changes, ignores a stale response, and distinguishes denial from empty", async () => {
  let resolveOld!: (value: unknown[]) => void;
  transport.list.mockReturnValueOnce(
    new Promise((resolve) => {
      resolveOld = resolve;
    }),
  );
  transport.list.mockRejectedValueOnce(new Error("denied"));
  const view = renderHook(() => ({ store: useAppStoreApi(), options: useOrgSecretOptions(true) }), {
    wrapper,
  });
  expect(transport.list).not.toHaveBeenCalled();
  act(() => view.result.current.store.getState().setAuthState(identity("alice")));
  expect(view.result.current.options.loaded).toBe(false);
  await act(async () => view.result.current.store.getState().setAuthState(identity("bob")));
  expect(view.result.current.options.failed).toBe(true);
  await act(async () => resolveOld([{ id: "private-alice", owner_kind: "org" }]));
  expect(view.result.current.options.items).toEqual([]);
  expect(view.result.current.options.failed).toBe(true);
  act(() => view.result.current.store.getState().clearAuthenticated());
  expect(view.result.current.options.failed).toBe(false);
  expect(view.result.current.options.items).toEqual([]);
});

it("includes org metadata explicitly without publishing it to the personal cache", async () => {
  const secret = { id: "org-row", name: "shared-token", owner_kind: "org" };
  transport.list.mockResolvedValue([secret, { id: "personal", owner_kind: "user" }]);
  const view = renderHook(() => ({ store: useAppStoreApi(), options: useOrgSecretOptions(true) }), {
    wrapper,
  });
  await act(async () => view.result.current.store.getState().setAuthState(identity("alice")));
  expect(view.result.current.options.items).toEqual([secret]);
  expect(view.result.current.store.getState().secrets.items).toEqual([]);
  expect(transport.list).toHaveBeenCalledWith(
    expect.objectContaining({ scope: "global", includeOrg: true }),
  );
});

it("preserves a newer local save over an initial read and ignores old-account mutations", async () => {
  let resolve!: (value: unknown[]) => void;
  transport.list.mockReturnValueOnce(
    new Promise((yes) => {
      resolve = yes;
    }),
  );
  transport.list.mockReturnValueOnce(new Promise(() => {}));
  transport.list.mockResolvedValueOnce([{ id: "bob-org", owner_kind: "org" }]);
  const view = renderHook(() => ({ store: useAppStoreApi(), options: useOrgSecretOptions(true) }), {
    wrapper,
  });
  act(() => view.result.current.store.getState().setAuthState(identity("alice")));
  const aliceMutation = view.result.current.options.setItems;
  const saved = {
    id: "saved",
    name: "Saved",
    has_value: true,
    owner_kind: "org" as const,
    created_at: "",
    updated_at: "",
  };
  act(() => aliceMutation(() => [saved]));
  await act(async () => resolve([]));
  expect(view.result.current.options.items).toEqual([saved]);
  await act(async () => view.result.current.store.getState().setAuthState(identity("bob")));
  act(() => aliceMutation(() => [saved]));
  expect(view.result.current.options.items).toEqual([{ id: "bob-org", owner_kind: "org" }]);
});

it("keeps a pending org list when a personal secret is deleted", async () => {
  const personal = {
    id: "personal",
    name: "Personal",
    has_value: true,
    created_at: "",
    updated_at: "",
  };
  const org = { ...personal, id: "org", owner_kind: "org" as const };
  let resolve!: (items: (typeof org)[]) => void;
  transport.list.mockReturnValueOnce(
    new Promise((yes) => {
      resolve = yes;
    }),
  );
  function personalWrapper({ children }: { children: ReactNode }) {
    return (
      <StateProvider
        initialState={{
          auth: identity("alice"),
          secrets: { items: [personal], loaded: true, loading: false },
        }}
      >
        {children}
      </StateProvider>
    );
  }
  const view = renderHook(
    () => ({ store: useAppStoreApi(), options: useSecrets("global", undefined, undefined, true) }),
    { wrapper: personalWrapper },
  );
  act(() => view.result.current.options.removeSecret(personal.id));
  await act(async () => resolve([org]));
  expect(view.result.current.options.items).toEqual([org]);
  expect(view.result.current.store.getState().secrets.items).toEqual([]);
});

it("reconciles existing rows when a save completes during the initial list", async () => {
  let resolveInitial!: (value: unknown[]) => void;
  const existing = {
    id: "existing",
    name: "Existing",
    owner_kind: "org" as const,
    has_value: true,
    created_at: "",
    updated_at: "",
  };
  const saved = { ...existing, id: "saved", name: "Saved" };
  transport.list.mockReturnValueOnce(
    new Promise((resolve) => {
      resolveInitial = resolve;
    }),
  );
  transport.list.mockResolvedValue([existing, saved]);
  const view = renderHook(() => ({ store: useAppStoreApi(), options: useOrgSecretOptions(true) }), {
    wrapper,
  });
  act(() => view.result.current.store.getState().setAuthState(identity("alice")));
  await act(async () => view.result.current.options.setItems((items) => [...items, saved]));
  await act(async () => resolveInitial([existing]));
  expect(view.result.current.options.items).toEqual([existing, saved]);
});
