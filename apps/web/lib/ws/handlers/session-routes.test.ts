import { describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { BackendMessageMap } from "@/lib/types/backend";
import type { TaskSession } from "@/lib/types/http";
import { registerSessionRouteHandlers } from "./session-routes";

const CANDIDATE_A = "candidate-a";
const CANDIDATE_B = "candidate-b";

function makeStore(session: TaskSession) {
  const setTaskSession = vi.fn();
  const setSessionModels = vi.fn();
  const setSessionMode = vi.fn();
  const setAvailableCommands = vi.fn();
  const setAgentCapabilities = vi.fn();
  const state = {
    taskSessions: { items: { [session.id]: session } },
    sessionModels: {
      bySessionId: {
        [session.id]: {
          currentModelId: "model-a",
          models: [{ modelId: "model-a", name: "Model A" }],
          configOptions: [],
          confirmedConfigOptions: { model: "model-a" },
          confirmedConfigOptionsExecutionId: "exec-a",
          configBaseline: { model: "model-a" },
        },
      },
    },
    sessionMode: { bySessionId: {} },
    availableCommands: { bySessionId: {} },
    setTaskSession,
    setSessionModels,
    setSessionMode,
    setAvailableCommands,
    setAgentCapabilities,
  } as unknown as AppState;
  return {
    store: { getState: () => state } as unknown as StoreApi<AppState>,
    setTaskSession,
    setSessionModels,
    setSessionMode,
    setAvailableCommands,
  };
}

const session = {
  id: "session-1",
  task_id: "task-1",
  route_generation: 2,
  route_state: "starting",
  execution_profile_id: CANDIDATE_A,
  state: "WAITING_FOR_INPUT",
} as TaskSession;

function routeMessage(
  payload: Partial<BackendMessageMap["session.route_changed"]["payload"]>,
): BackendMessageMap["session.route_changed"] {
  return {
    action: "session.route_changed",
    payload: {
      session_id: session.id,
      task_id: session.task_id,
      route_generation: 3,
      execution_profile_id: CANDIDATE_B,
      reason: "quota_limited",
      route_state: "active",
      ...payload,
    },
  } as BackendMessageMap["session.route_changed"];
}

function capabilitiesMessage(
  payload: Partial<BackendMessageMap["session.capabilities_replaced"]["payload"]>,
): BackendMessageMap["session.capabilities_replaced"] {
  return {
    action: "session.capabilities_replaced",
    payload: { session_id: session.id, ...payload },
  } as BackendMessageMap["session.capabilities_replaced"];
}

describe("session route event handlers", () => {
  it("applies a newer route change and appends a durable row", () => {
    const { store, setTaskSession } = makeStore(session);
    registerSessionRouteHandlers(store)["session.route_changed"]?.(
      routeMessage({ prior_execution_profile_id: CANDIDATE_A }),
    );
    expect(setTaskSession).toHaveBeenCalledTimes(1);
    const updated = setTaskSession.mock.calls[0][0] as TaskSession;
    expect(updated.execution_profile_id).toBe(CANDIDATE_B);
    expect(updated.route_generation).toBe(3);
    expect(updated.route_state).toBe("active");
    expect(updated.route_events).toEqual([
      expect.objectContaining({
        id: `${CANDIDATE_B}:3`,
        execution_profile_id: CANDIDATE_B,
        prior_execution_profile_id: CANDIDATE_A,
        route_generation: 3,
        reason: "quota_limited",
      }),
    ]);
  });

  it("discards a late route event from an older generation", () => {
    const { store, setTaskSession } = makeStore(session);
    registerSessionRouteHandlers(store)["session.route_changed"]?.(
      routeMessage({ route_generation: 1, execution_profile_id: "candidate-old" }),
    );
    expect(setTaskSession).not.toHaveBeenCalled();
  });

  it("replaces capabilities only for the current generation", () => {
    const { store, setSessionModels, setSessionMode, setAvailableCommands } = makeStore(session);
    const handlers = registerSessionRouteHandlers(store);
    handlers["session.capabilities_replaced"]?.(
      capabilitiesMessage({
        task_id: session.task_id,
        route_generation: 2,
        execution_profile_id: CANDIDATE_A,
        reason: "candidate_order",
        capabilities: {
          current_model: "model-b",
          models: [{ model_id: "model-b", name: "Model B" }],
          current_mode_id: "plan",
          modes: [{ id: "plan", name: "Plan" }],
          config_options: [{ id: "model", name: "Model", current_value: "model-b" }],
          custom_commands: [{ name: "review", description: "Review the diff" }],
        },
      }),
    );
    expect(setSessionModels).toHaveBeenCalledWith(
      session.id,
      expect.objectContaining({
        currentModelId: "model-b",
        models: [expect.objectContaining({ modelId: "model-b", name: "Model B" })],
        confirmedConfigOptions: { model: "model-a" },
        confirmedConfigOptionsExecutionId: "exec-a",
        configBaseline: { model: "model-a" },
      }),
    );
    expect(setSessionMode).toHaveBeenCalledWith(
      session.id,
      "plan",
      [expect.objectContaining({ id: "plan" })],
      undefined,
      "strict",
    );
    expect(setAvailableCommands).toHaveBeenCalledWith(session.id, [
      { name: "review", description: "Review the diff" },
    ]);

    setSessionModels.mockClear();
    handlers["session.capabilities_replaced"]?.(
      capabilitiesMessage({
        route_generation: 1,
        capabilities: { current_model: "stale", models: [] },
      }),
    );
    expect(setSessionModels).not.toHaveBeenCalled();
  });

  it("updates waiting route metadata without adding a changed row", () => {
    const { store, setTaskSession } = makeStore(session);
    registerSessionRouteHandlers(store)["session.route_waiting"]?.({
      action: "session.route_waiting",
      payload: {
        session_id: session.id,
        route_generation: 2,
        route_state: "action_required",
        reason: "provider_unavailable",
        error_code: "provider_unavailable",
        error_class: "transient",
        deadline: "2026-12-30T12:00:00Z",
        available_actions: ["retry", "stop"],
      },
    } as unknown as BackendMessageMap["session.route_waiting"]);
    const updated = setTaskSession.mock.calls[0][0] as TaskSession;
    expect(updated.route_state).toBe("action_required");
    expect(updated.route_deadline).toBe("2026-12-30T12:00:00Z");
    expect(updated.route_events).toBeUndefined();
  });
});
