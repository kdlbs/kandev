"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStoreApi } from "@/components/state-provider";
import { agentProfileId as toAgentProfileId } from "@/lib/types/ids";
import type { TaskSession } from "@/lib/types/http";
import { getWebSocketClient } from "@/lib/ws/connection";
import { WebSocketRequestError } from "@/lib/ws/client";
import type { NoticeChoice } from "./recovery-notice";

export type RouteAction = "retry" | "skip" | "cancel_wait" | "stop";

type RouteActionResult = {
  execution_profile_id?: string;
  route_generation: number;
  state: string;
  reason?: string;
  error_code?: string;
  error_class?: string;
  catalogue_version?: string;
  retry_ordinal?: number;
  deadline?: string;
  pending_outcome?: string;
};

function isRouteActionResult(value: unknown): value is RouteActionResult {
  if (typeof value !== "object" || value === null) return false;
  const result = value as Partial<RouteActionResult>;
  return typeof result.route_generation === "number" && typeof result.state === "string";
}

async function applyRouteAction(
  session: TaskSession,
  action: RouteAction,
): Promise<RouteActionResult | null> {
  const client = getWebSocketClient();
  if (!client || session.route_generation === undefined) return null;
  try {
    const result = await client.request<RouteActionResult>(
      "session.route_action",
      {
        session_id: session.id,
        action,
        expected_generation: session.route_generation,
      },
      30000,
    );
    return result;
  } catch (error) {
    if (error instanceof WebSocketRequestError && error.code === "CONFLICT") {
      const route = error.details?.route;
      return isRouteActionResult(route) ? route : null;
    }
    return null;
  }
}

function applyRouteActionResult(session: TaskSession, result: RouteActionResult): TaskSession {
  return {
    ...session,
    execution_profile_id: result.execution_profile_id
      ? toAgentProfileId(result.execution_profile_id)
      : undefined,
    route_generation: result.route_generation,
    route_state: result.state,
    route_reason: result.reason,
    route_error_code: result.error_code,
    route_error_class: result.error_class,
    route_catalogue_version: result.catalogue_version,
    route_retry_ordinal: result.retry_ordinal,
    route_deadline: result.deadline,
    route_pending_outcome: result.pending_outcome,
  };
}

/** Whether a waiting route can be cancelled, which only applies to the timed wait states. */
export function routeWaitCancellable(session: TaskSession | null | undefined) {
  return session?.route_state === "waiting_for_reset" || session?.route_state === "retry_wait";
}

/**
 * Sends the route actions of a pending dynamic route. The notice shows the
 * returned choices, and both the card and the standalone route notice use them.
 */
export function useDynamicRouteActions(session: TaskSession | null | undefined) {
  const { t } = useTranslation("task");
  const [pendingAction, setPendingAction] = useState<RouteAction | null>(null);
  const store = useAppStoreApi();

  const handleAction = useCallback(
    async (action: RouteAction) => {
      if (!session) return;
      const before = store.getState().taskSessions.items[session.id];
      if (!before) return;
      setPendingAction(action);
      const result = await applyRouteAction(before, action);
      setPendingAction(null);
      const current = store.getState().taskSessions.items[session.id];
      if (!result || !current) return;
      // Action replies have no revision within a generation. A later session
      // projection owns that generation, including a retry that already failed.
      if (current !== before && (current.route_generation ?? -1) >= result.route_generation) return;
      store.getState().setTaskSession(applyRouteActionResult(current, result));
    },
    [session, store],
  );

  const onAction = (action: RouteAction) => void handleAction(action);
  const choices: NoticeChoice[] = [
    {
      kind: "route_try_next",
      label: t("dynamicRouteTryNext"),
      testId: "dynamic-route-try-next",
      onClick: () => onAction("skip"),
    },
    {
      kind: "route_retry",
      label: t("retry"),
      testId: "dynamic-route-retry",
      onClick: () => onAction("retry"),
    },
    ...(routeWaitCancellable(session)
      ? [
          {
            kind: "route_cancel_wait",
            label: t("dynamicRouteCancelWait"),
            testId: "dynamic-route-cancel-wait",
            onClick: () => onAction("cancel_wait"),
          },
        ]
      : []),
    {
      kind: "route_stop",
      label: t("dynamicRouteStop"),
      testId: "dynamic-route-stop",
      onClick: () => onAction("stop"),
    },
  ];
  return { pendingAction, choices };
}
