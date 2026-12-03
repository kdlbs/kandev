export type CapabilityStatus =
  | "probing"
  | "ok"
  | "auth_required"
  | "not_installed"
  | "failed"
  | "not_configured"
  | "unsupported";

export type HostSetupState = "ready" | "sign_in_required" | "unverified";

export type HostSetup = {
  state: HostSetupState;
  reason_code: string;
  scope: "kandev_server";
  runtime_revision?: string;
  checked_at?: string;
  duration_ms?: number;
};

export type AgentCapabilitiesSnapshot = {
  agent_type: string;
  status: CapabilityStatus;
  error?: string;
  host_setup?: HostSetup;
};
