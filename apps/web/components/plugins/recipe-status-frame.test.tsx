import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PluginDataSnapshot, PluginDataStatus } from "@kdlbs/plugin-sdk";
import { createAppStore } from "@/lib/state/store";
import { buildHostApi } from "@/lib/plugins/host-api";
import { RecipeStatusFrame } from "./recipe-status-frame";

const STATUS_CHILD_ID = "status-child";

type StatusSnapshot = PluginDataSnapshot<PluginDataStatus | null>;

function makeResource(initial: StatusSnapshot) {
  let snapshot = initial;
  const listeners = new Set<() => void>();
  const refetch = vi.fn(async () => {});
  return {
    resource: {
      getSnapshot: () => snapshot,
      subscribe: (listener: () => void) => {
        listeners.add(listener);
        return () => {
          listeners.delete(listener);
        };
      },
      refetch,
    },
    publish(next: StatusSnapshot) {
      snapshot = next;
      for (const listener of [...listeners]) listener();
    },
    refetch,
  };
}

afterEach(cleanup);

describe("RecipeStatusFrame", () => {
  it("shows a skeleton while loading", () => {
    const { resource } = makeResource({ kind: "loading" });
    const child = vi.fn(() => <span data-testid={STATUS_CHILD_ID}>child</span>);
    const { container } = render(
      <RecipeStatusFrame resource={resource} onStart={vi.fn()}>
        {child}
      </RecipeStatusFrame>,
    );

    expect(container.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
    expect(screen.queryByRole("button", { name: "Start chat" })).toBeNull();
    expect(child).not.toHaveBeenCalled();
  });

  it("shows an empty prompt with a Start chat action when no chat is selected", () => {
    const { resource } = makeResource({ kind: "ready", value: null });
    const onStart = vi.fn();
    render(
      <RecipeStatusFrame resource={resource} onStart={onStart}>
        {() => <span data-testid={STATUS_CHILD_ID}>child</span>}
      </RecipeStatusFrame>,
    );

    expect(screen.getByText("No chat selected")).not.toBeNull();
    expect(screen.queryByTestId(STATUS_CHILD_ID)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Start chat" }));
    expect(onStart).toHaveBeenCalledTimes(1);
  });

  it("shows an alert with a Retry action when the read fails", () => {
    const { resource, refetch } = makeResource({ kind: "error", code: "offline" });
    render(
      <RecipeStatusFrame resource={resource} onStart={vi.fn()}>
        {() => <span data-testid={STATUS_CHILD_ID}>child</span>}
      </RecipeStatusFrame>,
    );

    const alert = screen.getByRole("alert");
    expect(alert.textContent).toContain("Status unavailable");
    expect(alert.className).not.toContain("text-destructive");
    expect(screen.queryByTestId(STATUS_CHILD_ID)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(refetch).toHaveBeenCalledTimes(1);
  });

  it("renders children with the ready status and announces updates politely", () => {
    const { resource, publish } = makeResource({
      kind: "ready",
      value: { agentLabel: "Claude", state: "WAITING_FOR_INPUT" },
    });
    render(
      <RecipeStatusFrame resource={resource} onStart={vi.fn()}>
        {(status) => (
          <span data-testid={STATUS_CHILD_ID}>
            {status.agentLabel}:{status.stateLabel}
          </span>
        )}
      </RecipeStatusFrame>,
    );

    expect(screen.getByTestId(STATUS_CHILD_ID).textContent).toBe("Claude:Waiting for input");
    const live = screen.getByRole("status");
    expect(live.getAttribute("aria-live")).toBe("polite");
    expect(live.textContent).toBe("Claude is Waiting for input");

    act(() => {
      publish({ kind: "ready", value: { agentLabel: "Claude", state: "IDLE" } });
    });
    expect(screen.getByTestId(STATUS_CHILD_ID).textContent).toBe("Claude:Idle");
    expect(screen.getByRole("status").textContent).toBe("Claude is Idle");
  });

  it("is exposed as host.ui.StatusFrame", () => {
    const host = buildHostApi("kandev-plugin-demo", createAppStore());
    expect(host.ui.StatusFrame).toBe(RecipeStatusFrame);
  });
});
