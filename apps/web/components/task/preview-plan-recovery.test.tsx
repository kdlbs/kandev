import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TaskSession } from "@/lib/types/http";
import { StateProvider } from "@/components/state-provider";
import { PreviewRecoveryRegion } from "./preview-plan-recovery";

vi.mock("./new-session-dialog", () => ({ NewSessionDialog: () => null }));

const session = {
  id: "session-1",
  task_id: "task-1",
  route_generation: 3,
  route_state: "action_required",
  state: "WAITING_FOR_INPUT",
} as TaskSession;

const resumption = {
  resumptionState: "idle",
  error: null,
  notice: null,
  recoveryFailure: null,
} as never;

function renderRegion(viewMode: "session" | "plan", value: TaskSession) {
  render(
    <StateProvider>
      <PreviewRecoveryRegion
        viewMode={viewMode}
        session={value}
        ownedByChat={false}
        taskId="task-1"
        resumption={resumption}
      />
    </StateProvider>,
  );
}

describe("PreviewRecoveryRegion route controls", () => {
  afterEach(cleanup);

  it("offers the route controls on the Plan tab, which replaces the chat", () => {
    renderRegion("plan", session);
    expect(screen.getByTestId("dynamic-route-retry")).toBeTruthy();
    fireEvent.pointerDown(screen.getByTestId("dynamic-route-more-actions"), { button: 0 });
    expect(screen.getByTestId("dynamic-route-stop")).toBeTruthy();
  });

  it("leaves the controls to the chat on a session tab", () => {
    renderRegion("session", session);
    expect(screen.queryByTestId("dynamic-route-recovery")).toBeNull();
  });

  it("renders nothing on the Plan tab when no recovery is pending", () => {
    renderRegion("plan", { ...session, route_state: "active" });
    expect(screen.queryByTestId("preview-plan-recovery")).toBeNull();
  });
});
