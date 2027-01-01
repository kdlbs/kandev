import { describe, expect, it } from "vitest";
import {
  startupRecoveryCause,
  readStartupRecovery,
  usesStartupRecoveryBar,
} from "./startup-recovery";

const round = (phase: string, cause?: string) => ({
  startup_recovery: { id: "round", phase, try: 3, total: 3, ...(cause ? { cause } : {}) },
});

describe("startup recovery row", () => {
  // @covers AC-PLATFORM-BACKLOG-RESUME-002.2
  it("explains every exhausted round, including one without a session error", () => {
    expect(usesStartupRecoveryBar(round("exhausted"))).toBe(true);
    expect(usesStartupRecoveryBar(round("exhausted", "timeout"))).toBe(true);
  });

  // @covers AC-PLATFORM-BACKLOG-RESUME-002.7
  it("leaves cleanup and other specialized failures to their own surface", () => {
    expect(usesStartupRecoveryBar(round("exhausted", "runtime_cleanup_failed"))).toBe(false);
    expect(usesStartupRecoveryBar(round("failed", "source_branch_missing"))).toBe(false);
  });

  it("removes the row once the round is settled elsewhere", () => {
    for (const phase of ["restored", "superseded", "interrupted"]) {
      expect(usesStartupRecoveryBar(round(phase))).toBe(false);
    }
  });

  it("prefers the round cause over an older session error", () => {
    const metadata = {
      ...round("exhausted", "transport_unavailable"),
      last_agent_error: { message: "old", causes: [{ code: "timeout", operation: "resume" }] },
    };
    expect(startupRecoveryCause(readStartupRecovery(metadata)!, metadata)).toBe(
      "transport_unavailable",
    );
  });
});
