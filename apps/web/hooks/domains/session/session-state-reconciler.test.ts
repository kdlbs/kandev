import { afterEach, expect, it, vi } from "vitest";
import * as api from "@/lib/api";
import { createAppStore } from "@/lib/state/store";
import type { SessionNotice, TaskSession } from "@/lib/types/http";
import {
  acquireSessionStateReconciliation,
  reconcileSessionStateNow,
} from "./session-state-reconciler";

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((next) => {
    resolve = next;
  });
  return { promise, resolve };
}

const SAVED_MODEL = "saved-model";
const SESSION_ETAG_V1 = '"session-v1"';
const SKILL_BUDGET_100 = "100 budget";
const SKILL_BUDGET_450 = "450 budget";

function sessionWithSavedModel(): TaskSession {
  return {
    id: "session",
    task_id: "task",
    state: "WAITING_FOR_INPUT",
    updated_at: "2026-09-29T00:00:00Z",
    agent_profile_snapshot: { model: SAVED_MODEL },
    metadata: {
      runtime_config_overrides: { model: SAVED_MODEL, config_options: { effort: "high" } },
      acp_model_state: {
        current_model_id: "default-model",
        models: [{ model_id: SAVED_MODEL, name: "Saved model" }],
        config_options: [{ type: "select", id: "effort", name: "Effort", current_value: "medium" }],
        config_options_settled: true,
      },
      acp_config_baseline: { effort: "medium" },
    },
  } as unknown as TaskSession;
}

it("backfills persisted model configuration while reconciling a session summary", async () => {
  const session = sessionWithSavedModel();
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {}, agent_profile_snapshot: undefined });
  vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
    status: "ok",
    data: { session },
    etag: SESSION_ETAG_V1,
  });
  const release = acquireSessionStateReconciliation(store, session.id);
  try {
    await vi.waitFor(() =>
      expect(store.getState().sessionModels.bySessionId[session.id]).toMatchObject({
        currentModelId: SAVED_MODEL,
        models: [{ modelId: SAVED_MODEL }],
        configOptions: [{ id: "effort", currentValue: "high" }],
        configOptionsSettled: true,
        configBaseline: { effort: "medium" },
      }),
    );
    expect(store.getState().taskSessions.items[session.id].agent_profile_snapshot?.model).toBe(
      SAVED_MODEL,
    );
  } finally {
    release();
  }
});

it("keeps a live model event that arrives before background reconciliation", async () => {
  const session = sessionWithSavedModel();
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {} });
  let finish!: (value: Awaited<ReturnType<typeof api.fetchTaskSessionConditional>>) => void;
  vi.spyOn(api, "fetchTaskSessionConditional").mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  const release = acquireSessionStateReconciliation(store, session.id);
  try {
    store.getState().setSessionModels(session.id, {
      currentModelId: "live-model",
      models: [],
      configOptions: [],
    });
    finish({ status: "ok", data: { session }, etag: SESSION_ETAG_V1 });
    await vi.waitFor(() =>
      expect(store.getState().taskSessions.items[session.id].metadata).toEqual(session.metadata),
    );
    expect(store.getState().sessionModels.bySessionId[session.id].currentModelId).toBe(
      "live-model",
    );
  } finally {
    release();
  }
});

it("reconciles provider-restored selectors without reviving saved settings", async () => {
  const session = {
    ...sessionWithSavedModel(),
    metadata: {
      runtime_config: { model: "saved-runtime-model", mode: "saved-runtime-mode" },
      runtime_config_overrides: {
        model: "saved-override-model",
        mode: "saved-override-mode",
      },
      acp_model_state: {
        settings_policy: "provider_restored",
        current_model_id: "",
        current_mode_id: "",
        models: [],
        config_options: [],
      },
    },
  } as unknown as TaskSession;
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {} });
  vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
    status: "ok",
    data: { session },
    etag: SESSION_ETAG_V1,
  });
  const release = acquireSessionStateReconciliation(store, session.id);
  try {
    await vi.waitFor(() => {
      expect(store.getState().sessionModels.bySessionId[session.id]).toMatchObject({
        currentModelId: "",
        settingsPolicy: "provider_restored",
      });
      expect(store.getState().sessionMode.bySessionId[session.id]).toMatchObject({
        currentModeId: "",
        settingsPolicy: "provider_restored",
      });
    });
  } finally {
    release();
  }
});

it("restarts with an unconditional read when consumers reacquire during a released read", async () => {
  vi.useFakeTimers();
  const session = { ...sessionWithSavedModel(), state: "RUNNING" as const };
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {} });
  const releasedRead = deferred<Awaited<ReturnType<typeof api.fetchTaskSessionConditional>>>();
  const freshRead = deferred<Awaited<ReturnType<typeof api.fetchTaskSessionConditional>>>();
  const fetch = vi
    .spyOn(api, "fetchTaskSessionConditional")
    .mockResolvedValueOnce({ status: "ok", data: { session }, etag: SESSION_ETAG_V1 })
    .mockReturnValueOnce(releasedRead.promise)
    .mockReturnValueOnce(freshRead.promise);

  const releaseFirst = acquireSessionStateReconciliation(store, session.id);
  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
  await vi.waitFor(() =>
    expect(store.getState().taskSessions.items[session.id].metadata).toEqual(session.metadata),
  );
  await vi.advanceTimersByTimeAsync(750);
  expect(fetch).toHaveBeenCalledTimes(2);
  expect(fetch).toHaveBeenLastCalledWith(session.id, SESSION_ETAG_V1);

  releaseFirst();
  const releaseSecond = acquireSessionStateReconciliation(store, session.id);
  releasedRead.resolve({ status: "not-modified", etag: SESSION_ETAG_V1 });
  for (let i = 0; i < 5; i += 1) await Promise.resolve();
  expect(fetch).toHaveBeenCalledTimes(3);
  expect(fetch).toHaveBeenLastCalledWith(session.id);

  const freshSession = {
    ...session,
    state: "WAITING_FOR_INPUT" as const,
    updated_at: "2026-09-29T00:00:01Z",
  };
  freshRead.resolve({ status: "ok", data: { session: freshSession }, etag: '"session-v2"' });
  await vi.waitFor(() =>
    expect(store.getState().taskSessions.items[session.id].state).toBe("WAITING_FOR_INPUT"),
  );
  releaseSecond();
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-005.4
it("backs off from 750ms with six reads inside the 30-second window", async () => {
  vi.useFakeTimers();
  const session = { ...sessionWithSavedModel(), state: "RUNNING" as const };
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {} });
  const fetch = vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
    status: "ok",
    data: { session },
    etag: null,
  });
  const release = acquireSessionStateReconciliation(store, session.id);
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(749);
    expect(fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1_499);
    expect(fetch).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(2_999);
    expect(fetch).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(4);
    await vi.advanceTimersByTimeAsync(5_999);
    expect(fetch).toHaveBeenCalledTimes(4);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(5);
    await vi.advanceTimersByTimeAsync(11_999);
    expect(fetch).toHaveBeenCalledTimes(5);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(6);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(fetch).toHaveBeenCalledTimes(6);
  } finally {
    release();
  }
});

it("resets the reconciliation backoff when the loop restarts", async () => {
  vi.useFakeTimers();
  const session = { ...sessionWithSavedModel(), state: "RUNNING" as const };
  const store = createAppStore();
  store.getState().setTaskSession({ ...session, metadata: {} });
  const fetch = vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
    status: "ok",
    data: { session },
    etag: null,
  });
  const releaseFirst = acquireSessionStateReconciliation(store, session.id);
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(750);
    expect(fetch).toHaveBeenCalledTimes(2);
  } finally {
    releaseFirst();
  }

  const releaseSecond = acquireSessionStateReconciliation(store, session.id);
  try {
    await vi.advanceTimersByTimeAsync(0);
    expect(fetch).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(749);
    expect(fetch).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetch).toHaveBeenCalledTimes(4);
  } finally {
    releaseSecond();
  }
});

it("keeps a committed warning from a stale readiness snapshot", async () => {
  const store = createAppStore();
  const current = {
    id: "session",
    task_id: "task",
    state: "WAITING_FOR_INPUT",
    updated_at: "2026-11-30T10:00:10Z",
  } as TaskSession;
  store.getState().setTaskSession(current);
  vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
    status: "ok",
    data: {
      session: {
        ...current,
        updated_at: "2026-11-30T10:00:00Z",
        state: "RUNNING",
        copilot_managed_plugins_warning_at: "2026-11-30T10:00:05Z",
      },
    },
    etag: null,
  });

  await reconcileSessionStateNow(store, current.id);

  const merged = store.getState().taskSessions.items[current.id];
  expect(merged.copilot_managed_plugins_warning_at).toBe("2026-11-30T10:00:05Z");
  expect(merged.state).toBe("WAITING_FOR_INPUT");
});

it.each([1, 2])(
  "keeps the higher session notice revision when the live row is at revision %s",
  async (liveRevision) => {
    const store = createAppStore();
    const initial: SessionNotice = {
      key: "condition:copilot-acp:skill_budget",
      first_at: "2026-12-09T10:00:05Z",
      agent_type: "copilot-acp",
      severity: "warning",
      condition: "skill_budget",
      description: SKILL_BUDGET_100,
      revision: 1,
    };
    const latest = { ...initial, description: SKILL_BUDGET_450, revision: 2 };
    const current = {
      id: "session",
      task_id: "task",
      state: "WAITING_FOR_INPUT",
      updated_at: "2026-12-09T10:00:10Z",
      session_notices: [liveRevision === 1 ? initial : latest],
    } as TaskSession;
    store.getState().setTaskSession(current);
    vi.spyOn(api, "fetchTaskSessionConditional").mockResolvedValue({
      status: "ok",
      data: {
        session: {
          ...current,
          updated_at: "2026-12-09T10:00:00Z",
          state: "RUNNING",
          session_notices: [liveRevision === 1 ? latest : initial],
        },
      },
      etag: null,
    });

    await reconcileSessionStateNow(store, current.id);

    const merged = store.getState().taskSessions.items[current.id];
    expect(merged.session_notices).toEqual([latest]);
    expect(merged.state).toBe("WAITING_FOR_INPUT");
  },
);
