import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import { StartupRecoveryBar } from "./startup-recovery-bar";

afterEach(cleanup);

// @covers AC-PLATFORM-BACKLOG-RESUME-002.7
it("keeps Resume beside Sign in after an authentication failure", () => {
  const onResume = vi.fn();
  const metadata = {
    startup_recovery: { id: "round", phase: "failed", try: 1, total: 3, retained: true },
    last_agent_error: {
      scope: "session",
      phase: "bootstrap",
      message: "Recovery failed",
      stamp: "stamp",
      causes: [{ code: "authentication_required", operation: "resume" }],
    },
  };
  render(
    <StateProvider
      initialState={
        {
          taskSessions: { items: { session: { agent_profile_id: "profile", metadata } } },
          agentProfiles: { items: [{ id: "profile" }] },
        } as unknown as Partial<AppState>
      }
    >
      <StartupRecoveryBar
        taskId="task"
        sessionId="session"
        canResume
        onResume={onResume}
        onFresh={vi.fn()}
        onRestore={vi.fn()}
        focusEditor={vi.fn()}
      />
    </StateProvider>,
  );

  expect(screen.getByTestId("recovery-sign-in-button")).toBeTruthy();
  fireEvent.click(screen.getByTestId("recovery-resume-button"));
  expect(onResume).toHaveBeenCalledOnce();
});
