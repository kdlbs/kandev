/* eslint-disable max-lines -- session slice coverage shares one store harness. */

import { describe, it, expect } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionSlice } from "./session-slice";
import { createSessionRuntimeSlice } from "../session-runtime/session-runtime-slice";
import type { QueuedMessage, SessionSlice } from "./types";
import type { SessionRuntimeSlice } from "../session-runtime/types";
import {
  agentProfileId as toAgentProfileId,
  repositoryId as toRepositoryId,
  sessionId as toSessionId,
  taskId as toTaskId,
  type RecoverySummary,
  type TaskSession,
} from "@/lib/types/http";

type CombinedSlice = SessionSlice & SessionRuntimeSlice;

function makeStore() {
  return create<CombinedSlice>()(
    immer((set) => ({
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      ...(createSessionSlice as any)(set),
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      ...(createSessionRuntimeSlice as any)(set),
    })),
  );
}

const TASK_ID = toTaskId("task-1");
const SESSION_ID = toSessionId("session-1");
const TS = "2026-04-20T00:00:00Z";
const TASK_ROOT = "/task-root";
const NATIVE_WORKSPACE = `${TASK_ROOT}/master`;
const PRIMARY_WORKSPACE = `${TASK_ROOT}/kandev`;
const LATER_TS = "2026-04-20T00:01:00Z";
const INCARNATION_ID = "incarnation-1";
const FIRST_AGENT_EXECUTION_ID = "execution-1";
const SECOND_AGENT_EXECUTION_ID = "execution-2";

type SessionOverrides = Partial<Omit<TaskSession, "id" | "agent_profile_id" | "repository_id">> & {
  id?: string;
  agent_profile_id?: string;
  repository_id?: string;
};

function makeSession(overrides: SessionOverrides = {}): TaskSession {
  const { id, agent_profile_id, repository_id, ...rest } = overrides;
  return {
    id: id ? toSessionId(id) : SESSION_ID,
    task_id: TASK_ID,
    state: "RUNNING",
    started_at: TS,
    updated_at: TS,
    ...(agent_profile_id !== undefined
      ? { agent_profile_id: toAgentProfileId(agent_profile_id) }
      : {}),
    ...(repository_id !== undefined ? { repository_id: toRepositoryId(repository_id) } : {}),
    ...rest,
  };
}

describe("upsertTaskSessionFromEvent", () => {
  it("does not flip loadedByTaskId so API hydration can still run", () => {
    const store = makeStore();

    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession());

    expect(store.getState().taskSessionsByTask.loadedByTaskId[TASK_ID]).toBeFalsy();
  });

  it("merges fields on a second call rather than replacing the row", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ agent_profile_id: "profile-1", repository_id: "repo-1" }),
      );
    // Second event omits fields that were set by the first
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "COMPLETED" }));

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.state).toBe("COMPLETED");
    expect(session.agent_profile_id).toBe("profile-1");
    expect(session.repository_id).toBe("repo-1");
  });

  it("preserves backend cancellation state across unrelated partial events", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ cancellation_pending: true }));
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "RUNNING" }));

    expect(store.getState().taskSessions.items[SESSION_ID].cancellation_pending).toBe(true);
  });

  it("seeds environmentIdBySessionId when task_environment_id is present", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ task_environment_id: "env-1" }));

    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBe("env-1");
  });

  it("preserves the live workspace root when a later partial refresh omits it", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ workspace_path: TASK_ROOT, worktree_path: PRIMARY_WORKSPACE }),
      );
    store.getState().setTaskSessionsForTask(TASK_ID, [makeSession()], {});

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.workspace_path).toBe(TASK_ROOT);
    expect(session.worktree_path).toBe(PRIMARY_WORKSPACE);
  });
});

describe("workflow replacement metadata", () => {
  it("retains workflow replacement metadata", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ metadata: { workflow_replacement: true } }),
      );
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "STARTING" }));
    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ metadata: { plan_mode: true } }));

    let session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.metadata?.workflow_replacement).toBe(true);
    expect(session.metadata?.plan_mode).toBe(true);

    store.getState().removeTaskSession(TASK_ID, SESSION_ID);
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "STARTING" }));
    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ metadata: { workflow_replacement: true } })],
        {},
      );
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "RUNNING" }));

    session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.metadata?.workflow_replacement).toBe(true);
  });
});

describe("upsertTaskSessionFromEvent native workspace", () => {
  it("preserves the native workspace across a partial refresh that omits it", () => {
    const store = makeStore();

    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        workspace_path: TASK_ROOT,
        worktree_path: NATIVE_WORKSPACE,
        agent_workspace_path: NATIVE_WORKSPACE,
      }),
    );
    store.getState().setTaskSessionsForTask(TASK_ID, [makeSession()], {});

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.workspace_path).toBe(TASK_ROOT);
    expect(session.agent_workspace_path).toBe(NATIVE_WORKSPACE);
  });

  it("clears the native workspace only on an authoritative null", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ agent_workspace_path: NATIVE_WORKSPACE }));
    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ agent_workspace_path: null }));

    expect(store.getState().taskSessions.items[SESSION_ID].agent_workspace_path).toBeNull();
  });

  it("records a native workspace carried by a session event", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ agent_workspace_path: NATIVE_WORKSPACE }));

    expect(store.getState().taskSessions.items[SESSION_ID].agent_workspace_path).toBe(
      NATIVE_WORKSPACE,
    );
  });
});

describe("upsertTaskSessionFromEvent environment registry", () => {
  it("does not seed environmentIdBySessionId when task_environment_id is absent", () => {
    const store = makeStore();

    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession());

    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBeUndefined();
  });

  it("appends to itemsByTaskId when the list already exists", () => {
    const store = makeStore();
    const other = makeSession({ id: "session-other" });

    store.getState().upsertTaskSessionFromEvent(TASK_ID, other);
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession());

    const list = store.getState().taskSessionsByTask.itemsByTaskId[TASK_ID];
    expect(list.map((s) => s.id)).toEqual(["session-other", SESSION_ID]);
  });

  it("invalidates a loaded list when an event introduces a partial session", () => {
    const store = makeStore();
    const existing = makeSession({ id: "session-existing", repository_id: "repo-1" });
    store.getState().setTaskSessionsForTask(TASK_ID, [existing], {});

    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession());

    expect(store.getState().taskSessionsByTask.loadedByTaskId[TASK_ID]).toBe(false);
    expect(store.getState().taskSessionsByTask.itemsByTaskId[TASK_ID].map((s) => s.id)).toEqual([
      "session-existing",
      SESSION_ID,
    ]);
  });

  it("keeps a loaded list authoritative when an event updates a known session", () => {
    const store = makeStore();
    store
      .getState()
      .setTaskSessionsForTask(TASK_ID, [makeSession({ repository_id: "repo-1" })], {});

    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "COMPLETED" }));

    expect(store.getState().taskSessionsByTask.loadedByTaskId[TASK_ID]).toBe(true);
    expect(store.getState().taskSessions.items[SESSION_ID].repository_id).toBe("repo-1");
  });
});

describe("agentctl readiness from session snapshots", () => {
  it("promotes a hydrated live session when its ready event was missed", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "starting",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
    });

    store
      .getState()
      .setTaskSessionsForTask(TASK_ID, [makeSession({ state: "WAITING_FOR_INPUT" })], {});

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
      updatedAt: TS,
    });
  });

  it("promotes a single hydrated live session when its ready event was missed", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, { status: "starting" });

    store.getState().setTaskSession(makeSession({ state: "RUNNING" }));

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "ready",
      updatedAt: TS,
    });
  });

  it("does not promote a parked session to agentctl ready", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, { status: "starting" });

    store.getState().setTaskSession(makeSession({ state: "IDLE" }));

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "starting",
    });
  });

  it("does not let a late starting event downgrade a live session", () => {
    const store = makeStore();
    store.getState().setTaskSession(
      makeSession({
        state: "WAITING_FOR_INPUT",
        agent_execution_id: SECOND_AGENT_EXECUTION_ID,
      }),
    );

    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      startingExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });
  });

  it("keeps a new execution starting while the previous execution's session state is live", () => {
    const store = makeStore();
    store
      .getState()
      .setTaskSession(
        makeSession({ state: "WAITING_FOR_INPUT", agent_execution_id: FIRST_AGENT_EXECUTION_ID }),
      );

    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });
  });

  it("promotes a live partial session event after its starting lifecycle event", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "starting",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
    });

    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        state: "WAITING_FOR_INPUT",
        agent_execution_id: FIRST_AGENT_EXECUTION_ID,
      }),
    );

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
      updatedAt: TS,
    });
  });
});

describe("stale agentctl readiness snapshots", () => {
  it("does not promote a restarted execution from an older live session snapshot", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });

    store.getState().setTaskSession(makeSession({ state: "WAITING_FOR_INPUT", updated_at: TS }));

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "starting",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });
  });
});

describe("agentctl execution identity from session rows", () => {
  const READY_EARLIER = { status: "ready" as const, updatedAt: TS };

  it("adopts the execution of a newer authoritative snapshot", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      ...READY_EARLIER,
      agentExecutionId: FIRST_AGENT_EXECUTION_ID,
    });

    store.getState().setTaskSessionsForTask(
      TASK_ID,
      [
        makeSession({
          state: "WAITING_FOR_INPUT",
          agent_execution_id: SECOND_AGENT_EXECUTION_ID,
          updated_at: LATER_TS,
        }),
      ],
      {},
    );

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]).toEqual({
      status: "ready",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });
  });

  it("keeps the observed execution when an older snapshot names another one", () => {
    const store = makeStore();
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "ready",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: LATER_TS,
    });

    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ state: "WAITING_FOR_INPUT", agent_execution_id: FIRST_AGENT_EXECUTION_ID })],
        {},
      );

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]?.agentExecutionId).toBe(
      SECOND_AGENT_EXECUTION_ID,
    );
  });

  it("does not let a partial state event attest the stored execution", () => {
    const store = makeStore();
    store
      .getState()
      .setTaskSession(
        makeSession({ state: "WAITING_FOR_INPUT", agent_execution_id: FIRST_AGENT_EXECUTION_ID }),
      );
    store.getState().setSessionAgentctlStatus(SESSION_ID, {
      status: "ready",
      agentExecutionId: SECOND_AGENT_EXECUTION_ID,
      updatedAt: TS,
    });

    const { agent_execution_id: _omitted, ...partial } = makeSession({
      state: "WAITING_FOR_INPUT",
      updated_at: LATER_TS,
    });
    store.getState().upsertTaskSessionFromEvent(TASK_ID, partial);

    expect(store.getState().sessionAgentctl.itemsBySessionId[SESSION_ID]?.agentExecutionId).toBe(
      SECOND_AGENT_EXECUTION_ID,
    );
  });
});

describe("resume projection ownership", () => {
  it("revokes an optimistic resume projection when an authoritative event arrives", () => {
    const store = makeStore();
    store.getState().setTaskSession(
      makeSession({
        state: "IDLE",
        queue_incarnation_id: INCARNATION_ID,
      }),
    );

    const projectedSession = Object.assign(
      makeSession({
        state: "STARTING",
        queue_incarnation_id: INCARNATION_ID,
      }),
      { resume_projection_id: "projection-1" },
    );
    store.getState().setTaskSession(projectedSession);
    expect(
      (
        store.getState().taskSessions.items[SESSION_ID] as TaskSession & {
          resume_projection_id?: string;
        }
      ).resume_projection_id,
    ).toBe("projection-1");

    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        state: "STARTING",
        queue_incarnation_id: INCARNATION_ID,
        updated_at: LATER_TS,
      }),
    );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.state).toBe("STARTING");
    expect(session.updated_at).toBe(LATER_TS);
    expect(
      (session as TaskSession & { resume_projection_id?: string }).resume_projection_id,
    ).toBeUndefined();
  });
});

describe("cancellation revision ordering", () => {
  it("rejects a stale REST cancellation snapshot after a newer live event", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ cancellation_pending: true, cancellation_revision: 1 }),
      );
    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ cancellation_pending: false, cancellation_revision: 2 }),
      );

    // A delayed REST response captured during the older pending generation must
    // not restore true after the newer live false event has settled.
    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ cancellation_pending: true, cancellation_revision: 1 })],
        {},
      );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.cancellation_pending).toBe(false);
    expect(session.cancellation_revision).toBe(2);
  });
});

describe("parked-on-background-work revision ordering", () => {
  it("rejects a stale snapshot with a lower revision in the same epoch", () => {
    const store = makeStore();

    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        parked_on_background_work: true,
        parked_on_process: true,
        revision: 2,
        parked_epoch: 100,
      }),
    );
    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ parked_on_background_work: false, revision: 1, parked_epoch: 100 })],
        {},
      );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.parked_on_background_work).toBe(true);
    expect(session.parked_on_process).toBe(true);
    expect(session.revision).toBe(2);
  });

  it("rejects a snapshot from an older process epoch even with a higher revision", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ parked_on_background_work: true, revision: 1, parked_epoch: 200 }),
      );
    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ parked_on_background_work: false, revision: 99, parked_epoch: 100 })],
        {},
      );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.parked_on_background_work).toBe(true);
    expect(session.parked_epoch).toBe(200);
  });

  it("accepts a newer epoch even with a lower revision", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ parked_on_background_work: true, revision: 50, parked_epoch: 100 }),
      );
    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ parked_on_background_work: false, revision: 1, parked_epoch: 200 }),
      );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.parked_on_background_work).toBe(false);
    expect(session.revision).toBe(1);
    expect(session.parked_epoch).toBe(200);
  });

  it("preserves the parked projection across an update that omits it entirely", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ parked_on_background_work: true, revision: 1, parked_epoch: 100 }),
      );
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "RUNNING" }));

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.parked_on_background_work).toBe(true);
    expect(session.revision).toBe(1);
    expect(session.parked_epoch).toBe(100);
  });
});

describe("setTaskSessionsForTask preserves WS-seeded fields", () => {
  it("merges incoming sessions with existing rows so task_environment_id is not clobbered", () => {
    const store = makeStore();

    // WS event arrives first and seeds task_environment_id + agent_profile_id
    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ task_environment_id: "env-1", agent_profile_id: "profile-1" }),
      );

    // API hydration arrives next without task_environment_id (race window)
    store
      .getState()
      .setTaskSessionsForTask(TASK_ID, [makeSession({ repository_id: "repo-1" })], {});

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.task_environment_id).toBe("env-1");
    expect(session.agent_profile_id).toBe("profile-1");
    expect(session.repository_id).toBe("repo-1");
    expect(store.getState().environmentIdBySessionId[SESSION_ID]).toBe("env-1");
  });

  it("flips loadedByTaskId to true (unlike upsertTaskSessionFromEvent)", () => {
    const store = makeStore();

    store.getState().setTaskSessionsForTask(TASK_ID, [makeSession()], {});

    expect(store.getState().taskSessionsByTask.loadedByTaskId[TASK_ID]).toBe(true);
  });
});

describe("setTaskSessionsForTask reconciles active turns", () => {
  it("clears an orphaned active turn when an authoritative refresh reports WAITING_FOR_INPUT", () => {
    const store = makeStore();
    store.setState((draft) => {
      draft.turns.activeBySession[SESSION_ID] = "turn-from-missed-history";
    });

    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ state: "WAITING_FOR_INPUT", updated_at: LATER_TS })],
        {},
      );

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBeNull();
  });

  it("keeps a newer active turn when an older WAITING_FOR_INPUT state arrives", () => {
    const store = makeStore();
    const turnStartedAt = "2026-04-20T00:02:00Z";
    store.getState().addTurn({
      id: "turn-new",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      started_at: turnStartedAt,
      created_at: turnStartedAt,
      updated_at: turnStartedAt,
    });
    store.getState().setActiveTurn(SESSION_ID, "turn-new");

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ state: "WAITING_FOR_INPUT", updated_at: LATER_TS }),
      );

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-new");
  });

  it("keeps an active turn while the refreshed session remains RUNNING", () => {
    const store = makeStore();
    const turnStartedAt = "2026-04-20T00:02:00Z";
    store.getState().addTurn({
      id: "turn-running",
      session_id: SESSION_ID,
      task_id: TASK_ID,
      started_at: turnStartedAt,
      created_at: turnStartedAt,
      updated_at: turnStartedAt,
    });
    store.getState().setActiveTurn(SESSION_ID, "turn-running");

    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ state: "RUNNING", updated_at: "2026-04-20T00:03:00Z" })],
        {},
      );

    expect(store.getState().turns.activeBySession[SESSION_ID]).toBe("turn-running");
  });

  it("clears only the active-turn markers authoritatively retired by source adoption", () => {
    const store = makeStore();
    const adoptedSession = SESSION_ID;
    const stillActiveSession = toSessionId("session-still-active");
    const startedAt = "2026-04-20T00:02:00Z";
    store.getState().addTurn({
      id: "turn-adopted",
      session_id: adoptedSession,
      task_id: TASK_ID,
      started_at: startedAt,
      created_at: startedAt,
      updated_at: startedAt,
    });
    store.getState().addTurn({
      id: "turn-still-active",
      session_id: stillActiveSession,
      task_id: TASK_ID,
      started_at: startedAt,
      created_at: startedAt,
      updated_at: startedAt,
    });
    store.getState().setActiveTurn(adoptedSession, "turn-adopted");
    store.getState().setActiveTurn(stillActiveSession, "turn-still-active");

    store.getState().reconcileWorkspaceSourcesAdopted([adoptedSession]);

    expect(store.getState().turns.activeBySession[adoptedSession]).toBeNull();
    expect(store.getState().turns.activeBySession[stillActiveSession]).toBe("turn-still-active");
  });
});

describe("session foreground activity reconciliation", () => {
  // @covers AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.9
  it("clears stale activity when an authoritative settled snapshot omits the field", () => {
    const store = makeStore();

    store
      .getState()
      .setTaskSession(
        makeSession({ state: "WAITING_FOR_INPUT", foreground_activity: "background" }),
      );
    expect(store.getState().taskSessions.items[SESSION_ID].foreground_activity).toBe("background");

    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ state: "WAITING_FOR_INPUT", repository_id: "repo-1" })],
        { [SESSION_ID]: { activity: 0, readCursor: 0 } },
      );

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.foreground_activity).toBeNull();
    expect(session.repository_id).toBe("repo-1");
  });

  it("preserves activity when a partial event omits the field", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ foreground_activity: "background" }));
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ repository_id: "repo-1" }));

    expect(store.getState().taskSessions.items[SESSION_ID].foreground_activity).toBe("background");
  });

  // @covers AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.7
  // @covers AC-PLATFORM-BACKGROUND-WORK-LIVENESS-001.9
  it("preserves a repeated activity event newer than an in-flight snapshot", () => {
    const store = makeStore();

    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        foreground_activity: "background",
        active_subagent_count: 1,
        supports_steering: false,
      }),
    );
    const activityEpochsAtRequestStart = { [SESSION_ID]: { activity: 1, readCursor: 0 } };
    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        foreground_activity: "background",
        active_subagent_count: 2,
        supports_steering: true,
      }),
    );

    store.getState().setTaskSessionsForTask(
      TASK_ID,
      [
        makeSession({
          foreground_activity: "generating",
          active_subagent_count: 0,
          supports_steering: false,
          repository_id: "repo-1",
        }),
      ],
      activityEpochsAtRequestStart,
    );

    expect(store.getState().taskSessions.items[SESSION_ID]).toMatchObject({
      foreground_activity: "background",
      active_subagent_count: 2,
      supports_steering: true,
      repository_id: "repo-1",
    });
  });

  it("preserves a read cursor advanced after a full-session request started", () => {
    const store = makeStore();
    store.getState().setTaskSession(makeSession({ last_read_message_id: "message-1" }));
    const hydrationEpochAtRequestStart = { activity: 0, readCursor: 1 };

    store.getState().updateSessionReadCursor(SESSION_ID, "message-2");
    store
      .getState()
      .setTaskSession(
        makeSession({ last_read_message_id: "message-1", state: "WAITING_FOR_INPUT" }),
        hydrationEpochAtRequestStart,
      );

    expect(store.getState().taskSessions.items[SESSION_ID]).toMatchObject({
      last_read_message_id: "message-2",
      state: "WAITING_FOR_INPUT",
    });
  });

  it("removes the activity epoch with the session", () => {
    const store = makeStore();

    store
      .getState()
      .upsertTaskSessionFromEvent(TASK_ID, makeSession({ foreground_activity: "background" }));

    expect(store.getState().taskSessions.activityEpochBySession?.[SESSION_ID]).toBe(1);
    store.getState().removeTaskSession(TASK_ID, SESSION_ID);
    expect(store.getState().taskSessions.activityEpochBySession?.[SESSION_ID]).toBeUndefined();
  });

  it("applies an explicit substate flip from an enriched update", () => {
    const store = makeStore();

    store.getState().setTaskSession(makeSession({ foreground_activity: "background" }));
    // The enriched endpoint now reports the turn is generating again.
    store.getState().setTaskSession(makeSession({ foreground_activity: "generating" }));

    expect(store.getState().taskSessions.items[SESSION_ID].foreground_activity).toBe("generating");
  });
});

function makeEntry(overrides: Partial<QueuedMessage> = {}): QueuedMessage {
  return {
    id: "entry-1",
    session_id: SESSION_ID,
    task_id: TASK_ID,
    content: "hello",
    plan_mode: false,
    queued_at: TS,
    queued_by: "user",
    ...overrides,
  };
}

describe("queue actions", () => {
  it("setQueueEntries stores the ordered list and capacity meta", () => {
    const store = makeStore();
    const entries = [
      makeEntry({ id: "e1", content: "first" }),
      makeEntry({ id: "e2", content: "second" }),
    ];

    store.getState().setQueueEntries(SESSION_ID, entries, {
      count: 2,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
    });

    expect(store.getState().queue.bySessionId[SESSION_ID]).toEqual(entries);
    expect(store.getState().queue.metaBySessionId[SESSION_ID]).toEqual({
      count: 2,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
    });
  });

  it("retains a disabled merge state", () => {
    const store = makeStore();
    store.getState().setQueueEntries(SESSION_ID, [makeEntry()], {
      count: 1,
      max: 10,
      mergeEnabled: false,
      autoRun: false,
    });
    expect(store.getState().queue.metaBySessionId[SESSION_ID]).toMatchObject({
      mergeEnabled: false,
      autoRun: false,
    });
  });

  it("removeQueueEntry drops a single entry by id and refreshes meta.count", () => {
    const store = makeStore();
    const entries = [makeEntry({ id: "e1" }), makeEntry({ id: "e2" }), makeEntry({ id: "e3" })];
    store.getState().setQueueEntries(SESSION_ID, entries, {
      count: 3,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
    });

    store.getState().removeQueueEntry(SESSION_ID, "e2");

    expect(store.getState().queue.bySessionId[SESSION_ID].map((e) => e.id)).toEqual(["e1", "e3"]);
    expect(store.getState().queue.metaBySessionId[SESSION_ID]).toMatchObject({ count: 2, max: 10 });
  });

  it("removeQueueEntry is a no-op when the session has no entries", () => {
    const store = makeStore();
    store.getState().removeQueueEntry(SESSION_ID, "missing");
    expect(store.getState().queue.bySessionId[SESSION_ID]).toBeUndefined();
  });
});

describe("queue snapshot actions", () => {
  it("requires an authoritative snapshot to replace the accepted status epoch", () => {
    const store = makeStore();
    store.getState().setTaskSession(makeSession({ queue_incarnation_id: INCARNATION_ID }));
    const currentEntries = [makeEntry({ id: "current" })];
    store.getState().setQueueEntries(SESSION_ID, currentEntries, {
      count: 1,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
      taskId: TASK_ID,
      sessionIncarnationId: INCARNATION_ID,
      statusEpoch: "epoch-1",
    });
    const replacementEntries = [makeEntry({ id: "replacement" })];
    const replacementMeta = {
      count: 1,
      max: 10,
      mergeEnabled: false,
      autoRun: false,
      sessionIncarnationId: INCARNATION_ID,
      statusEpoch: "epoch-2",
    };

    store.getState().setQueueEntries(SESSION_ID, replacementEntries, replacementMeta);
    expect(store.getState().queue.bySessionId[SESSION_ID]).toEqual(currentEntries);
    expect(store.getState().queue.metaBySessionId[SESSION_ID]?.statusEpoch).toBe("epoch-1");

    store.getState().setQueueEntries(SESSION_ID, replacementEntries, replacementMeta, {
      establishStatusEpoch: true,
    });
    expect(store.getState().queue.bySessionId[SESSION_ID]).toEqual(replacementEntries);
    expect(store.getState().queue.metaBySessionId[SESSION_ID]?.statusEpoch).toBe("epoch-2");
  });

  it("clearQueueStatus removes both entries and meta", () => {
    const store = makeStore();
    store.getState().setQueueEntries(SESSION_ID, [makeEntry()], {
      count: 1,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
    });

    store.getState().clearQueueStatus(SESSION_ID);

    expect(store.getState().queue.bySessionId[SESSION_ID]).toBeUndefined();
    expect(store.getState().queue.metaBySessionId[SESSION_ID]).toBeUndefined();
  });

  it("does not clear parked_on_background_work or foreground_activity as a side effect of queue actions", () => {
    const store = makeStore();
    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        parked_on_background_work: true,
        revision: 1,
        parked_epoch: 100,
        foreground_activity: null,
      }),
    );

    store.getState().setQueueEntries(SESSION_ID, [makeEntry()], {
      count: 1,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
    });
    store.getState().removeQueueEntry(SESSION_ID, "missing-entry");
    store.getState().clearQueueStatus(SESSION_ID);

    const session = store.getState().taskSessions.items[SESSION_ID];
    expect(session.parked_on_background_work).toBe(true);
    expect(session.revision).toBe(1);
    expect(session.parked_epoch).toBe(100);
  });
});

describe("queue state reincarnation", () => {
  function seedOldIncarnation() {
    const store = makeStore();
    store.getState().setTaskSession(makeSession({ queue_incarnation_id: "old-incarnation" }));
    store.getState().setQueueEntries(SESSION_ID, [makeEntry()], {
      count: 1,
      max: 10,
      mergeEnabled: true,
      autoRun: true,
      taskId: TASK_ID,
      sessionIncarnationId: "old-incarnation",
    });
    expect(store.getState().beginQueueOperation(SESSION_ID, "old-incarnation")).not.toBeNull();
    return store;
  }

  function expectQueueStateCleared(store: ReturnType<typeof makeStore>) {
    expect(store.getState().queue.bySessionId[SESSION_ID]).toBeUndefined();
    expect(store.getState().queue.metaBySessionId[SESSION_ID]).toBeUndefined();
    expect(store.getState().queue.activeOperationBySessionId[SESSION_ID]).toBeUndefined();
  }

  it("clears stale queue state on an event upsert", () => {
    const store = seedOldIncarnation();

    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ queue_incarnation_id: "new-incarnation" }),
      );

    expectQueueStateCleared(store);
  });

  it("clears stale queue state on a session snapshot", () => {
    const store = seedOldIncarnation();

    store
      .getState()
      .setTaskSessionsForTask(
        TASK_ID,
        [makeSession({ queue_incarnation_id: "new-incarnation" })],
        {},
      );

    expectQueueStateCleared(store);
  });

  it("clears stale queue state on a direct session set", () => {
    const store = seedOldIncarnation();

    store.getState().setTaskSession(makeSession({ queue_incarnation_id: "new-incarnation" }));

    expectQueueStateCleared(store);
  });
});

function recoverySummary(
  taskId: ReturnType<typeof toTaskId>,
  sessionId: ReturnType<typeof toSessionId>,
  overrides: Partial<RecoverySummary> = {},
): RecoverySummary {
  return {
    task_id: taskId,
    session_id: sessionId,
    generation: 2,
    revision: 3,
    workspace_lifetime: "persistent_volume",
    output_recovery: "journaled",
    offline_budget_minutes: 15,
    offline_cancellation: "supported",
    connection: "connected",
    last_confirmed_sync_at: "2026-04-20T00:00:00Z",
    history_integrity: "verified",
    turn_disposition: "completed",
    safe_action: "none",
    ...overrides,
  };
}

describe("remote continuity recovery summary ordering", () => {
  it("keeps the latest authorized summary for the correct task only", () => {
    const store = makeStore();
    const secondTask = toTaskId("task-2");
    const secondSession = toSessionId("session-2");
    store
      .getState()
      .upsertTaskSessionFromEvent(
        TASK_ID,
        makeSession({ recovery_summary: recoverySummary(TASK_ID, SESSION_ID) }),
      );
    store.getState().upsertTaskSessionFromEvent(
      secondTask,
      makeSession({
        id: secondSession,
        recovery_summary: recoverySummary(secondTask, secondSession, {
          connection: "stopped",
          safe_action: "resume",
        }),
      }),
    );

    // Delayed old generation with a larger revision is rejected.
    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        recovery_summary: recoverySummary(TASK_ID, SESSION_ID, {
          generation: 1,
          revision: 999,
          connection: "reconnecting",
        }),
      }),
    );
    // Delayed old revision within the same generation is rejected.
    store.getState().upsertTaskSessionFromEvent(
      TASK_ID,
      makeSession({
        recovery_summary: recoverySummary(TASK_ID, SESSION_ID, {
          generation: 2,
          revision: 2,
          connection: "reconnecting",
        }),
      }),
    );
    expect(store.getState().taskSessions.items[SESSION_ID].recovery_summary).toMatchObject({
      generation: 2,
      revision: 3,
      connection: "connected",
    });
    expect(store.getState().taskSessions.items[secondSession].recovery_summary?.connection).toBe(
      "stopped",
    );

    // A snapshot from a higher generation supersedes the previous owner.
    store.getState().setTaskSession(
      makeSession({
        recovery_summary: recoverySummary(TASK_ID, SESSION_ID, {
          generation: 3,
          revision: 1,
          connection: "catching_up",
          history_integrity: "unverified",
        }),
      }),
    );
    expect(store.getState().taskSessions.items[SESSION_ID].recovery_summary).toMatchObject({
      generation: 3,
      revision: 1,
      connection: "catching_up",
    });
    expect(store.getState().taskSessions.items[secondSession].recovery_summary?.connection).toBe(
      "stopped",
    );

    // A duplicate snapshot omitting the projection does not erase it.
    store.getState().upsertTaskSessionFromEvent(TASK_ID, makeSession({ state: "RUNNING" }));
    expect(store.getState().taskSessions.items[SESSION_ID].recovery_summary?.generation).toBe(3);
  });
});
