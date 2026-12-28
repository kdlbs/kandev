export type RemoteMachineLinkState = "active" | "expired" | "closed";

export type RemoteMachineState =
  | "pending"
  | "online"
  | "disconnected"
  | "denied"
  | "expired"
  | "revoked"
  | "ended";

export type RemoteMachineLink = {
  id: string;
  code: string;
  workspace_id: string;
  label: string;
  pairing_url: string;
  control_url: string;
  expires_at: string;
  closed_at?: string;
  state: RemoteMachineLinkState;
  machine_count: number;
  created_at: string;
  /** Present only while the link is active. Holds no secret. */
  setup?: RemoteMachineLinkSetup;
};

export type RemoteMachineLinkSetup = {
  command: string;
  connect_command: string;
  helpers: RemoteHelperDownload[];
};

export type RemoteMachine = {
  id: string;
  link_id: string;
  link_label: string;
  workspace_id: string;
  fingerprint: string;
  hostname: string;
  os: string;
  arch: string;
  local_user: string;
  project_dir: string;
  state: RemoteMachineState;
  created_at: string;
  decided_at?: string;
  last_seen_at?: string;
};

export type RemoteMachinesOverview = {
  links: RemoteMachineLink[];
  machines: RemoteMachine[];
};

export type RemoteHelperDownload = {
  platform: string;
  url: string;
  sha256: string;
};

export type CreateRemoteMachineLinkRequest = {
  request_id: string;
  workspace_id: string;
  label: string;
  expires_in_seconds: number;
  address: string;
  /** The link ending the administrator chose. Empty means random. */
  code?: string;
};

/** `secret` is absent when a repeated request returns an ended link. */
export type CreatedRemoteMachineLink = {
  link: RemoteMachineLink;
  secret?: string;
};

export type RemoteMachineDecision = "approve" | "deny" | "revoke";
