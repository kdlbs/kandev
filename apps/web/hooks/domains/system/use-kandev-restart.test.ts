import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  fetchSystemInfo: vi.fn(),
  requestRestart: vi.fn(),
  registerBackendReloadOwner: vi.fn(),
  releaseBackendReloadOwner: vi.fn(),
}));

vi.mock("@/lib/api/domains/system-api", () => ({
  fetchSystemInfo: mocks.fetchSystemInfo,
  requestRestart: mocks.requestRestart,
}));
vi.mock("@/lib/platform/backend-reload-coordinator", () => ({
  registerBackendReloadOwner: () => {
    mocks.registerBackendReloadOwner();
    return mocks.releaseBackendReloadOwner;
  },
}));

import { useKandevRestart } from "./use-kandev-restart";

beforeEach(() => {
  mocks.fetchSystemInfo.mockReset();
  mocks.requestRestart.mockReset();
  mocks.registerBackendReloadOwner.mockReset();
  mocks.releaseBackendReloadOwner.mockReset();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("useKandevRestart", () => {
  it("starts a restart and waits for a new boot id", async () => {
    mocks.fetchSystemInfo
      .mockResolvedValueOnce({ boot_id: "boot-1" })
      .mockResolvedValue({ boot_id: "boot-2" });
    mocks.requestRestart.mockResolvedValue({ accepted: true, message: "Restarting" });
    const onComplete = vi.fn();

    const { result } = renderHook(() => useKandevRestart({ onComplete }));

    await act(async () => {
      await result.current.start();
    });

    expect(mocks.requestRestart).toHaveBeenCalledTimes(1);
    expect(mocks.registerBackendReloadOwner).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(result.current.phase).toBe("done"));
    expect(onComplete).toHaveBeenCalledTimes(1);
  });

  it("keeps waiting while the backend is unreachable", async () => {
    mocks.fetchSystemInfo
      .mockResolvedValueOnce({ boot_id: "boot-1" })
      .mockRejectedValue(new Error("connection refused"));
    mocks.requestRestart.mockResolvedValue({ accepted: true, message: "Restarting" });

    const { result } = renderHook(() => useKandevRestart());

    await act(async () => {
      await result.current.start();
    });

    await waitFor(() => expect(result.current.phase).toBe("restarting"));
    expect(result.current.isRestarting).toBe(true);
  });

  it("keeps waiting when startup takes longer than three minutes", async () => {
    vi.useFakeTimers();
    mocks.fetchSystemInfo
      .mockResolvedValueOnce({ boot_id: "boot-1" })
      .mockRejectedValue(new Error("connection refused"));
    mocks.requestRestart.mockResolvedValue({ accepted: true, message: "Restarting" });

    const { result } = renderHook(() => useKandevRestart());

    await act(async () => {
      await result.current.start();
    });
    expect(result.current.phase).toBe("restarting");

    await act(async () => {
      await vi.advanceTimersByTimeAsync(180_001);
    });

    expect(result.current.phase).toBe("restarting");
    expect(result.current.errorMessage).toBeNull();
  });

  it("reports an error when the restart request fails", async () => {
    mocks.fetchSystemInfo.mockResolvedValueOnce({ boot_id: "boot-1" });
    mocks.requestRestart.mockRejectedValue(new Error("unsupported launch mode"));

    const { result } = renderHook(() => useKandevRestart());

    await act(async () => {
      await result.current.start();
    });

    expect(mocks.fetchSystemInfo).toHaveBeenCalledTimes(1);
    expect(mocks.fetchSystemInfo.mock.invocationCallOrder[0]).toBeLessThan(
      mocks.requestRestart.mock.invocationCallOrder[0],
    );
    expect(result.current.phase).toBe("error");
    expect(result.current.errorMessage).toBe("unsupported launch mode");
    expect(mocks.releaseBackendReloadOwner).toHaveBeenCalledTimes(1);
  });

  it("ignores duplicate starts while a restart is already active", async () => {
    mocks.fetchSystemInfo.mockResolvedValueOnce({ boot_id: "boot-1" });
    let releaseRestart!: () => void;
    const restartStarted = new Promise<void>((resolve) => {
      mocks.requestRestart.mockImplementationOnce(
        () =>
          new Promise((release) => {
            releaseRestart = () => release({ accepted: true, message: "Restarting" });
            resolve();
          }),
      );
    });

    const { result } = renderHook(() => useKandevRestart());

    let firstStart!: Promise<void>;
    await act(async () => {
      firstStart = result.current.start();
      await restartStarted;
    });

    await act(async () => {
      await result.current.start();
    });
    expect(mocks.fetchSystemInfo).toHaveBeenCalledTimes(1);
    expect(mocks.requestRestart).toHaveBeenCalledTimes(1);

    releaseRestart();
    await act(async () => {
      await firstStart;
    });

    await waitFor(() => expect(result.current.phase).toBe("restarting"));
    expect(mocks.requestRestart).toHaveBeenCalledTimes(1);
  });
});

describe("restart after restore", () => {
  it("starts a restore restart without asking the closed backend for its boot ID", async () => {
    mocks.fetchSystemInfo.mockResolvedValue({ boot_id: "boot-2" });
    const restart = vi.fn().mockResolvedValue(undefined);
    const { result } = renderHook(() =>
      useKandevRestart({ recovery: { bootID: "boot-1", restart } }),
    );

    await act(async () => result.current.start());

    expect(restart).toHaveBeenCalledOnce();
    expect(mocks.requestRestart).not.toHaveBeenCalled();
    await waitFor(() => expect(result.current.phase).toBe("done"));
  });

  it("recognizes the new boot when the restore restart reply is lost", async () => {
    mocks.fetchSystemInfo.mockResolvedValue({ boot_id: "boot-2" });
    const restart = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const { result } = renderHook(() =>
      useKandevRestart({ recovery: { bootID: "boot-1", restart } }),
    );

    await act(async () => result.current.start());

    await waitFor(() => expect(result.current.phase).toBe("done"));
    expect(result.current.errorMessage).toBeNull();
    expect(restart).toHaveBeenCalledOnce();
  });

  it("reports an unconfirmed restart if it never observes a new backend", async () => {
    vi.useFakeTimers();
    mocks.fetchSystemInfo.mockRejectedValue(new Error("Backend unavailable"));
    const restart = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const { result } = renderHook(() =>
      useKandevRestart({ recovery: { bootID: "boot-1", restart } }),
    );

    await act(async () => result.current.start());
    expect(result.current.phase).toBe("restarting");
    await act(async () => vi.advanceTimersByTimeAsync(180_001));

    expect(result.current.phase).toBe("error");
    expect(mocks.releaseBackendReloadOwner).toHaveBeenCalledOnce();
  });
});
