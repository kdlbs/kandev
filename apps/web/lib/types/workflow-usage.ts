export type WorkflowUsageDuration = { ms: number; partial?: boolean };

/** Amounts that can exceed JavaScript precision are decimal strings. */
export type WorkflowUsageTokens = {
  in: string;
  cached_read: string;
  cached_write: string;
  out: string;
  thought: string;
  total: string;
  /** Already counted in `out`. */
  reasoning_included?: string;
};

export type WorkflowUsageAmounts = {
  tokens: WorkflowUsageTokens;
  tokens_unavailable?: boolean;
  tokens_partial?: boolean;
  /** Absent when no contribution has a price. */
  cost?: { subcents: string; partial?: boolean };
  events: number;
  unpriced_events: number;
  estimated_events: number;
  cost_sources?: Record<string, number>;
};

export type WorkflowUsageMeasure = {
  /** Time in which at least one agent ran. Absent when it is unknown. */
  agent_time?: WorkflowUsageDuration;
  usage: WorkflowUsageAmounts;
  turns: number;
  unpriced_turns: number;
  covered_turns: number;
};

export type WorkflowUsageVisit = {
  id: string;
  /** Counts visits to the step from 1; above 1 is a return. */
  number: number;
  entered_at: string;
  exited_at?: string;
  /** Set when the task's closing ended the visit. */
  closed_at?: string;
  current?: boolean;
  measure: WorkflowUsageMeasure;
  session_ids: string[];
  agent_profile_ids: string[];
  models: string[];
  child?: WorkflowUsageAmounts;
};

export type WorkflowUsageStep = {
  key: string;
  name?: string;
  removed?: boolean;
  other?: boolean;
  workflow_id?: string;
  workflow_name?: string;
  measure: WorkflowUsageMeasure;
  visit_count: number;
  visits: WorkflowUsageVisit[];
  /** Work of this step that no visit can be named for; `measure` includes it. */
  unresolved?: WorkflowUsageMeasure;
};

export type WorkflowUsageActivity = "running" | "waiting_for_user";

export type TaskWorkflowUsage = {
  usage_source?: "selected" | "native";
  usage_pending?: boolean;
  task_id: string;
  as_of: string;
  /** What the task does now. Absent when it neither runs nor waits for the user. */
  activity?: WorkflowUsageActivity;
  workflow_name?: string;
  session_count: number;
  closed_at?: string;
  totals: WorkflowUsageMeasure;
  steps: WorkflowUsageStep[];
  unattributed?: WorkflowUsageMeasure;
  visit_count: number;
  hidden_visits: number;
  next_before?: string;
};

export type WorkflowStatsStep = {
  key: string;
  name?: string;
  removed?: boolean;
  other?: boolean;
  workflow_id?: string;
  workflow_name?: string;
  measure: WorkflowUsageMeasure;
  tasks: number;
  visits: number;
  /** Agent time of the finished visits that had agent work. */
  median_ms?: number;
  p90_ms?: number;
  samples: number;
  /** Cost in subcents by model. */
  model_cost?: Record<string, string>;
};

export type WorkflowStatsCompletion = {
  start?: string;
  tasks: number;
  usage: WorkflowUsageAmounts;
};

export type WorkflowStatsOption = { id: string; name: string };

export type WorkflowStats = {
  as_of: string;
  summary: {
    measure: WorkflowUsageMeasure;
    tasks: number;
    return_tasks: number;
    repeat: WorkflowUsageAmounts;
    completed: WorkflowStatsCompletion;
    excluded_completed: number;
    /** Tasks left out because their usage does not reconcile. */
    unreconciled_tasks?: number;
  };
  steps: WorkflowStatsStep[];
  unattributed?: WorkflowStatsStep;
  trend: WorkflowStatsCompletion[];
  options: {
    workflows: WorkflowStatsOption[];
    repositories: WorkflowStatsOption[];
    agent_profile_ids: string[];
    models: string[];
  };
};

export type WorkflowStatsTask = {
  task_id: string;
  title: string;
  measure: WorkflowUsageMeasure;
  visits: number;
};

export type WorkflowStatsTaskPage = {
  tasks: WorkflowStatsTask[];
  total: number;
  next_offset?: number;
};
