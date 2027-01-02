export type SessionResourceVisibility = "active" | "always" | "off";

export type ResourceHistorySample = {
  time: number;
  cpu?: number;
  memory?: number;
  read?: number;
  write?: number;
};

/** Numeric readings retained by the backend ring for one source. */
export type ResourceHistory = {
  session_id?: string;
  execution_id?: string;
  interval_seconds: number;
  samples: ResourceHistorySample[];
};

export type ResourceSessionRow = {
  session_id: string;
  task_id: string;
  task_title: string;
  session_name?: string;
  executor_label?: string;
  executor_type?: string;
  execution_id?: string;
};

export type ResourceSessionPage = {
  sessions: ResourceSessionRow[];
  next_cursor?: string;
};

export type TaskManagerTab = "tasks" | "processes" | "performance";

export type SessionResourceTotals = {
  cpu_cores?: number | null;
  memory_bytes?: number | null;
  read_bytes_per_second?: number | null;
  write_bytes_per_second?: number | null;
};

export type SessionResourceProcess = SessionResourceTotals & {
  pid: number;
  parent_pid: number;
  birth: string;
  name: string;
  /** Command line with likely secrets masked; only in detail frames. */
  command?: string;
  /** Masked executable file name; set with `arguments` in detail frames. */
  program?: string;
  /** Masked command line after the executable. */
  arguments?: string;
  work_id?: string;
  age_seconds?: number;
  overhead?: boolean;
};

export type SessionResourceFrame = {
  generation: number;
  session_id: string;
  task_id?: string;
  execution_id?: string;
  observed_at: string;
  /** Delay until the next sample of this session. */
  interval_seconds: number;
  available: boolean;
  reason?: "not_running" | "unavailable";
  partial?: boolean;
  memory_basis?: string;
  cpu_capacity_cores?: number | null;
  memory_limit_bytes?: number | null;
  totals: SessionResourceTotals;
  /** Totals without the agent, its launch wrappers and MCP servers. */
  workload: SessionResourceTotals;
  processes?: SessionResourceProcess[];
};

export type SessionResourceEntry = {
  frame: SessionResourceFrame;
  /** Browser clock, so staleness does not depend on the server clock. */
  receivedAt: number;
};
