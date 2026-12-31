import { describe, expect, it } from "vitest";
import type { HostSetup } from "@/lib/types/http";
import {
  agentReadiness,
  isTransientReadiness,
  retainSettledGroup,
  type AgentReadinessInput,
} from "./agent-readiness";

const CLAUDE_ACP = "claude-acp";
const CODEX_ACP = "codex-acp";

function setup(state: HostSetup["state"], reason_code = "probe"): HostSetup {
  return { state, reason_code, scope: "kandev_server" };
}

function classify(overrides: Partial<AgentReadinessInput>) {
  return agentReadiness({ agentName: "gemini-acp", available: true, ...overrides });
}

describe("agentReadiness host setup agents", () => {
  it.each([CLAUDE_ACP, CODEX_ACP, "codex-app-server"])(
    "%s classifies from host setup: sign_in_required needs sign-in",
    (agentName) => {
      const result = classify({ agentName, hostSetup: setup("sign_in_required") });
      expect(result.group).toBe("sign-in");
      expect(result.reason).toBe("none");
    },
  );

  it.each([CLAUDE_ACP, CODEX_ACP])("%s with ready host setup is Ready", (agentName) => {
    expect(classify({ agentName, hostSetup: setup("ready") }).group).toBe("ready");
  });

  it("never reports an unverified Claude as Ready, even with an ok capability status", () => {
    const result = classify({
      agentName: CLAUDE_ACP,
      hostSetup: setup("unverified"),
      capabilityStatus: "ok",
    });
    expect(result.group).toBe("other");
    expect(result.reason).toBe("unverified");
  });

  it("keeps a Claude with no host setup yet in Other", () => {
    const result = classify({ agentName: CLAUDE_ACP, capabilityStatus: "ok" });
    expect(result.group).toBe("other");
    expect(result.reason).toBe("unverified");
  });

  it("ignores auth_required for host setup agents", () => {
    const result = classify({ agentName: CODEX_ACP, capabilityStatus: "auth_required" });
    expect(result.group).toBe("other");
  });

  it("flags an unsupported context as a scope hint", () => {
    const result = classify({
      agentName: CLAUDE_ACP,
      hostSetup: setup("unverified", "unsupported_context"),
    });
    expect(result.scopeHint).toBe(true);
    expect(result.group).toBe("other");
  });

  it("lets a completed explicit check replace the broadcast host setup", () => {
    const result = classify({
      agentName: CLAUDE_ACP,
      hostSetup: setup("sign_in_required"),
      setupCheck: { status: "checked", setup: setup("ready") },
    });
    expect(result.group).toBe("ready");
  });

  it("keeps the broadcast group while a check runs and flags it", () => {
    const result = classify({
      agentName: CLAUDE_ACP,
      hostSetup: setup("sign_in_required"),
      setupCheck: { status: "checking" },
    });
    expect(result.group).toBe("sign-in");
    expect(result.checking).toBe(true);
    expect(result.checkFailed).toBe(false);
  });

  it("keeps the group after a failed check and flags the failure", () => {
    const result = classify({
      agentName: CODEX_ACP,
      hostSetup: setup("ready"),
      setupCheck: { status: "failed" },
    });
    expect(result.group).toBe("ready");
    expect(result.checkFailed).toBe(true);
  });
});

describe("agentReadiness other agents", () => {
  it("classifies an agent without host setup from its capability status", () => {
    expect(classify({ capabilityStatus: "auth_required" }).group).toBe("sign-in");
    expect(classify({ capabilityStatus: "ok" }).group).toBe("ready");
    expect(classify({ capabilityStatus: "not_configured" }).group).toBe("ready");
    expect(classify({ capabilityStatus: undefined }).group).toBe("ready");
  });

  it.each([
    ["probing", "probing"],
    ["failed", "failed"],
    ["unsupported", "unsupported"],
    ["not_installed", "not-installed"],
  ] as const)("puts %s in Other with reason %s", (status, reason) => {
    const result = classify({ capabilityStatus: status });
    expect(result.group).toBe("other");
    expect(result.reason).toBe(reason);
  });

  it("puts an unavailable agent in Other as not installed whatever its status", () => {
    const result = classify({ available: false, capabilityStatus: "ok" });
    expect(result.group).toBe("other");
    expect(result.reason).toBe("not-installed");
  });

  it("ignores host setup for agents without it", () => {
    const result = classify({ hostSetup: setup("ready"), capabilityStatus: "auth_required" });
    expect(result.group).toBe("sign-in");
  });
});

describe("retainSettledGroup", () => {
  it("keeps the settled group for a generic agent that is probing again", () => {
    const probing = classify({ capabilityStatus: "probing" });
    expect(isTransientReadiness(probing)).toBe(true);
    expect(retainSettledGroup(probing, "ready").group).toBe("ready");
  });

  it("keeps the settled group for a running or failed check", () => {
    const checking = classify({ agentName: CLAUDE_ACP, setupCheck: { status: "checking" } });
    expect(retainSettledGroup(checking, "sign-in").group).toBe("sign-in");
    const failed = classify({ agentName: CLAUDE_ACP, setupCheck: { status: "failed" } });
    expect(retainSettledGroup(failed, "ready").group).toBe("ready");
  });

  it("passes a settled result through even when a group was retained", () => {
    const settled = classify({ capabilityStatus: "ok" });
    expect(isTransientReadiness(settled)).toBe(false);
    expect(retainSettledGroup(settled, "sign-in").group).toBe("ready");
  });

  it("passes a transient result through when no group was settled yet", () => {
    const probing = classify({ capabilityStatus: "probing" });
    expect(retainSettledGroup(probing, undefined)).toBe(probing);
  });
});
