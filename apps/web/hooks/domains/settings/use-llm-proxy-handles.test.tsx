import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import { useLLMProxyHandles } from "./use-llm-proxy-handles";

const transport = vi.hoisted(() => ({
  list: vi.fn(),
  create: vi.fn(),
  revoke: vi.fn(),
}));

vi.mock("@/lib/api/domains/llm-proxy-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/llm-proxy-api")>()),
  listLLMProxySecretHandles: transport.list,
  createLLMProxySecretHandle: transport.create,
  revokeLLMProxySecretHandle: transport.revoke,
}));

type HandlesProps = {
  workspaceId: string;
  enabled: boolean;
  identityKey: string;
};

let handleSequence = 0;

function handle(overrides: Partial<LLMProxySecretHandle> = {}): LLMProxySecretHandle {
  handleSequence += 1;
  return {
    id: `handle-${handleSequence}`,
    workspace_id: "ws-1",
    name: `Team key ${handleSequence}`,
    route_id: "/anthropic",
    auth_kind: "x_api_key",
    created_at: "2026-12-06T00:00:00Z",
    updated_at: "2026-12-06T00:00:00Z",
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((resolveValue, rejectValue) => {
    resolve = resolveValue;
    reject = rejectValue;
  });
  return { promise, resolve, reject };
}

function renderHandles(initialProps: Partial<HandlesProps> = {}) {
  return renderHook(
    (props: HandlesProps) =>
      useLLMProxyHandles({
        workspaceId: props.workspaceId,
        enabled: props.enabled,
        identityKey: props.identityKey,
      }),
    {
      initialProps: {
        workspaceId: "ws-1",
        enabled: true,
        identityKey: "user-1",
        ...initialProps,
      },
    },
  );
}

beforeEach(() => {
  handleSequence = 0;
  transport.list.mockReset();
  transport.create.mockReset();
  transport.revoke.mockReset();
});

afterEach(cleanup);

describe("useLLMProxyHandles metadata reads", () => {
  it("loads the workspace's metadata-only handles", async () => {
    const row = handle();
    transport.list.mockResolvedValueOnce([row]);
    const { result } = renderHandles();

    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loaded).toBe(true));
    expect(result.current.handles).toEqual([row]);
    expect(result.current.error).toBeNull();
    expect(transport.list).toHaveBeenCalledTimes(1);
    expect(transport.list.mock.calls[0][0]).toBe("ws-1");
  });

  it("maps the multi-user-required 403 to auth_required", async () => {
    transport.list.mockRejectedValueOnce(
      new ApiError("admin-bound secret-use handles require multi-user authentication", 403, null),
    );
    const { result } = renderHandles();

    await waitFor(() => expect(result.current.error).toBe("auth_required"));
    expect(result.current.loaded).toBe(true);
    expect(result.current.handles).toEqual([]);
  });

  it("maps an ordinary 403 to forbidden", async () => {
    transport.list.mockRejectedValueOnce(new ApiError("forbidden", 403, null));
    const { result } = renderHandles();

    await waitFor(() => expect(result.current.error).toBe("forbidden"));
  });

  it("maps a 503 to a retryable unavailable state", async () => {
    transport.list.mockRejectedValueOnce(
      new ApiError("llm proxy credential service unavailable", 503, null),
    );
    const { result } = renderHandles();

    await waitFor(() => expect(result.current.error).toBe("unavailable"));
    transport.list.mockResolvedValueOnce([handle()]);
    act(() => result.current.refresh());
    await waitFor(() => expect(result.current.error).toBeNull());
    await waitFor(() => expect(result.current.handles).toHaveLength(1));
  });

  it("ignores a late response from the previous workspace", async () => {
    const oldRead = deferred<LLMProxySecretHandle[]>();
    const newRead = deferred<LLMProxySecretHandle[]>();
    transport.list.mockReturnValueOnce(oldRead.promise).mockReturnValueOnce(newRead.promise);
    const { result, rerender } = renderHandles();

    rerender({ workspaceId: "ws-2", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
    const current = handle({ workspace_id: "ws-2" });
    await act(async () => {
      newRead.resolve([current]);
    });
    await waitFor(() => expect(result.current.handles).toEqual([current]));

    await act(async () => {
      oldRead.resolve([handle({ workspace_id: "ws-1" })]);
    });
    expect(result.current.handles).toEqual([current]);
  });

  it("ignores a late response from the previous identity", async () => {
    const oldRead = deferred<LLMProxySecretHandle[]>();
    const newRead = deferred<LLMProxySecretHandle[]>();
    transport.list.mockReturnValueOnce(oldRead.promise).mockReturnValueOnce(newRead.promise);
    const { result, rerender } = renderHandles();

    rerender({ workspaceId: "ws-1", enabled: true, identityKey: "user-2" });
    await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
    const current = handle({ name: "Second identity key" });
    await act(async () => {
      newRead.resolve([current]);
    });
    await waitFor(() => expect(result.current.handles).toEqual([current]));

    await act(async () => {
      oldRead.resolve([handle({ name: "First identity key" })]);
    });
    expect(result.current.handles).toEqual([current]);
  });
});

describe("useLLMProxyHandles mutations", () => {
  it("adds created metadata immediately and refreshes the list", async () => {
    const existing = handle();
    const created = handle({ name: "Created key", route_id: "/openai" });
    transport.list.mockResolvedValueOnce([existing]).mockResolvedValueOnce([existing, created]);
    transport.create.mockResolvedValueOnce(created);
    const { result } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    let returned: LLMProxySecretHandle | undefined;
    await act(async () => {
      returned = await result.current.create({
        name: "Created key",
        route_id: "/openai",
        auth_kind: "authorization_bearer",
        value: "  keep the typed value  ",
      });
    });

    expect(returned).toEqual(created);
    expect(transport.create).toHaveBeenCalledWith("ws-1", {
      name: "Created key",
      route_id: "/openai",
      auth_kind: "authorization_bearer",
      value: "  keep the typed value  ",
    });
    expect(result.current.handles).toEqual([existing, created]);
    await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  });

  it("removes the row on a successful revoke and refreshes", async () => {
    const removed = handle();
    const kept = handle();
    transport.list.mockResolvedValueOnce([removed, kept]).mockResolvedValueOnce([kept]);
    transport.revoke.mockResolvedValueOnce(undefined);
    const { result } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    await act(async () => {
      await result.current.revoke(removed.id);
    });

    expect(transport.revoke).toHaveBeenCalledWith("ws-1", removed.id);
    expect(result.current.handles).toEqual([kept]);
    expect(result.current.revokingId).toBeNull();
    await waitFor(() => expect(transport.list).toHaveBeenCalledTimes(2));
  });

  it("keeps the row and reports when a revoke fails", async () => {
    const row = handle();
    const failure = new ApiError("private server details", 403, null);
    transport.list.mockResolvedValueOnce([row]).mockResolvedValueOnce([row]);
    transport.revoke.mockRejectedValueOnce(failure);
    const { result } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    await expect(
      act(async () => {
        await result.current.revoke(row.id);
      }),
    ).rejects.toBe(failure);

    expect(result.current.handles).toEqual([row]);
    expect(result.current.revokingId).toBeNull();
    expect(transport.list).toHaveBeenCalledTimes(2);
  });

  it("reconciles an already revoked handle and closes the row", async () => {
    const row = handle();
    transport.list.mockResolvedValueOnce([row]).mockResolvedValueOnce([]);
    transport.revoke.mockRejectedValueOnce(new ApiError("not found", 404, null));
    const { result } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    await act(async () => {
      await result.current.revoke(row.id);
    });

    expect(result.current.handles).toEqual([]);
    expect(result.current.error).toBeNull();
    expect(transport.list).toHaveBeenCalledTimes(2);
  });
});

describe("useLLMProxyHandles create fencing", () => {
  it("ignores a create that completes after returning to the original context", async () => {
    const oldRow = handle({ workspace_id: "ws-1" });
    const nextRow = handle({ workspace_id: "ws-2" });
    const created = handle({ workspace_id: "ws-1", name: "Late key" });
    const create = deferred<LLMProxySecretHandle>();
    transport.list
      .mockResolvedValueOnce([oldRow])
      .mockResolvedValueOnce([nextRow])
      .mockResolvedValueOnce([oldRow]);
    transport.create.mockReturnValueOnce(create.promise);
    const { result, rerender } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    let pending: Promise<LLMProxySecretHandle> | undefined;
    act(() => {
      pending = result.current.create({
        name: "Late key",
        route_id: "/openai",
        auth_kind: "authorization_bearer",
        value: "late-value",
      });
    });
    expect(result.current.creating).toBe(true);

    rerender({ workspaceId: "ws-2", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(result.current.handles).toEqual([nextRow]));
    expect(result.current.creating).toBe(false);

    rerender({ workspaceId: "ws-1", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(result.current.handles).toEqual([oldRow]));

    await act(async () => {
      create.resolve(created);
      await pending;
    });
    expect(result.current.handles).toEqual([oldRow]);
    expect(result.current.creating).toBe(false);
  });
});

describe("useLLMProxyHandles revoke fencing", () => {
  it("ignores a revoke that completes after returning to the original context", async () => {
    const oldRow = handle({ workspace_id: "ws-1" });
    const nextRow = handle({ workspace_id: "ws-2" });
    const revoke = deferred<void>();
    transport.list
      .mockResolvedValueOnce([oldRow])
      .mockResolvedValueOnce([nextRow])
      .mockResolvedValueOnce([oldRow]);
    transport.revoke.mockReturnValueOnce(revoke.promise);
    const { result, rerender } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    let pending: Promise<void> | undefined;
    act(() => {
      pending = result.current.revoke(oldRow.id);
    });
    expect(result.current.revokingId).toBe(oldRow.id);

    rerender({ workspaceId: "ws-2", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(result.current.handles).toEqual([nextRow]));
    expect(result.current.revokingId).toBeNull();

    rerender({ workspaceId: "ws-1", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(result.current.handles).toEqual([oldRow]));

    await act(async () => {
      revoke.resolve();
      await pending;
    });
    expect(result.current.handles).toEqual([oldRow]);
    expect(result.current.revokingId).toBeNull();
  });

  it("does not strand a new context's rows or busy state after a late revoke", async () => {
    const oldRow = handle({ workspace_id: "ws-1" });
    const nextRow = handle({ workspace_id: "ws-2" });
    const revoke = deferred<void>();
    transport.list.mockResolvedValueOnce([oldRow]).mockResolvedValueOnce([nextRow]);
    transport.revoke.mockReturnValueOnce(revoke.promise);
    const { result, rerender } = renderHandles();
    await waitFor(() => expect(result.current.loaded).toBe(true));

    let pending: Promise<void> | undefined;
    act(() => {
      pending = result.current.revoke(oldRow.id);
    });
    expect(result.current.revokingId).toBe(oldRow.id);

    rerender({ workspaceId: "ws-2", enabled: true, identityKey: "user-1" });
    await waitFor(() => expect(result.current.handles).toEqual([nextRow]));
    expect(result.current.revokingId).toBeNull();

    await act(async () => {
      revoke.resolve();
      await pending;
    });
    expect(result.current.handles).toEqual([nextRow]);
    expect(result.current.revokingId).toBeNull();

    transport.list.mockResolvedValueOnce([oldRow]);
    rerender({ workspaceId: "ws-1", enabled: true, identityKey: "user-1" });
    expect(result.current.revokingId).toBeNull();
  });
});
