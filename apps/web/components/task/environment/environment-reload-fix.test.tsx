import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider } from "@/components/state-provider";
import { EnvironmentReloadPanelFooter } from "./environment-reload-action";

const hooks = vi.hoisted(() => ({
  restart: vi.fn(async () => true),
  reset: vi.fn(async (_opts: { pushBranch: boolean }) => true),
  refresh: vi.fn(async (_sessionId: string) => {}),
}));

vi.mock("@/hooks/domains/session/use-session-restart", () => ({
  useSessionRestart: () => ({ restart: hooks.restart, isRestarting: false }),
}));
vi.mock("@/hooks/domains/session/use-task-environment", () => ({
  useEnvironmentReset: (_taskId: string, onReset: () => void) => ({
    reset: async (opts: { pushBranch: boolean }) => {
      const ok = await hooks.reset(opts);
      if (ok) onReset();
      return ok;
    },
    isResetting: false,
  }),
}));
vi.mock("@/lib/state/task-environment-freshness", () => ({
  retryTaskEnvironmentFreshness: (_store: unknown, sessionId: string) => hooks.refresh(sessionId),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const SESSION_ID = "session-1";
const REASON_ID = "env-apply-notice-reload-unavailable";
const FIX_ID = "env-apply-notice-reload-fix";

function renderFooter(reason: string) {
  render(
    <StateProvider
      initialState={
        {
          taskSessions: {
            items: {
              [SESSION_ID]: {
                id: SESSION_ID,
                task_id: "task-1",
                state: "WAITING_FOR_INPUT",
                worktree_path: "/work/tree",
              },
            },
          },
        } as never
      }
    >
      <EnvironmentReloadPanelFooter
        sessionId={SESSION_ID}
        control={{
          available: false,
          unavailableReason: reason,
          reloading: false,
          disabled: false,
          reload: vi.fn(async () => {}),
        }}
      />
    </StateProvider>,
  );
}

describe("EnvironmentReloadPanelFooter when reload is unavailable", () => {
  it("offers Restart agent after MCP changes were applied in place", () => {
    renderFooter("mcp_applied");

    const reason = screen.getByTestId(REASON_ID);
    expect(reason.getAttribute("data-reason")).toBe("mcp_applied");
    expect(reason.textContent).toContain("MCP changes were applied");
    expect(reason.textContent).toContain("keeps the conversation and files");
    const fix = screen.getByTestId(FIX_ID);
    expect(fix.getAttribute("data-fix")).toBe("restart");
    expect(fix.textContent).toBe("Restart agent");
    fireEvent.click(fix);
    expect(hooks.restart).toHaveBeenCalledTimes(1);
  });

  it.each(["cannot_restore", "passthrough", "unsupported_executor"])(
    "offers Reset environment behind its confirmation for %s",
    (reason) => {
      renderFooter(reason);

      const fix = screen.getByTestId(FIX_ID);
      expect(fix.getAttribute("data-fix")).toBe("reset");
      fireEvent.click(fix);
      expect(screen.getByRole("alertdialog").textContent).toContain("Reset environment?");
      expect(hooks.reset).not.toHaveBeenCalled();
    },
  );

  it("refreshes the shared freshness after a confirmed reset and keeps the dialog on failure", async () => {
    renderFooter("cannot_restore");
    const confirmReset = () => {
      fireEvent.click(screen.getByTestId(FIX_ID));
      fireEvent.click(screen.getByRole("checkbox", { name: /I understand/i }));
      fireEvent.click(screen.getByTestId("reset-env-confirm"));
    };

    hooks.reset.mockResolvedValueOnce(false);
    confirmReset();
    await waitFor(() => expect(hooks.reset).toHaveBeenCalledWith({ pushBranch: false }));
    expect(screen.getByRole("alertdialog")).toBeTruthy();
    expect(hooks.refresh).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("reset-env-confirm"));
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull());
    expect(hooks.refresh).toHaveBeenCalledWith(SESSION_ID);
  });

  it("states the reason without an action while the agent is not running", () => {
    renderFooter("not_running");

    expect(screen.getByTestId(REASON_ID).textContent).toContain("isn't running");
    expect(screen.queryByTestId(FIX_ID)).toBeNull();
  });
});
