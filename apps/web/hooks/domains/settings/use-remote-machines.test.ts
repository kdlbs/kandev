import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { registerRemoteMachinesHandlers } from "@/lib/ws/handlers/remote-machines";
import { REMOTE_MACHINES_POLL_MS, useRemoteMachines } from "./use-remote-machines";

const listRemoteMachines = vi.fn();
vi.mock("@/lib/api/domains/remote-machines-api", () => ({
  listRemoteMachines: () => listRemoteMachines(),
}));

function setup(enabled = true) {
  const wrapper = ({ children }: { children: ReactNode }) =>
    createElement(StateProvider, null, children);
  const hook = renderHook(
    () => ({ machines: useRemoteMachines(enabled), store: useAppStoreApi() }),
    { wrapper },
  );
  return { store: hook.result.current.store, hook };
}

describe("useRemoteMachines", () => {
  beforeEach(() => {
    listRemoteMachines.mockReset();
    listRemoteMachines.mockResolvedValue({ links: [], machines: [] });
  });
  afterEach(() => vi.useRealTimers());

  it("refetches when the change signal arrives", async () => {
    const { store } = setup();
    await waitFor(() => expect(listRemoteMachines).toHaveBeenCalledTimes(1));
    const handlers = registerRemoteMachinesHandlers(store);
    act(() => handlers["remote_machines.changed"]?.({} as never));
    await waitFor(() => expect(listRemoteMachines).toHaveBeenCalledTimes(2));
  });

  it("polls while visible", async () => {
    vi.useFakeTimers();
    setup();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(REMOTE_MACHINES_POLL_MS);
    });
    expect(listRemoteMachines).toHaveBeenCalledTimes(2);
  });

  it("keeps the newest overview when two consumers resolve out of order", async () => {
    const resolvers: Array<(value: unknown) => void> = [];
    listRemoteMachines.mockImplementation(() => new Promise((r) => resolvers.push(r)));
    const wrapper = ({ children }: { children: ReactNode }) =>
      createElement(StateProvider, null, children);
    const hook = renderHook(
      () => ({ a: useRemoteMachines(true), b: useRemoteMachines(true), store: useAppStoreApi() }),
      { wrapper },
    );
    await waitFor(() => expect(resolvers).toHaveLength(2));
    const newer = { links: [], machines: [{ id: "new" }] };
    await act(async () => resolvers[1](newer));
    await act(async () => resolvers[0]({ links: [], machines: [{ id: "old" }] }));
    expect(hook.result.current.store.getState().remoteMachines.overview).toEqual(newer);
  });

  it("does nothing when disabled", async () => {
    setup(false);
    await act(async () => {});
    expect(listRemoteMachines).not.toHaveBeenCalled();
  });
});
