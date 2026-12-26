import { describe, expect, it } from "vitest";
import { dynamicRouteOwnsRecovery, isDynamicRouteRecoveryPending } from "./dynamic-route-recovery";

const RELAUNCH = ["resume", "fresh_start", "resume_new_branch", "runtime_retry"] as const;
const INDEPENDENT = ["restore", "relocate_and_resume", "retry_connection"] as const;

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.1
// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-002.2
describe("dynamic route recovery ownership", () => {
  it.each([
    { state: "action_required", pending: true, relaunch: true, history: false },
    { state: "waiting", pending: true, relaunch: true, history: true },
    { state: "waiting_for_reset", pending: true, relaunch: true, history: true },
    { state: "retry_wait", pending: true, relaunch: true, history: true },
    { state: "retrying", pending: true, relaunch: false, history: false },
    { state: "starting", pending: false, relaunch: false, history: false },
    { state: "active", pending: false, relaunch: false, history: false },
    { state: "future_state", pending: false, relaunch: false, history: false },
    { state: undefined, pending: false, relaunch: false, history: false },
  ])("matches the accepted actions for $state", ({ state, pending, relaunch, history }) => {
    const session = { route_state: state, route_generation: 1 };
    expect(isDynamicRouteRecoveryPending(session)).toBe(pending);
    for (const kind of RELAUNCH) expect(dynamicRouteOwnsRecovery(session, kind)).toBe(relaunch);
    for (const kind of INDEPENDENT) expect(dynamicRouteOwnsRecovery(session, kind)).toBe(false);
    expect(dynamicRouteOwnsRecovery(session, "continue_from_history")).toBe(history);
  });

  it("owns nothing when the route notice cannot be shown", () => {
    for (const session of [undefined, null, { route_state: "action_required" }]) {
      expect(isDynamicRouteRecoveryPending(session)).toBe(false);
      expect(dynamicRouteOwnsRecovery(session, "resume")).toBe(false);
    }
  });
});
