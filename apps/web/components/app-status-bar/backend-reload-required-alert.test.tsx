import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { BackendReloadSnapshot } from "@/lib/platform/backend-reload-coordinator";

const reloadState = vi.hoisted(() => ({
  snapshot: {
    reloadRequired: false,
    source: null as BackendReloadSnapshot["source"],
    ownerCount: 0,
    automaticReloadStarted: false,
  },
  listeners: new Set<() => void>(),
}));

vi.mock("@/lib/platform/backend-reload-coordinator", () => ({
  backendReloadCoordinator: {
    getSnapshot: () => reloadState.snapshot,
    subscribe: (listener: () => void) => {
      reloadState.listeners.add(listener);
      return () => reloadState.listeners.delete(listener);
    },
  },
}));

import {
  BackendReloadRequiredNotice,
  useBackendReloadNoticeActive,
} from "./backend-reload-required-alert";

const NOTICE_TEST_ID = "backend-reload-required-alert";

function BackendReloadRequiredAlert() {
  return useBackendReloadNoticeActive() ? <BackendReloadRequiredNotice /> : null;
}

function setSnapshot(snapshot: Partial<typeof reloadState.snapshot>): void {
  reloadState.snapshot = { ...reloadState.snapshot, ...snapshot };
  reloadState.listeners.forEach((listener) => listener());
}

beforeEach(() => {
  reloadState.snapshot = {
    reloadRequired: false,
    source: null,
    ownerCount: 0,
    automaticReloadStarted: false,
  };
  reloadState.listeners.clear();
});

afterEach(cleanup);

describe("BackendReloadRequiredAlert", () => {
  it("shows one persistent reload action after a proven restart", () => {
    act(() => {
      setSnapshot({ reloadRequired: true, source: "boot_id_changed", ownerCount: 0 });
    });

    render(<BackendReloadRequiredAlert />);

    expect(screen.getByTestId(NOTICE_TEST_ID)).toBeTruthy();
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByText("Kandev restarted")).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toContain(
      "Reload to get live data. Unsaved edits on this page will be lost.",
    );
    expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
  });

  it("keeps the global alert hidden while an intentional restart owns recovery", () => {
    setSnapshot({ reloadRequired: true, source: "boot_id_changed", ownerCount: 1 });

    render(<BackendReloadRequiredAlert />);
    expect(screen.queryByTestId(NOTICE_TEST_ID)).toBeNull();

    act(() => {
      setSnapshot({ reloadRequired: true, source: "boot_id_changed", ownerCount: 0 });
    });
    expect(screen.getByTestId(NOTICE_TEST_ID)).toBeTruthy();
  });

  it("reloads the current document only after the user activates the action", () => {
    const reload = vi.fn();
    vi.stubGlobal("location", { ...window.location, reload });
    setSnapshot({ reloadRequired: true, source: "boot_id_changed", ownerCount: 0 });

    render(<BackendReloadRequiredAlert />);
    expect(reload).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Reload" }));
    expect(reload).toHaveBeenCalledOnce();
  });

  it("does not flash while an automatic reload is starting", () => {
    setSnapshot({ reloadRequired: true, source: "boot_id_changed", automaticReloadStarted: true });
    render(<BackendReloadRequiredAlert />);
    expect(screen.queryByTestId(NOTICE_TEST_ID)).toBeNull();
  });
});
