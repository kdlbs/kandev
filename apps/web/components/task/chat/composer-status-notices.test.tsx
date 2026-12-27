import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RecoverySummary } from "@/lib/types/http";
import { StateProvider } from "@/components/state-provider";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import type { ChatPanelState } from "./use-chat-panel-state";
import { ComposerStatusNotices } from "./composer-status-notices";

const dockview = vi.hoisted(() => ({ addEnvironmentPanel: vi.fn() }));
const ws = vi.hoisted(() => ({ request: vi.fn(), retry: vi.fn(async () => {}), toast: vi.fn() }));

vi.mock("@/components/toast-provider", () => ({
  useOptionalToast: () => ({ toast: ws.toast }),
  useToast: () => ({ toast: ws.toast, updateToast: vi.fn(), dismissToast: vi.fn() }),
}));

vi.mock("@/lib/ws/connection", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  getWebSocketClient: () => ({ request: ws.request }),
}));
vi.mock("@/lib/state/task-environment-freshness", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  retryTaskEnvironmentFreshness: ws.retry,
}));

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: { addEnvironmentPanel: () => void }) => unknown) =>
    selector({ addEnvironmentPanel: dockview.addEnvironmentPanel }),
}));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false }),
}));
vi.mock("@/components/task/plan-comment-migration-notice", () => ({
  PlanCommentMigrationNotice: () => null,
}));
vi.mock("./composer-agent-start-hint", () => ({ ComposerAgentStartHint: () => null }));
vi.mock("./dynamic-route-recovery", () => ({ DynamicRouteRecovery: () => null }));
vi.mock("./session-delivery-storage-notice", () => ({
  SessionDeliveryStorageNotice: () => null,
}));

const SESSION_ID = "session-1";

const WARNING_ID = "env-chat-warning";
const RELOAD_ID = "env-chat-warning-reload";

afterEach(cleanup);

type NoticeOptions = {
  reload?: { available: boolean; reason?: string };
  revision?: string;
  kept?: boolean;
  session?: Record<string, unknown>;
};

const WHY = "Environment settings changed after this agent started. It still uses the old values.";

function renderNotice({ reload, revision, kept, session }: NoticeOptions = {}) {
  const panelState = {
    resolvedSessionId: SESSION_ID,
    session: { id: SESSION_ID, task_id: "task-1", ...session },
    planCommentMigration: {},
  } as unknown as ChatPanelState;
  render(
    <StateProvider
      initialState={
        {
          tasks: { activeSessionId: SESSION_ID, activeTaskId: "task-1" },
          taskSessions: {
            items: {
              [SESSION_ID]: {
                id: SESSION_ID,
                task_id: "task-1",
                state: "WAITING_FOR_INPUT",
                task_environment_id: "environment-1",
                agent_execution_id: "execution-1",
              },
            },
          },
          environmentFreshnessBySession: {
            [SESSION_ID]: {
              status: "ready",
              environment: true,
              recorded: true,
              keys: [{ key: "PRIVATE_KEY", change: "changed" }],
              identity: "environment-1:execution-1",
              lastKnownPending: false,
              ...(reload ? { reload } : {}),
              ...(revision ? { revision } : {}),
              ...(kept ? { kept } : {}),
            },
          },
        } as never
      }
    >
      <ComposerStatusNotices
        panelState={panelState}
        showAgentStartHint={false}
        executorUnavailable={false}
        isRestarting={false}
      />
    </StateProvider>,
  );
}

describe("ComposerStatusNotices environment freshness", () => {
  it("shows a generic warning and opens Environment without exposing key names", () => {
    renderNotice();

    expect(screen.getByTestId(WARNING_ID)).toBeTruthy();
    expect(screen.queryByText("PRIVATE_KEY")).toBeNull();
    fireEvent.click(screen.getByTestId("env-chat-warning-open"));
    expect(dockview.addEnvironmentPanel).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["cannot_restore", "can't keep its conversation through a reload", "reset"],
    ["mcp_applied", "MCP changes were applied live", "restart"],
  ])("states why %s sessions cannot reload and offers the fix", (reason, copy, fix) => {
    renderNotice({ reload: { available: false, reason } });

    const reasonRow = screen.getByTestId("env-chat-warning-reason");
    expect(reasonRow.getAttribute("data-reason")).toBe(reason);
    expect(reasonRow.textContent).toContain(copy);
    expect(screen.getByTestId(WARNING_ID).textContent).toContain(WHY);
    expect(screen.getByTestId(WARNING_ID).textContent).not.toContain(
      "The agent needs a fresh environment",
    );
    expect(screen.getByTestId("env-chat-warning-fix").getAttribute("data-fix")).toBe(fix);
    expect(screen.queryByTestId(RELOAD_ID)).toBeNull();
  });

  it("reloads in place, and an accepted response alone does not clear the warning", async () => {
    let answer: (value: unknown) => void = () => {};
    ws.request.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
    renderNotice({ reload: { available: true } });

    expect(screen.getByTestId(WARNING_ID).textContent).toContain(WHY);
    expect(screen.getByTestId(WARNING_ID).textContent).toContain(
      "Reload restarts the agent and keeps the conversation.",
    );
    fireEvent.click(screen.getByTestId(RELOAD_ID));
    const button = screen.getByTestId(RELOAD_ID) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(ws.request).toHaveBeenCalledWith(
      "session.reload_environment",
      { session_id: SESSION_ID, agent_execution_id: "execution-1" },
      expect.any(Number),
    );

    await act(async () => answer({ session_id: SESSION_ID, state: "succeeded" }));
    expect(ws.retry).toHaveBeenCalledWith(expect.anything(), SESSION_ID);
    expect(ws.toast).toHaveBeenCalledWith({
      description: expect.stringContaining("Open terminals keep their old values"),
    });
    expect(screen.getByTestId(WARNING_ID)).toBeTruthy();
  });

  it("shows a refused reload and keeps retry available", async () => {
    ws.request.mockRejectedValueOnce(
      new WebSocketRequestError("refused", "CONFLICT", { code: "busy" }),
    );
    renderNotice({ reload: { available: true } });

    await act(async () => fireEvent.click(screen.getByTestId(RELOAD_ID)));
    expect(screen.getByTestId("env-reload-failure").getAttribute("data-code")).toBe("busy");
    expect((screen.getByTestId(RELOAD_ID) as HTMLButtonElement).disabled).toBe(false);
  });

  it("treats a lost response as a failure and rechecks freshness", async () => {
    ws.retry.mockClear();
    ws.request.mockRejectedValueOnce(new Error("socket closed"));
    renderNotice({ reload: { available: true } });

    await act(async () => fireEvent.click(screen.getByTestId(RELOAD_ID)));
    expect(screen.getByTestId("env-reload-failure").getAttribute("data-code")).toBe(
      "reload_failed",
    );
    expect(ws.retry).toHaveBeenCalledWith(expect.anything(), SESSION_ID);
    expect(screen.getByTestId(WARNING_ID)).toBeTruthy();
  });
});

describe("ComposerStatusNotices keep old values", () => {
  it("keeps the old values for the current revision and hides the warning", async () => {
    ws.retry.mockClear();
    ws.request.mockResolvedValueOnce({ kept: true });
    renderNotice({ reload: { available: true }, revision: "rev-1" });

    await act(async () => fireEvent.click(screen.getByTestId("env-chat-warning-keep")));

    expect(ws.request).toHaveBeenCalledWith("task.environment.keep", {
      session_id: SESSION_ID,
      revision: "rev-1",
      keep: true,
    });
    expect(screen.queryByTestId(WARNING_ID)).toBeNull();
    expect(ws.retry).toHaveBeenCalledWith(expect.anything(), SESSION_ID);
  });

  it("shows nothing once kept, and offers no keep without a revision", () => {
    renderNotice({ reload: { available: true }, revision: "rev-1", kept: true });
    expect(screen.queryByTestId(WARNING_ID)).toBeNull();
    cleanup();

    renderNotice({ reload: { available: true } });
    expect(screen.getByTestId(WARNING_ID)).toBeTruthy();
    expect(screen.queryByTestId("env-chat-warning-keep")).toBeNull();
  });
});

describe("ComposerStatusNotices active recovery", () => {
  it("renders one composer recovery notice for the selected session", () => {
    const summary: RecoverySummary = {
      task_id: "task-1",
      session_id: SESSION_ID,
      generation: 1,
      revision: 1,
      workspace_lifetime: "resource",
      output_recovery: "journaled",
      offline_cancellation: "supported",
      connection: "reconnecting",
      history_integrity: "unverified",
      turn_disposition: "unknown",
      safe_action: "none",
      stage: "waking",
      recheck_allowed: true,
    };
    renderNotice({ session: { state: "WAITING_FOR_INPUT", recovery_summary: summary } });
    expect(screen.getAllByTestId("remote-continuity-summary")).toHaveLength(1);
    expect(screen.getByTestId("remote-continuity-summary").getAttribute("data-send-blocked")).toBe(
      "true",
    );
  });
});

describe("ComposerStatusNotices provider wait", () => {
  it("shows why messages wait", () => {
    renderNotice({
      state: "WAITING_FOR_INPUT",
      metadata: {
        fixed_profile_resource_wait: {
          incarnation_id: "one",
          scope: "credential",
          code: "quota_limited",
          reset_at: "2999-01-01T00:00:00Z",
        },
      },
    });

    expect(screen.getByTestId("provider-wait-notice").getAttribute("data-kind")).toBe("quota");
  });
});
