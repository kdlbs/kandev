import type { RecoveryActionKind } from "@/lib/session-recovery-actions";

type RouteSession = { route_state?: string; route_generation?: number } | null | undefined;

const WAITING_ROUTE_STATES = ["waiting", "waiting_for_reset", "retry_wait"];

/** Actions that relaunch the same session through the backend's route gate. */
const SAME_SESSION_RELAUNCHES: RecoveryActionKind[] = [
  "resume",
  "fresh_start",
  "resume_new_branch",
  "runtime_retry",
];

/** Whether the route recovery notice offers its own controls for this session. */
export function isDynamicRouteRecoveryPending(session: RouteSession): boolean {
  const state = session?.route_state;
  if (!state || session?.route_generation === undefined) return false;
  return (
    state === "action_required" || state === "retrying" || WAITING_ROUTE_STATES.includes(state)
  );
}

/**
 * Whether the backend rejects this action until the route is resolved. A
 * retrying route still accepts an explicit recovery, and an action-required
 * route can be claimed by a history continuation.
 */
export function dynamicRouteOwnsRecovery(session: RouteSession, kind: RecoveryActionKind): boolean {
  if (!isDynamicRouteRecoveryPending(session) || session?.route_state === "retrying") return false;
  if (kind === "continue_from_history") return session?.route_state !== "action_required";
  return SAME_SESSION_RELAUNCHES.includes(kind);
}

/** Drop the choices a pending route owns, except a fresh start that opens another session. */
export function withoutRouteOwnedChoices<T extends { kind: RecoveryActionKind }>(
  choices: T[],
  session: RouteSession,
  freshStartOpensNewSession: boolean,
): T[] {
  return choices.filter(
    ({ kind }) =>
      (kind === "fresh_start" && freshStartOpensNewSession) ||
      !dynamicRouteOwnsRecovery(session, kind),
  );
}
