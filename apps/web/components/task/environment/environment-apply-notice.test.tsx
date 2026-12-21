import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { environmentReloadOffer } from "@/hooks/domains/session/use-environment-reload";
import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";
import { EnvironmentApplyNotice } from "./environment-apply-notice";
import { EnvironmentReloadPanelFooter } from "./environment-reload-action";

const pending: TaskEnvironmentPendingView = {
  status: "ready",
  environment: true,
  recorded: true,
  identity: "environment-1:execution-1",
  lastKnownPending: true,
  keys: [
    { key: "NEW_KEY", change: "added", cause: "definition" },
    { key: "REMOVED_KEY", change: "removed", cause: "definition" },
    { key: "UPDATED_KEY", change: "changed", cause: "definition" },
    { key: "ROTATED_SECRET", change: "changed", cause: "secret_value" },
    { key: "UNKNOWN_CAUSE", change: "changed" },
  ],
};

afterEach(cleanup);

const RELOAD_ID = "env-apply-notice-reload";
const EXECUTION_ID = "execution-1";

describe("EnvironmentApplyNotice", () => {
  it("labels added, removed, definition-changed and rotated-secret keys", () => {
    render(<EnvironmentApplyNotice pending={pending} />);

    const labels = screen.getAllByTestId("env-apply-notice-key-change");
    expect(labels.map((label) => label.textContent)).toEqual([
      "(added)",
      "(removed)",
      "(definition changed)",
      "(secret rotated)",
      "(changed)",
    ]);
    expect(
      labels.map((label) => [label.getAttribute("data-change"), label.getAttribute("data-cause")]),
    ).toEqual([
      ["added", "definition"],
      ["removed", "definition"],
      ["changed", "definition"],
      ["changed", "secret_value"],
      ["changed", "unknown"],
    ]);
  });
});

const reloadControl = {
  available: true,
  reloading: false,
  disabled: false,
  reload: vi.fn(async () => {}),
};

describe("EnvironmentApplyNotice reload footer", () => {
  it("offers Reload environment for an eligible session", () => {
    render(
      <EnvironmentApplyNotice pending={pending}>
        <EnvironmentReloadPanelFooter control={reloadControl} />
      </EnvironmentApplyNotice>,
    );

    fireEvent.click(screen.getByTestId(RELOAD_ID));
    expect(reloadControl.reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("env-apply-notice-reload-unavailable")).toBeNull();
  });

  it("shows progress and the localized failure while keeping retry", () => {
    const { rerender } = render(
      <EnvironmentReloadPanelFooter
        control={{ ...reloadControl, reloading: true, disabled: true }}
      />,
    );
    const button = screen.getByTestId(RELOAD_ID) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(button.textContent).toBe("Reloading environment");

    rerender(
      <EnvironmentReloadPanelFooter
        control={{
          ...reloadControl,
          failure: {
            state: "failed",
            executionId: EXECUTION_ID,
            code: "conflict",
            key: "NPM_TOKEN",
          },
        }}
      />,
    );
    expect(screen.getByTestId("env-reload-failure").textContent).toContain("NPM_TOKEN");
    expect((screen.getByTestId(RELOAD_ID) as HTMLButtonElement).disabled).toBe(false);
  });

  it("states why reload is unavailable without an action", () => {
    render(
      <EnvironmentReloadPanelFooter
        control={{ ...reloadControl, available: false, unavailableReason: "cannot_restore" }}
      />,
    );

    expect(screen.queryByTestId(RELOAD_ID)).toBeNull();
    expect(screen.getByTestId("env-apply-notice-reload-unavailable").textContent).toContain(
      "can't restore its conversation",
    );
  });

  it("names MCP changes applied in place as the reason reload is unavailable", () => {
    render(
      <EnvironmentReloadPanelFooter
        control={{ ...reloadControl, available: false, unavailableReason: "mcp_applied" }}
      />,
    );

    expect(screen.queryByTestId(RELOAD_ID)).toBeNull();
    expect(screen.getByTestId("env-apply-notice-reload-unavailable").textContent).toContain(
      "MCP changes were applied",
    );
  });
});

describe("environmentReloadOffer", () => {
  const eligible = { ...pending, reload: { available: true } };

  it.each([
    ["loading", { ...eligible, status: "loading" as const }],
    ["unknown", { ...eligible, status: "unavailable" as const }],
    ["current", { ...eligible, keys: [] }],
    ["without an environment", { ...eligible, environment: false }],
    ["unrecorded", { ...eligible, recorded: false }],
    ["missing eligibility", pending],
  ])("offers nothing while %s", (_, view) => {
    expect(environmentReloadOffer(view, EXECUTION_ID)).toEqual({ available: false });
  });

  it("offers reload only with the current execution", () => {
    expect(environmentReloadOffer(eligible, EXECUTION_ID)).toEqual({ available: true });
    expect(environmentReloadOffer(eligible, undefined).available).toBe(false);
  });

  it("returns the reason for an ineligible session", () => {
    const ineligible = { ...pending, reload: { available: false, reason: "passthrough" } };
    expect(environmentReloadOffer(ineligible, EXECUTION_ID)).toEqual({
      available: false,
      unavailableReason: "passthrough",
    });
  });
});
