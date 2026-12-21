import { describe, expect, it, vi, type Mock } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionSlice } from "@/lib/state/slices/session/session-slice";
import type { SessionSlice } from "@/lib/state/slices/session/types";
import type { TurnEventPayload } from "@/lib/types/backend";
import { registerTurnsHandlers } from "./turns";

const SESSION_ID = "session-1";
const TASK_ID = "task-1";
const TURN_STARTED = "session.turn.started";
const TURN_COMPLETED = "session.turn.completed";
const NOTIFICATION = "notification";
const TURN_STARTED_AT = "2026-07-23T10:00:00.000Z";
const TURN_COMPLETED_AT = "2026-07-23T10:01:00.000Z";
const RECEIPT_TURN_ID = "turn-receipt";
const FAILED_TURN_ID = "turn-failed";
const WORKSPACE_ID = "workspace-1";
const MOCK_SMART_MODEL_NAME = "Mock Smart";

type TurnTestState = SessionSlice & {
  quickChat: {
    isOpen: boolean;
    activeSessionId: string | null;
    sessions: Array<{ sessionId: string; workspaceId: string }>;
  };
  markQuickChatUnseenIdle: Mock;
  recordQuickChatSettled: (sessionId: string, updatedAt: string) => boolean;
};

function makeStore(
  quickChat: TurnTestState["quickChat"] = { isOpen: false, activeSessionId: null, sessions: [] },
) {
  const settledLedger: Record<string, string> = {};
  return create<TurnTestState>()(
    immer((set) => ({
      ...(createSessionSlice as unknown as (storeSet: typeof set) => SessionSlice)(set),
      quickChat,
      markQuickChatUnseenIdle: vi.fn(),
      recordQuickChatSettled: (sessionId: string, updatedAt: string) => {
        if (!updatedAt || settledLedger[sessionId] >= updatedAt) return false;
        settledLedger[sessionId] = updatedAt;
        return true;
      },
      availableCommands: { bySessionId: {} },
      prepareProgress: { bySessionId: {} },
    })),
  );
}

function turn(
  id: string,
  startedAt: string,
  completedAt?: string,
  evidence: Pick<TurnEventPayload, "metadata" | "had_output" | "configuration_result"> = {},
  eventSessionId = SESSION_ID,
): TurnEventPayload {
  return {
    id,
    session_id: eventSessionId,
    task_id: TASK_ID,
    started_at: startedAt,
    completed_at: completedAt,
    created_at: startedAt,
    updated_at: completedAt ?? startedAt,
    ...evidence,
  };
}

function addTurnUserPrompt(
  store: ReturnType<typeof makeStore>,
  turnId: string,
  sessionId = SESSION_ID,
  content = "Please continue.",
): void {
  store.getState().addMessage({
    id: `user-${turnId}`,
    session_id: sessionId,
    task_id: TASK_ID,
    turn_id: turnId,
    author_type: "user",
    content,
    type: "message",
    created_at: TURN_STARTED_AT,
  } as never);
}

function emptyTurnNoticeCount(
  store: ReturnType<typeof makeStore>,
  turnId: string,
  sessionId = SESSION_ID,
): number {
  return (
    store
      .getState()
      .messages.bySession[
        sessionId
      ]?.filter((message) => message.turn_id === turnId && message.metadata?.empty_turn === true)
      .length ?? 0
  );
}

function send(
  store: ReturnType<typeof makeStore>,
  action: typeof TURN_STARTED | typeof TURN_COMPLETED,
  payload: TurnEventPayload,
) {
  const handler = registerTurnsHandlers(store as never)[action]!;
  handler({ type: NOTIFICATION, action, payload } as never);
}

const IDLE_SESSION = { id: SESSION_ID, state: "IDLE", updated_at: TURN_COMPLETED_AT } as never;

function settleViaSetTaskSession(store: ReturnType<typeof makeStore>): void {
  store.getState().setTaskSession(IDLE_SESSION);
}

function settleViaSetTaskSessionsForTask(store: ReturnType<typeof makeStore>): void {
  store.getState().setTaskSessionsForTask(TASK_ID, [IDLE_SESSION], {});
}

function settleViaUpsertTaskSessionFromEvent(store: ReturnType<typeof makeStore>): void {
  store.getState().upsertTaskSessionFromEvent(TASK_ID, IDLE_SESSION);
}

// eslint-disable-next-line max-lines-per-function -- turn handler contract tests share the store fixture.
describe("session turn WebSocket handlers", () => {
  it("keeps a completed turn inactive when its delayed started event arrives", () => {
    const store = makeStore();
    const completed = TURN_COMPLETED_AT;

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, completed));
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeFalsy();
    expect(store.getState().turns.bySession[SESSION_ID]).toEqual([
      expect.objectContaining({ id: "turn-1", completed_at: completed }),
    ]);
  });

  it("does not resurrect the marker after source adoption retires a turn", () => {
    const store = makeStore();
    // An incomplete turn with an active marker, as a pre-adoption WS start
    // left it.
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-1");

    // Source adoption clears the marker and retires the turn (server-issued
    // boundary after the turn's start — the WS envelope timestamp).
    store.getState().reconcileWorkspaceSourcesAdopted([SESSION_ID], "2026-07-23T10:00:30.000Z");
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();

    // A delayed delivery of the SAME older start arrives after adoption.
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();
  });

  it("does not resurrect the marker after a settled-session clear retires a turn", () => {
    const store = makeStore();
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    // An IDLE session snapshot at/after the turn's start retires it.
    store.getState().setTaskSession({
      id: SESSION_ID,
      state: "IDLE",
      updated_at: TURN_COMPLETED_AT,
    } as never);
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();

    // The delayed start for the retired turn must not resurrect the marker.
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();
  });

  it("does not resurrect the marker after a hydration settled-clear retires a turn", () => {
    const store = makeStore();
    // An IDLE session with an orphaned incomplete turn, hydrated via the
    // REST reconciliation (which clears the marker by the settled rule).
    store.getState().setTaskSession({
      id: SESSION_ID,
      state: "IDLE",
      updated_at: TURN_COMPLETED_AT,
    } as never);
    store.getState().addTurn(turn("turn-1", TURN_STARTED_AT) as never);
    store.getState().reconcileActiveTurnAfterHydration(SESSION_ID, 0);
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();

    // A delayed start for the turn the hydration settled must not resurrect
    // the marker.
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();
  });

  it.each([
    ["setTaskSession", settleViaSetTaskSession],
    ["setTaskSessionsForTask", settleViaSetTaskSessionsForTask],
    ["upsertTaskSessionFromEvent", settleViaUpsertTaskSessionFromEvent],
  ] as const)(
    "retires an unmarked incomplete turn when %s settles the session",
    (_name, settle) => {
      const store = makeStore();
      // The start event was missed entirely: the incomplete row exists but no
      // active marker was ever set.
      store.getState().addTurn(turn("turn-1", TURN_STARTED_AT) as never);

      settle(store);

      // A delayed start for the pre-settlement turn must not resurrect it.
      send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

      expect(store.getState().turns.activeBySession[SESSION_ID]).toBeFalsy();
    },
  );

  it("still marks a genuinely new turn active after source adoption", () => {
    const store = makeStore();
    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));
    store.getState().reconcileWorkspaceSourcesAdopted([SESSION_ID]);

    // A new turn started after the (now-based) boundary is legitimate and
    // must be marked.
    const afterBoundary = new Date(Date.now() + 60_000).toISOString();
    send(store, TURN_STARTED, turn("turn-2", afterBoundary));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-2");
  });

  it("does not clear a newer active turn when an older turn completes", () => {
    const store = makeStore();

    send(store, TURN_STARTED, turn("turn-a", TURN_STARTED_AT));
    send(store, TURN_STARTED, turn("turn-b", TURN_COMPLETED_AT));
    send(store, TURN_COMPLETED, turn("turn-a", TURN_STARTED_AT, "2026-07-23T10:02:00.000Z"));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-b");
  });

  it("tracks a normal turn from start through completion", () => {
    const store = makeStore();
    const completed = TURN_COMPLETED_AT;

    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-1");

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, completed));
    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();
    expect(store.getState().turns.bySession[SESSION_ID][0].completed_at).toBe(completed);
  });

  it("does not recreate a dismissed receipt for a duplicate completion", () => {
    const store = makeStore();
    addTurnUserPrompt(store, RECEIPT_TURN_ID, SESSION_ID, "/model mock-smart");
    const completion = turn(RECEIPT_TURN_ID, TURN_STARTED_AT, TURN_COMPLETED_AT, {
      had_output: false,
      configuration_result: {
        status: "applied",
        config_id: "model",
        requested: MOCK_SMART_MODEL_NAME,
        effective: MOCK_SMART_MODEL_NAME,
        confirmed: true,
      },
    });

    send(store, TURN_COMPLETED, completion);
    expect(emptyTurnNoticeCount(store, RECEIPT_TURN_ID)).toBe(1);
    store.getState().removeMessage(SESSION_ID, `empty-turn-${RECEIPT_TURN_ID}`);
    send(store, TURN_COMPLETED, completion);

    expect(emptyTurnNoticeCount(store, RECEIPT_TURN_ID)).toBe(0);
  });

  it("emits a first receipt when history already contains the completed turn", () => {
    const store = makeStore();
    addTurnUserPrompt(store, RECEIPT_TURN_ID, SESSION_ID, "/model mock-smart");
    store.getState().addTurn({
      id: RECEIPT_TURN_ID,
      session_id: SESSION_ID,
      task_id: TASK_ID,
      started_at: TURN_STARTED_AT,
      completed_at: TURN_COMPLETED_AT,
      created_at: TURN_STARTED_AT,
      updated_at: TURN_COMPLETED_AT,
    } as never);

    send(
      store,
      TURN_COMPLETED,
      turn(RECEIPT_TURN_ID, TURN_STARTED_AT, TURN_COMPLETED_AT, {
        had_output: false,
        configuration_result: {
          status: "applied",
          config_id: "model",
          requested: MOCK_SMART_MODEL_NAME,
          effective: MOCK_SMART_MODEL_NAME,
          confirmed: true,
        },
      }),
    );

    const receipt = store
      .getState()
      .messages.bySession[
        SESSION_ID
      ]?.find((message) => message.id === `empty-turn-${RECEIPT_TURN_ID}`);
    expect(receipt?.metadata?.configuration_command_feedback).toBe(true);
  });

  it("upgrades a visible empty-turn notice when the receipt arrives later", () => {
    const store = makeStore();
    addTurnUserPrompt(store, RECEIPT_TURN_ID, SESSION_ID, "/model mock-smart");
    send(
      store,
      TURN_COMPLETED,
      turn(RECEIPT_TURN_ID, TURN_STARTED_AT, TURN_COMPLETED_AT, { had_output: false }),
    );
    expect(emptyTurnNoticeCount(store, RECEIPT_TURN_ID)).toBe(1);

    send(
      store,
      TURN_COMPLETED,
      turn(RECEIPT_TURN_ID, TURN_STARTED_AT, TURN_COMPLETED_AT, {
        had_output: false,
        configuration_result: {
          status: "applied",
          config_id: "model",
          requested: MOCK_SMART_MODEL_NAME,
          effective: MOCK_SMART_MODEL_NAME,
          confirmed: true,
        },
      }),
    );

    const receipt = store
      .getState()
      .messages.bySession[
        SESSION_ID
      ]?.find((message) => message.id === `empty-turn-${RECEIPT_TURN_ID}`);
    expect(emptyTurnNoticeCount(store, RECEIPT_TURN_ID)).toBe(1);
    expect(receipt?.metadata?.configuration_command_feedback).toBe(true);
    expect(receipt?.content).toContain(`The agent applied ${MOCK_SMART_MODEL_NAME}.`);
  });

  it.each([
    ["synthetic lifecycle history", { lifecycle_only: true }],
    ["recoverable failure outcome", { error_terminated: true }],
  ])("does not add empty-turn feedback for %s", (_name, metadata) => {
    const store = makeStore();
    addTurnUserPrompt(store, "turn-1");

    send(
      store,
      TURN_COMPLETED,
      turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT, { metadata, had_output: false }),
    );

    expect(emptyTurnNoticeCount(store, "turn-1")).toBe(0);
  });

  it.each(["failure before completion", "completion before failure"])(
    "keeps a correlated failed turn's completion quiet when %s",
    (order) => {
      const store = makeStore();
      addTurnUserPrompt(store, FAILED_TURN_ID);
      const failureMessage = {
        id: "startup-failure",
        session_id: SESSION_ID,
        task_id: TASK_ID,
        turn_id: FAILED_TURN_ID,
        author_type: "agent",
        content: "The agent could not start.",
        type: "status",
        metadata: { recovery_actions: true, error_stamp: "startup-attempt" },
        created_at: TURN_COMPLETED_AT,
      } as never;
      if (order === "failure before completion") store.getState().addMessage(failureMessage);

      send(
        store,
        TURN_COMPLETED,
        turn(FAILED_TURN_ID, TURN_STARTED_AT, TURN_COMPLETED_AT, {
          metadata: { error_terminated: true },
          had_output: false,
        }),
      );
      if (order === "completion before failure") store.getState().addMessage(failureMessage);

      expect(emptyTurnNoticeCount(store, FAILED_TURN_ID)).toBe(0);
    },
  );

  it("still announces a real empty turn after a different startup failure in the same session", () => {
    const store = makeStore();
    store.getState().addMessage({
      id: "old-startup-failure",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      turn_id: "turn-old",
      author_type: "agent",
      content: "The saved model was unavailable.",
      type: "status",
      metadata: { recovery_actions: true, error_stamp: "older-attempt" },
      created_at: TURN_STARTED_AT,
    } as never);
    addTurnUserPrompt(store, "turn-new");

    send(
      store,
      TURN_COMPLETED,
      turn("turn-new", TURN_COMPLETED_AT, "2026-07-23T10:02:00.000Z", { had_output: false }),
    );

    expect(emptyTurnNoticeCount(store, "turn-new")).toBe(1);
  });

  it("suppresses empty-turn feedback for the completed event's passthrough session only", () => {
    const store = makeStore();
    const passthroughSessionId = "session-passthrough";
    store.getState().setTaskSession({
      id: passthroughSessionId,
      task_id: TASK_ID,
      is_passthrough: true,
    } as never);
    store.getState().setTaskSession({
      id: SESSION_ID,
      task_id: TASK_ID,
      is_passthrough: false,
      agent_profile_snapshot: { cli_passthrough: true },
    } as never);
    addTurnUserPrompt(store, "turn-passthrough", passthroughSessionId);
    addTurnUserPrompt(store, "turn-structured");

    send(
      store,
      TURN_COMPLETED,
      turn(
        "turn-passthrough",
        TURN_STARTED_AT,
        TURN_COMPLETED_AT,
        { had_output: false },
        passthroughSessionId,
      ),
    );
    send(
      store,
      TURN_COMPLETED,
      turn("turn-structured", TURN_STARTED_AT, TURN_COMPLETED_AT, { had_output: false }),
    );

    expect(emptyTurnNoticeCount(store, "turn-passthrough", passthroughSessionId)).toBe(0);
    expect(emptyTurnNoticeCount(store, "turn-structured")).toBe(1);
  });

  it("preserves cancelled tool-call status when the containing turn completes", () => {
    const store = makeStore();
    store.getState().addMessage({
      id: "msg-1",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      type: "tool_call",
      metadata: { status: "cancelled", tool_call_id: "tc-1" },
    } as never);

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));

    expect(store.getState().messages.bySession[SESSION_ID][0].metadata).toEqual(
      expect.objectContaining({ status: "cancelled" }),
    );
  });

  it("keeps active detached background-work cards open when their origin turn completes", () => {
    const store = makeStore();
    const addCard = (id: string, callId: string, backgroundWork: Record<string, unknown>) =>
      store.getState().addMessage({
        id,
        session_id: SESSION_ID,
        task_id: TASK_ID,
        type: "tool_call",
        metadata: {
          status: "running",
          tool_call_id: callId,
          normalized: { kind: "subagent_task", background_work: backgroundWork },
        },
      } as never);
    addCard("child-running", "tc-child", { kind: "subagent", detached: true });
    addCard("child-ended", "tc-ended", {
      kind: "subagent",
      detached: true,
      ended: true,
    });
    store.getState().addMessage({
      id: "foreground-running",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      type: "tool_call",
      metadata: { status: "running", tool_call_id: "tc-foreground" },
    } as never);
    const addChildTool = (id: string, callId: string, parentCallId: string) =>
      store.getState().addMessage({
        id,
        session_id: SESSION_ID,
        task_id: TASK_ID,
        type: "tool_call",
        metadata: {
          status: "running",
          tool_call_id: callId,
          parent_tool_call_id: parentCallId,
        },
      } as never);
    addChildTool("child-running-tool", "tc-child-tool", "tc-child");
    addChildTool("child-ended-tool", "tc-ended-tool", "tc-ended");
    addChildTool("child-foreground-tool", "tc-foreground-tool", "tc-foreground");
    store.getState().addMessage({
      id: "retired-child",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      type: "tool_call",
      metadata: {
        status: "unknown",
        tool_call_id: "tc-retired",
        normalized: { background_work: { detached: true, ended: false } },
      },
    } as never);
    addChildTool("retired-child-tool", "tc-retired-tool", "tc-retired");

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));

    const messages = store.getState().messages.bySession[SESSION_ID];
    const statusById = Object.fromEntries(
      messages.map((message) => [message.id, message.metadata?.status]),
    );
    expect(statusById).toEqual({
      "child-running": "running",
      "child-running-tool": "running",
      "child-ended": "complete",
      "child-ended-tool": "complete",
      "foreground-running": "complete",
      "child-foreground-tool": "complete",
      "retired-child": "unknown",
      "retired-child-tool": "complete",
    });
  });

  it("flushes batched message updates before completing a turn", () => {
    const store = makeStore();
    const flush = vi.fn();
    const handler = registerTurnsHandlers(store as never, { flush })[TURN_COMPLETED]!;

    handler({
      id: "complete-1",
      type: NOTIFICATION,
      action: TURN_COMPLETED,
      payload: turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT),
    } as never);

    expect(flush).toHaveBeenCalledTimes(1);
  });

  it("marks a closed quick chat once and suppresses all dialog-open completions", () => {
    const quickChat = {
      isOpen: false,
      activeSessionId: null,
      sessions: [{ sessionId: SESSION_ID, workspaceId: WORKSPACE_ID }],
    };
    const store = makeStore(quickChat);

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));
    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));

    expect(store.getState().markQuickChatUnseenIdle).toHaveBeenCalledTimes(1);
    expect(store.getState().markQuickChatUnseenIdle).toHaveBeenCalledWith(SESSION_ID, WORKSPACE_ID);

    store.setState({
      quickChat: {
        ...quickChat,
        isOpen: true,
        activeSessionId: "other-session",
        sessions: [
          ...quickChat.sessions,
          { sessionId: "other-session", workspaceId: WORKSPACE_ID },
        ],
      },
    });
    send(store, TURN_COMPLETED, turn("turn-2", TURN_STARTED_AT, TURN_COMPLETED_AT));

    expect(store.getState().markQuickChatUnseenIdle).toHaveBeenCalledTimes(1);
  });

  it("does not re-mark an older replay after the settled ledger recorded the completion", () => {
    const store = makeStore({
      isOpen: false,
      activeSessionId: null,
      sessions: [{ sessionId: SESSION_ID, workspaceId: WORKSPACE_ID }],
    });

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));
    // A delayed replay of an older completion arrives with a fresh turn id.
    send(store, TURN_COMPLETED, turn("turn-2", TURN_STARTED_AT, TURN_COMPLETED_AT));

    expect(store.getState().markQuickChatUnseenIdle).toHaveBeenCalledTimes(1);
  });

  it("suppresses a completion in another workspace while the dialog is open", () => {
    const store = makeStore({
      isOpen: true,
      activeSessionId: "session-a",
      sessions: [
        { sessionId: "session-a", workspaceId: "workspace-a" },
        { sessionId: SESSION_ID, workspaceId: "workspace-b" },
      ],
    });

    send(store, TURN_COMPLETED, turn("turn-1", TURN_STARTED_AT, TURN_COMPLETED_AT));

    expect(store.getState().markQuickChatUnseenIdle).not.toHaveBeenCalled();
  });
});

describe("settled boundary WS guard", () => {
  it("does not mark a malformed started_at even without a boundary", () => {
    const store = makeStore();

    send(store, TURN_STARTED, turn("turn-1", "not-a-timestamp"));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeFalsy();
  });

  it("does not mark a malformed started_at with a boundary", () => {
    const store = makeStore();
    store.getState().setTaskSession({
      id: SESSION_ID,
      state: "IDLE",
      updated_at: TURN_COMPLETED_AT,
    } as never);

    send(store, TURN_STARTED, turn("turn-1", "not-a-timestamp"));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeFalsy();
  });

  it("rejects a delayed start for a turn unknown at the boundary", () => {
    const store = makeStore();
    // The boundary (IDLE settle) happens BEFORE any turn is known to this
    // client; the delayed old start arrives afterwards.
    store.getState().setTaskSession({
      id: SESSION_ID,
      state: "IDLE",
      updated_at: TURN_COMPLETED_AT,
    } as never);

    send(store, TURN_STARTED, turn("turn-1", TURN_STARTED_AT));

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeFalsy();
  });
});
