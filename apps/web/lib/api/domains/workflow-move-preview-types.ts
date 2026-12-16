/** Wire types of the workflow move preview response. */
export type WorkflowMovePreviewOutcome =
  | "reuse_current"
  | "reuse_other"
  | "create_new"
  | "no_session"
  | "unknown";
export type WorkflowMovePreviewApplicability = "planned" | "unchanged" | "skipped" | "unknown";
export type WorkflowMovePreviewSourceDisposition = "keep" | "park" | "complete" | "unknown";
export type WorkflowMovePreviewDispatch =
  | "prompt"
  | "no_prompt"
  | "deferred"
  | "no_session"
  | "unknown";

export type WorkflowMovePreviewModelValue = {
  id?: string;
  label?: string;
  known: boolean;
  mode?: string;
  config_options?: Record<string, string>;
};

/** A predicted On/Off setting; `known` is false when the preview cannot tell. */
/** A predicted On/Off setting; `reason` names a cause the step does not show. */
export type WorkflowMovePreviewToggle = { known: boolean; enabled: boolean; reason?: string };

/** What each step-settings control shows before the user overrides it. */
export type WorkflowMovePreviewDefaults = {
  profile_id?: string;
  model: WorkflowMovePreviewModelValue;
  plan_mode: WorkflowMovePreviewToggle;
  auto_start: WorkflowMovePreviewToggle;
};

export type WorkflowMovePreviewResponse = {
  task_id: string;
  workflow_step_id: string;
  source_session_id?: string;
  evaluated_at: string;
  outcome: WorkflowMovePreviewOutcome;
  recipient?: {
    session_id?: string;
    session_name?: string;
    profile_id?: string;
    profile_name?: string;
    agent_family?: string;
  };
  model: {
    before: WorkflowMovePreviewModelValue;
    after: WorkflowMovePreviewModelValue;
    before_source?: string;
    after_source?: string;
  };
  changes?: Array<{
    key: string;
    label: string;
    before?: string;
    after?: string;
    applicability: WorkflowMovePreviewApplicability;
  }>;
  context_reset: boolean;
  context_reset_state: WorkflowMovePreviewApplicability;
  source_disposition: WorkflowMovePreviewSourceDisposition;
  dispatch: WorkflowMovePreviewDispatch;
  plan_mode?: WorkflowMovePreviewToggle;
  defaults?: WorkflowMovePreviewDefaults;
  notices?: Array<{ code: string; params?: Record<string, string> }>;
};
