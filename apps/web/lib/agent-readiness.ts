import type { CapabilityStatus, HostSetup } from "@/lib/types/http";
import { isHostSetupAgent } from "@/lib/host-setup-agent";

/** The three Settings and first-run groups, in display order. */
export type ReadinessGroup = "ready" | "sign-in" | "other";

/** Why an agent is in the Other group, or "none" when the group needs no reason. */
export type ReadinessReason =
  | "none"
  | "not-installed"
  | "unverified"
  | "probing"
  | "failed"
  | "unsupported";

/** An explicit sign-in check as the setup hook reports it. */
export type ReadinessCheckInput = {
  status: "checking" | "checked" | "failed";
  setup?: HostSetup;
};

export type AgentReadinessInput = {
  agentName: string;
  available: boolean;
  hostSetup?: HostSetup;
  capabilityStatus?: CapabilityStatus;
  setupCheck?: ReadinessCheckInput;
};

export type AgentReadiness = {
  group: ReadinessGroup;
  reason: ReadinessReason;
  /** Unverified host setup caused by a context the probe cannot inspect. */
  scopeHint: boolean;
  checking: boolean;
  checkFailed: boolean;
};

const OTHER_NOT_INSTALLED: AgentReadiness = {
  group: "other",
  reason: "not-installed",
  scopeHint: false,
  checking: false,
  checkFailed: false,
};

function hostSetupGroup(
  setup: HostSetup | undefined,
): Omit<AgentReadiness, "checking" | "checkFailed"> {
  if (setup?.state === "sign_in_required") {
    return { group: "sign-in", reason: "none", scopeHint: false };
  }
  if (setup?.state === "ready") {
    return { group: "ready", reason: "none", scopeHint: false };
  }
  return {
    group: "other",
    reason: "unverified",
    scopeHint: setup?.reason_code === "unsupported_context",
  };
}

function capabilityGroup(
  status: CapabilityStatus | undefined,
): Omit<AgentReadiness, "checking" | "checkFailed"> {
  switch (status) {
    case undefined:
    case "ok":
    case "not_configured":
      return { group: "ready", reason: "none", scopeHint: false };
    case "auth_required":
      return { group: "sign-in", reason: "none", scopeHint: false };
    case "probing":
      return { group: "other", reason: "probing", scopeHint: false };
    case "failed":
      return { group: "other", reason: "failed", scopeHint: false };
    case "unsupported":
      return { group: "other", reason: "unsupported", scopeHint: false };
    case "not_installed":
      return { group: "other", reason: "not-installed", scopeHint: false };
  }
}

/**
 * The single readiness result for an agent. Claude and Codex classify from
 * their host setup only, so an unverified result never reads as Ready. Other
 * agents classify from the capability status. A completed explicit check
 * replaces the broadcast host setup. A running or failed check only sets its
 * flag; the caller decides which group to keep.
 */
export function agentReadiness(input: AgentReadinessInput): AgentReadiness {
  const checking = input.setupCheck?.status === "checking";
  const checkFailed = input.setupCheck?.status === "failed";
  const checkedSetup = input.setupCheck?.status === "checked" ? input.setupCheck.setup : undefined;
  const flags = { checking, checkFailed };
  if (!input.available) return { ...OTHER_NOT_INSTALLED, ...flags };
  if (isHostSetupAgent(input.agentName)) {
    return { ...hostSetupGroup(checkedSetup ?? input.hostSetup), ...flags };
  }
  return { ...capabilityGroup(input.capabilityStatus), ...flags };
}

/** A result that a check or rescan is still settling. */
export function isTransientReadiness(readiness: AgentReadiness): boolean {
  return readiness.checking || readiness.checkFailed || readiness.reason === "probing";
}

/**
 * Keeps the last settled group while a result is transient, so a running check,
 * a failed check or a generic agent's rescan does not move its row. Settled
 * results and agents without a settled group pass through unchanged.
 */
export function retainSettledGroup(
  readiness: AgentReadiness,
  settledGroup: ReadinessGroup | undefined,
): AgentReadiness {
  if (!isTransientReadiness(readiness) || settledGroup === undefined) return readiness;
  return { ...readiness, group: settledGroup };
}

/** Localized reason keys shown for a settled Other agent. */
export function readinessReasonKeys(readiness: AgentReadiness): string[] {
  if (readiness.group !== "other") return [];
  switch (readiness.reason) {
    case "unverified":
      return readiness.scopeHint
        ? ["agents:hostSetupUnverified", "agents:hostSetupUnsupportedContext"]
        : ["agents:hostSetupUnverified"];
    case "probing":
      return ["agents:capabilityProbing"];
    case "failed":
      return ["agents:capabilityProbeFailed"];
    case "unsupported":
      return ["agents:capabilityUnsupported"];
    default:
      return [];
  }
}
