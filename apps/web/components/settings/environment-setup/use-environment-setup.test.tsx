import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { EnvironmentSetupSnapshot } from "@/lib/api/domains/environment-setup-api";
import { useEnvironmentSetup } from "./use-environment-setup";

const { getEnvironmentSetup } = vi.hoisted(() => ({ getEnvironmentSetup: vi.fn() }));

vi.mock("@/lib/api/domains/environment-setup-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/environment-setup-api")>()),
  getEnvironmentSetup,
}));

type PendingRequest = {
  profileId: string;
  resolve: (snapshot: EnvironmentSetupSnapshot) => void;
  reject: (error: Error) => void;
};

let requests: PendingRequest[];

function snapshot(profileId: string, historyCount: number): EnvironmentSetupSnapshot {
  return {
    enabled: true,
    eligible: true,
    executor_profile_id: profileId,
    agent_results: [],
    history_count: historyCount,
  } as EnvironmentSetupSnapshot;
}

function renderSetup(initialProfileId = "profile-a") {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <StateProvider>{children}</StateProvider>
  );
  return renderHook(
    ({ profileId }) => ({ setup: useEnvironmentSetup(profileId), store: useAppStoreApi() }),
    { wrapper, initialProps: { profileId: initialProfileId } },
  );
}

beforeEach(() => {
  requests = [];
  getEnvironmentSetup.mockReset();
  getEnvironmentSetup.mockImplementation(
    (profileId: string) =>
      new Promise<EnvironmentSetupSnapshot>((resolve, reject) => {
        requests.push({ profileId, resolve, reject });
      }),
  );
});

describe("useEnvironmentSetup refresh", () => {
  it("loads again when an update arrives while a request is in flight", async () => {
    const { result } = renderSetup();
    await waitFor(() => expect(requests).toHaveLength(1));

    act(() => result.current.store.getState().invalidateEnvironmentSetup("profile-a"));
    expect(requests).toHaveLength(1);
    await act(async () => requests[0].resolve(snapshot("profile-a", 1)));

    await waitFor(() => expect(requests).toHaveLength(2));
    await act(async () => requests[1].resolve(snapshot("profile-a", 2)));
    await waitFor(() => expect(result.current.setup.snapshot?.history_count).toBe(2));
    expect(result.current.setup.loading).toBe(false);
    expect(requests).toHaveLength(2);
  });

  it("loads again when the request that missed an update fails", async () => {
    const { result } = renderSetup();
    await waitFor(() => expect(requests).toHaveLength(1));

    act(() => result.current.store.getState().invalidateEnvironmentSetup("profile-a"));
    await act(async () => requests[0].reject(new Error("offline")));

    await waitFor(() => expect(requests).toHaveLength(2));
    await act(async () => requests[1].resolve(snapshot("profile-a", 2)));
    await waitFor(() => expect(result.current.setup.snapshot?.history_count).toBe(2));
    expect(result.current.setup.error).toBeNull();
  });

  it("does not retry a failed request without a new update", async () => {
    const { result } = renderSetup();
    await waitFor(() => expect(requests).toHaveLength(1));

    await act(async () => requests[0].reject(new Error("offline")));

    await waitFor(() => expect(result.current.setup.error).not.toBeNull());
    expect(requests).toHaveLength(1);
  });

  it("finishes a profile's load after the user switches to another profile", async () => {
    const { result, rerender } = renderSetup();
    await waitFor(() => expect(requests).toHaveLength(1));

    rerender({ profileId: "profile-b" });
    await waitFor(() => expect(requests).toHaveLength(2));
    await act(async () => requests[1].resolve(snapshot("profile-b", 5)));
    await act(async () => requests[0].resolve(snapshot("profile-a", 3)));
    expect(result.current.setup.snapshot?.executor_profile_id).toBe("profile-b");

    rerender({ profileId: "profile-a" });
    await waitFor(() => expect(result.current.setup.snapshot?.history_count).toBe(3));
    expect(result.current.setup.loading).toBe(false);
  });

  it("ignores an older response that arrives after a newer one", async () => {
    const { result } = renderSetup();
    await waitFor(() => expect(requests).toHaveLength(1));

    act(() => void result.current.setup.actions.refresh());
    await waitFor(() => expect(requests).toHaveLength(2));
    await act(async () => requests[1].resolve(snapshot("profile-a", 2)));
    await act(async () => requests[0].resolve(snapshot("profile-a", 1)));

    expect(result.current.setup.snapshot?.history_count).toBe(2);
    expect(result.current.setup.loading).toBe(false);
  });
});
