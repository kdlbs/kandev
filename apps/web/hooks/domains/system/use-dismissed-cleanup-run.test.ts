import { createElement, type ReactNode } from "react";
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { sizeWarningStorageKey } from "./use-database-size-warning";
import {
  DISMISSED_CLEANUP_RUN_STORAGE_PREFIX,
  dismissedCleanupRunStorageKey,
  useDismissedCleanupRun,
} from "./use-dismissed-cleanup-run";

const DATABASE = "/data/kandev.db";

function provider(userId: string) {
  return function TestProvider({ children }: { children: ReactNode }) {
    return createElement(StateProvider, {
      initialState: {
        auth: {
          mode: "enabled" as const,
          authenticated: true,
          user: {
            id: userId,
            email: `${userId}@example.test`,
            display_name: userId,
            role: "admin" as const,
            status: "active" as const,
          },
        },
      },
      children,
    });
  };
}

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.restoreAllMocks();
});

describe("useDismissedCleanupRun", () => {
  it("uses the size warning key scheme for its own per-user and per-database scope", () => {
    const warningKey = sizeWarningStorageKey("user-1", DATABASE);
    const dismissedKey = dismissedCleanupRunStorageKey("user-1", DATABASE);
    expect(dismissedKey.startsWith(`${DISMISSED_CLEANUP_RUN_STORAGE_PREFIX}:`)).toBe(true);
    expect(dismissedKey).not.toBe(warningKey);
    expect(dismissedKey.split(":").slice(-1)).toEqual(warningKey.split(":").slice(-1));
    expect(dismissedCleanupRunStorageKey("user-2", DATABASE)).not.toBe(dismissedKey);
    expect(dismissedCleanupRunStorageKey("user-1", "/data/other.db")).not.toBe(dismissedKey);
  });

  it("keeps a dismissed run hidden while a different run shows its own result", () => {
    const first = renderHook(() => useDismissedCleanupRun(DATABASE));
    act(() => first.result.current.dismiss("run-1"));
    expect(first.result.current.isDismissed("run-1")).toBe(true);
    expect(first.result.current.isDismissed("run-2")).toBe(false);
    first.unmount();

    const reloaded = renderHook(() => useDismissedCleanupRun(DATABASE));
    expect(reloaded.result.current.isDismissed("run-1")).toBe(true);
    expect(reloaded.result.current.isDismissed("run-2")).toBe(false);
    act(() => reloaded.result.current.dismiss("run-2"));
    expect(reloaded.result.current.isDismissed("run-1")).toBe(false);
    expect(reloaded.result.current.isDismissed("run-2")).toBe(true);
  });

  it("scopes one dismissed run to the signed-in user and database identity", () => {
    const userOne = renderHook(() => useDismissedCleanupRun(DATABASE), {
      wrapper: provider("user-1"),
    });
    act(() => userOne.result.current.dismiss("run-1"));
    userOne.unmount();

    const sameUser = renderHook(() => useDismissedCleanupRun(DATABASE), {
      wrapper: provider("user-1"),
    });
    expect(sameUser.result.current.isDismissed("run-1")).toBe(true);
    sameUser.unmount();

    const otherUser = renderHook(() => useDismissedCleanupRun(DATABASE), {
      wrapper: provider("user-2"),
    });
    expect(otherUser.result.current.isDismissed("run-1")).toBe(false);
    otherUser.unmount();

    const otherDatabase = renderHook(() => useDismissedCleanupRun("/data/other.db"), {
      wrapper: provider("user-1"),
    });
    expect(otherDatabase.result.current.isDismissed("run-1")).toBe(false);
  });

  it("hides the result for the current visit when storage is unavailable", () => {
    vi.spyOn(window.localStorage, "getItem").mockImplementation(() => {
      throw new Error("storage disabled");
    });
    vi.spyOn(window.localStorage, "setItem").mockImplementation(() => {
      throw new Error("quota exceeded");
    });

    const first = renderHook(() => useDismissedCleanupRun(DATABASE));
    expect(() => act(() => first.result.current.dismiss("run-1"))).not.toThrow();
    expect(first.result.current.isDismissed("run-1")).toBe(true);
    first.unmount();

    const reloaded = renderHook(() => useDismissedCleanupRun(DATABASE));
    expect(reloaded.result.current.isDismissed("run-1")).toBe(false);
  });
});
