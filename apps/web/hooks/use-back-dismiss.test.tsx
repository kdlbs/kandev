import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useState } from "react";
import {
  pushNavigationState,
  clearNavigationBlockerForTests,
  registerPhoneOverlayHistory,
} from "@/lib/routing/navigation-guard";
import { useBackDismiss } from "./use-back-dismiss";

function Harness() {
  const [open, setOpen] = useState(true);
  useBackDismiss(open, setOpen);
  return open ? (
    <button onClick={() => setOpen(false)}>Close overlay</button>
  ) : (
    <span data-testid="closed">Closed</span>
  );
}

describe("useBackDismiss", () => {
  beforeEach(() => {
    clearNavigationBlockerForTests();
    window.history.replaceState({}, "", "/task");
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("closes the overlay when Back reaches its history entry", () => {
    render(<Harness />);

    fireEvent(
      window,
      new PopStateEvent("popstate", {
        state: { __kandevNavigationPosition: 0 },
      }),
    );

    expect(screen.getByTestId("closed")).toBeTruthy();
    expect(window.location.pathname).toBe("/task");
  });

  it("removes the overlay history step when the user closes it", async () => {
    const back = vi.spyOn(window.history, "back").mockImplementation(() => undefined);
    render(<Harness />);
    fireEvent.click(screen.getByRole("button", { name: "Close overlay" }));

    await waitFor(() => expect(back).toHaveBeenCalledTimes(1));
  });

  it("replaces the overlay entry when navigation starts inside it", () => {
    const back = vi.spyOn(window.history, "back").mockImplementation(() => undefined);
    render(<Harness />);

    pushNavigationState({}, "", "/next");

    expect(window.location.pathname).toBe("/next");
    expect(back).not.toHaveBeenCalled();
  });

  it("keeps a lower overlay open until the next Back", () => {
    const closeFirst = vi.fn();
    const closeSecond = vi.fn();
    registerPhoneOverlayHistory("first", closeFirst);
    registerPhoneOverlayHistory("second", closeSecond);

    fireEvent(
      window,
      new PopStateEvent("popstate", {
        state: { __kandevNavigationPosition: 0 },
      }),
    );

    expect(closeSecond).toHaveBeenCalledOnce();
    expect(closeFirst).not.toHaveBeenCalled();
    expect(window.history.state).toMatchObject({ __kandevPhoneOverlay: "first" });

    fireEvent(
      window,
      new PopStateEvent("popstate", {
        state: { __kandevNavigationPosition: 1 },
      }),
    );

    expect(closeFirst).toHaveBeenCalledOnce();
  });
});
