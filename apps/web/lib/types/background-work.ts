export type WorkloadKind = "shell" | "subagent" | "monitor" | "custom" | "unknown";

export type RunState =
  | "running"
  | "waiting"
  | "completed"
  | "failed"
  | "interrupted"
  | "ended"
  | "unknown";

export type WorkloadActionKind = "stop" | "interrupt" | "write_input" | "close_input";

export type ActionAvailabilityReason =
  | "unsupported"
  | "disconnected"
  | "not_running"
  | "ownership_unknown"
  | "operation_pending";

export type ActionCapability = {
  supported: boolean;
  available: boolean;
  reason?: ActionAvailabilityReason | string;
};

export type WorkloadCapabilities = {
  discovery: "snapshot" | "events_only" | string;
  output: "stream" | "snapshot" | "none" | string;
  transcript: boolean;
  parentage: boolean;
  reasoning_summary: boolean;
  attributable_usage: boolean;
  actions?: Partial<Record<WorkloadActionKind, ActionCapability>>;
};

export type WorkloadRunObservation = {
  session_id?: string;
  work_id: string;
  run_id?: string;
  kind: WorkloadKind;
  title: string;
  command?: string;
  state: RunState;
  parent_work_id?: string;
  origin_turn_id?: string;
  source_message_id?: string;
  source_call_id?: string;
  exit_code?: number | null;
  capabilities: WorkloadCapabilities;
  output?: string;
  output_truncated?: boolean;
  output_offset?: number;
  started_at?: string | null;
  finished_at?: string | null;
  revision: number;
  replaced_work_ids?: string[];
};

export type BackgroundWorkSnapshot = {
  workloads: WorkloadRunObservation[];
  captured_at: string;
};

export type TurnProcessGroupListStatus = "not_applicable" | "known" | "unknown";

export type TurnProcessGroup = {
  handle: string;
  command: string;
  started_at: string;
  matched_work_id?: string;
  stop_available: boolean;
};

export type TurnProcessGroupListResponse = {
  status: TurnProcessGroupListStatus;
  hold_revision?: string;
  groups?: TurnProcessGroup[];
};

export type BackgroundWorkActionRequest = {
  work_id: string;
  run_id?: string;
  action: WorkloadActionKind | "wakeups";
  data?: string;
  operation_id?: string;
};

export type BackgroundWorkActionResponse = {
  wakeups?: "none" | "available" | "paused";
  success: boolean;
  work_id: string;
  run_id?: string;
  action: WorkloadActionKind | "wakeups";
  error?: string;
  uncertain?: boolean;
};

export type WakeupHoldProjection = {
  revision: string;
  state: "arming" | "held" | "blocked";
  resume_requested?: boolean;
  blocked?: {
    cause?: string;
    title?: string;
    exit_code?: number | null;
    first_tool_title?: string;
    resumable?: boolean;
  };
};

export type SessionMetadataProjection = Record<string, unknown> & {
  wakeup_hold?: WakeupHoldProjection | null;
};

export type WorkloadOutputChunk = {
  session_id?: string;
  work_id: string;
  run_id?: string;
  chunk: string;
  offset: number;
  truncated?: boolean;
  stream?: "stdout" | "stderr";
};
