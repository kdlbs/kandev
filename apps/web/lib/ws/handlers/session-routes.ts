import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { WsHandlers } from "@/lib/ws/handlers/types";
import type { TaskSession } from "@/lib/types/http";
import type {
  SessionRouteCapabilitiesPayload,
  SessionRouteEventPayload,
  SessionRouteEventRow,
} from "@/lib/types/session-runtime-payloads";
import { agentProfileId as toAgentProfileId } from "@/lib/types/ids";

function payloadGeneration(payload: SessionRouteEventPayload | undefined): number | undefined {
  return typeof payload?.route_generation === "number" ? payload.route_generation : undefined;
}

function isStaleForSession(session: TaskSession | undefined, payload: SessionRouteEventPayload) {
  if (!session) return false;
  const incoming = payloadGeneration(payload);
  if (incoming === undefined) return false;
  const current = session.route_generation;
  return current !== undefined && incoming < current;
}

function routeEventRow(payload: SessionRouteEventPayload): SessionRouteEventRow | null {
  if (!payload.execution_profile_id || payloadGeneration(payload) === undefined) return null;
  return {
    id: `${payload.execution_profile_id}:${payload.route_generation}`,
    execution_profile_id: payload.execution_profile_id,
    prior_execution_profile_id: payload.prior_execution_profile_id,
    route_generation: payload.route_generation,
    reason: payload.reason ?? "candidate_order",
    created_at: payload.timestamp ?? new Date().toISOString(),
  };
}

function appendRouteEvent(session: TaskSession, row: SessionRouteEventRow | null): TaskSession {
  if (!row) return session;
  const existing = session.route_events ?? [];
  if (existing.some((event) => event.id === row.id)) return session;
  return { ...session, route_events: [...existing, row] };
}

function applyPayloadRouteFields(
  session: TaskSession,
  payload: SessionRouteEventPayload,
  options: { applyExecutionProfile: boolean; appendRow: boolean },
): TaskSession {
  let next: TaskSession = {
    ...session,
    route_generation: payloadGeneration(payload) ?? session.route_generation,
    route_reason: payload.reason ?? session.route_reason,
    route_state: payload.route_state ?? session.route_state,
  };
  if (options.applyExecutionProfile && payload.execution_profile_id) {
    next.execution_profile_id = toAgentProfileId(payload.execution_profile_id);
  }
  if (payload.route_state === "active") {
    next.route_error_code = undefined;
    next.route_error_class = undefined;
    next.route_deadline = undefined;
    next.route_pending_outcome = undefined;
  } else {
    if (payload.error_code !== undefined) next.route_error_code = payload.error_code;
    if (payload.error_class !== undefined) next.route_error_class = payload.error_class;
    if (payload.deadline !== undefined) next.route_deadline = payload.deadline;
    if (payload.pending_outcome !== undefined) next.route_pending_outcome = payload.pending_outcome;
  }
  if (options.appendRow) {
    next = appendRouteEvent(next, routeEventRow(payload));
  }
  return next;
}

function replaceCapabilities(
  store: StoreApi<AppState>,
  sessionId: string,
  capabilities: SessionRouteCapabilitiesPayload | undefined,
) {
  if (!capabilities) return;
  const state = store.getState();
  if (capabilities.models !== undefined) {
    const models = capabilities.models.map((model) => {
      const id = model.model_id ?? model.modelId ?? "";
      return { modelId: id, name: model.name ?? id, description: model.description };
    });
    const configOptions = (capabilities.config_options ?? []).map((option) => ({
      type: option.type ?? "select",
      id: option.id,
      name: option.name ?? option.id,
      description: option.description,
      currentValue: option.current_value ?? "",
      category: option.category,
      options: option.options,
    }));
    const existing = state.sessionModels.bySessionId[sessionId];
    state.setSessionModels(sessionId, {
      ...existing,
      currentModelId: capabilities.current_model_id ?? capabilities.current_model ?? "",
      models,
      configOptions,
    });
  }
  if (capabilities.modes !== undefined) {
    const existing = state.sessionMode.bySessionId[sessionId];
    const current = capabilities.current_mode_id ?? capabilities.modes[0]?.id ?? "";
    state.setSessionMode(
      sessionId,
      current,
      capabilities.modes,
      undefined,
      existing?.settingsPolicy ?? "strict",
    );
  }
  if (capabilities.custom_commands !== undefined) {
    state.setAvailableCommands(sessionId, capabilities.custom_commands);
  }
}

function handlersFor(store: StoreApi<AppState>, action: string) {
  return (payload: SessionRouteEventPayload | undefined) => {
    if (!payload?.session_id) return;
    const current = store.getState().taskSessions.items[payload.session_id];
    if (!current || isStaleForSession(current, payload)) return;
    let next = current;
    switch (action) {
      case "changing":
        next = applyPayloadRouteFields(
          current,
          { ...payload, route_state: "starting" },
          {
            applyExecutionProfile: false,
            appendRow: false,
          },
        );
        break;
      case "changed":
        next = applyPayloadRouteFields(
          current,
          { ...payload, route_state: "active" },
          {
            applyExecutionProfile: true,
            appendRow: true,
          },
        );
        break;
      case "capabilities":
        next = applyPayloadRouteFields(current, payload, {
          applyExecutionProfile: false,
          appendRow: false,
        });
        replaceCapabilities(store, payload.session_id, payload.capabilities);
        break;
      case "waiting":
        next = applyPayloadRouteFields(current, payload, {
          applyExecutionProfile: false,
          appendRow: false,
        });
        break;
      case "pending":
        next = applyPayloadRouteFields(current, payload, {
          applyExecutionProfile: false,
          appendRow: false,
        });
        break;
    }
    if (next !== current) store.getState().setTaskSession(next);
  };
}

export function registerSessionRouteHandlers(store: StoreApi<AppState>): WsHandlers {
  const changing = handlersFor(store, "changing");
  const changed = handlersFor(store, "changed");
  const capabilities = handlersFor(store, "capabilities");
  const waiting = handlersFor(store, "waiting");
  const pending = handlersFor(store, "pending");
  return {
    "session.route_changing": (message) =>
      changing(message.payload as SessionRouteEventPayload | undefined),
    "session.route_changed": (message) =>
      changed(message.payload as SessionRouteEventPayload | undefined),
    "session.capabilities_replaced": (message) =>
      capabilities(message.payload as SessionRouteEventPayload | undefined),
    "session.route_waiting": (message) =>
      waiting(message.payload as SessionRouteEventPayload | undefined),
    "session.route_pending": (message) =>
      pending(message.payload as SessionRouteEventPayload | undefined),
  };
}
