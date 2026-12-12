import { createRepositoryAction } from "@/app/actions/workspaces";
import type {
  CreateAutomationRequest,
  Automation,
  AutomationMCPSelection,
  AutomationRepository,
  AutomationPluginToolSelection,
  PersonalCredentialBindingInput,
  ContinuationPolicy,
  PRContinuationSettings,
  PREndAction,
  ManagedConversationDestination,
  RepositoryMode,
  RetryPolicy,
  TaskMode,
  TriggerType,
  UpdateAutomationRequest,
} from "@/lib/types/automation";
import { defaultWorktreeBranchTemplate } from "@/lib/worktree-branch-template";
import {
  normalizeRepositorySelections,
  type RepositorySelection,
} from "./automation-repository-selection";

// Managed conversations do not expose retry policy controls. Keep their wire
// value canonical even when an older saved record hydrates an enabled policy.
export const DEFAULT_RETRY_POLICY: RetryPolicy = {
  mode: "disabled",
  max_retries: "0",
  delay_seconds: "0",
  backoff: "fixed",
  history_mode: "attempts",
};
// Shared form state and pending trigger types keep the editor and save handler
// aligned while keeping automation-editor.tsx under its file-length limit.

export type FormState = {
  mcpSelection?: AutomationMCPSelection | null;
  mcpSelectionRevision?: number;
  name: string;
  description: string;
  workflowId: string;
  workflowStepId: string;
  parentTaskId: string;
  agentProfileId: string;
  executorProfileId: string;
  taskMode: TaskMode;
  managedDestination?: ManagedConversationDestination;
  repositoryMode: RepositoryMode;
  repositorySelections: RepositorySelection[];
  prompt: string;
  taskTitleTemplate: string;
  enabled: boolean;
  maxConcurrentRuns: number;
  continuationPolicy: ContinuationPolicy;
  followUpPrompt: string;
  prContinuationStepId: string;
  prMergedAction: PREndAction;
  prClosedAction: PREndAction;
  retryPolicy: RetryPolicy;
  pluginTools: AutomationPluginToolSelection[];
  personalCredentialBindings: PersonalCredentialBindingInput[];
};

/** Canonical form for comparing two approvals without tool-order noise. */
export function canonicalPluginTools(
  selection: AutomationPluginToolSelection[],
): AutomationPluginToolSelection[] {
  return selection
    .map((entry) => ({
      ...entry,
      tool_names: [...entry.tool_names].sort(),
    }))
    .sort((left, right) => left.plugin_id.localeCompare(right.plugin_id));
}

export function retryPolicyAfterModeChange(
  policy: RetryPolicy,
  mode: RetryPolicy["mode"],
): RetryPolicy {
  const maxRetries = Number(policy.max_retries);
  return {
    ...policy,
    mode,
    ...(mode === "finite" && (!Number.isSafeInteger(maxRetries) || maxRetries < 1)
      ? { max_retries: "1" }
      : {}),
  };
}

export function normalizeRetryPolicyForTaskMode(
  taskMode: TaskMode,
  policy: RetryPolicy,
): RetryPolicy {
  return taskMode === "managed_conversation" ? DEFAULT_RETRY_POLICY : policy;
}

export type PendingTrigger = {
  tempId: string;
  type: TriggerType;
  config: Record<string, unknown>;
  enabled: boolean;
};

// ResolvedRepositories bundles the save-time output of resolving an ordered
// RepositorySelection[]: `ids` is the compact repository_ids payload (in
// order, "none"/empty entries dropped), `selections` is the 1:1-with-input
// list promoted from "discovered" to "registered" wherever a repository was
// newly created — the form re-adopts this so a second save doesn't
// re-register the same local path.
export type ResolvedRepositories = {
  ids: string[];
  repositories: AutomationRepository[];
  selections: RepositorySelection[];
};

// resolveRepositoryIds turns each RepositorySelection into a concrete
// repository_id, in order, registering any discovered local repo with the
// workspace first when needed. The positional zip against `selections`
// happens BEFORE filtering out empty ("none") entries, so promotion always
// lines up with the original array — only the returned `ids` list is
// compacted for the wire payload.
export async function resolveRepositoryIds(
  workspaceId: string,
  selections: RepositorySelection[],
): Promise<ResolvedRepositories> {
  const resolvedIds = await Promise.all(
    selections.map((selection) => resolveOneRepositoryId(workspaceId, selection)),
  );
  const promoted = selections.map((selection, i) =>
    selection.kind === "discovered" && resolvedIds[i]
      ? ({
          kind: "registered",
          id: resolvedIds[i],
          key: selection.key,
          branch: selection.branch || selection.defaultBranch,
        } as const)
      : selection,
  );
  const repositories = resolvedIds.flatMap((repositoryId, index) => {
    if (!repositoryId) return [];
    const selection = selections[index];
    const baseBranch =
      selection?.branch || (selection?.kind === "discovered" ? selection.defaultBranch : "");
    return [{ repository_id: repositoryId, base_branch: baseBranch }];
  });
  return {
    ids: repositories.map((repository) => repository.repository_id),
    repositories,
    selections: promoted,
  };
}

// resolveNormalizedRepositoryIds is the save-boundary entry point used by
// useSaveHandler (automation-editor.tsx). It enforces the single-repository
// invariant (see normalizeRepositorySelections) before resolving, so a form
// that had 2+ repos selected under a compatible executor, then switched to
// an incompatible executor without touching the picker, can't send stale
// repository entries. Only the first survives. Kept as a named function (not
// inlined at the call site) deliberately: it's the test seam this module's
// unit tests exercise directly, without needing a full AutomationEditor
// render harness.
export async function resolveNormalizedRepositoryIds(
  workspaceId: string,
  selections: RepositorySelection[],
  mode: { supportsMultiRepo: boolean },
): Promise<ResolvedRepositories> {
  return resolveRepositoryIds(workspaceId, normalizeRepositorySelections(selections, mode));
}

export async function resolveRepositoryIdsForMode(
  workspaceId: string,
  selections: RepositorySelection[],
  repositoryMode: RepositoryMode,
  mode: { supportsMultiRepo: boolean },
): Promise<ResolvedRepositories> {
  if (repositoryMode !== "selected") {
    return { ids: [], repositories: [], selections: [] };
  }
  return resolveNormalizedRepositoryIds(workspaceId, selections, mode);
}

async function resolveOneRepositoryId(
  workspaceId: string,
  selection: RepositorySelection,
): Promise<string> {
  if (selection.kind === "none") return "";
  if (selection.kind === "registered") return selection.id;
  const created = await createRepositoryAction({
    workspace_id: workspaceId,
    name: selection.name,
    source_type: "local",
    local_path: selection.path,
    provider: "",
    provider_repo_id: "",
    provider_owner: "",
    provider_name: "",
    default_branch: selection.defaultBranch,
    worktree_branch_prefix: "feature/",
    worktree_branch_template: defaultWorktreeBranchTemplate,
    pull_before_worktree: true,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
  });
  return created.id;
}

// The save boundary carries decimal strings without number coercion.
/**
 * Build a creation request with MCP choices only for automation modes that accept native selections.
 */
export function buildCreatePayload(
  workspaceId: string,
  form: FormState,
  repositories: AutomationRepository[],
  pending: PendingTrigger[],
): CreateAutomationRequest {
  // i18n-exempt: persisted automation name. See the comment below.
  return {
    workspace_id: workspaceId,
    name: form.name || "New Automation",
    description: form.description,
    workflow_id: savedWorkflowId(form),
    workflow_step_id: "",
    parent_task_id: form.parentTaskId,
    agent_profile_id: form.agentProfileId,
    executor_profile_id: form.executorProfileId,
    task_mode: form.taskMode,
    managed_destination:
      form.taskMode === "managed_conversation" ? form.managedDestination : undefined,
    repository_mode: repositories.length > 0 ? "selected" : "none",
    repository_ids: repositories.map((repository) => repository.repository_id),
    repositories,
    prompt: form.prompt,
    task_title_template: form.taskTitleTemplate,
    enabled: form.enabled,
    max_concurrent_runs: form.maxConcurrentRuns,
    continuation_policy: savedContinuationPolicy(form),
    ...prContinuationPayload(form),
    triggers: pending.map((trigger) => ({
      type: trigger.type,
      config: trigger.config,
      enabled: trigger.enabled,
    })),
    retry_policy: normalizeRetryPolicyForTaskMode(form.taskMode, form.retryPolicy),
    plugin_tools: form.taskMode === "automation_run" ? form.pluginTools : [],
    ...(form.personalCredentialBindings.length > 0
      ? {
          personal_credential_bindings: canonicalPersonalCredentialBindings(
            form.personalCredentialBindings,
          ),
        }
      : {}),
    ...(form.taskMode !== "managed_conversation" && form.mcpSelection
      ? { mcp_selection: form.mcpSelection }
      : {}),
  };
}

export type BuildUpdatePayloadOptions = {
  pluginTools?: AutomationPluginToolSelection[];
  mcpSelection?: AutomationMCPSelection;
  modeChanged?: boolean;
  personalCredentialBindings?: PersonalCredentialBindingInput[];
};

/** Build an update without overwriting omitted grants or untouched bindings. */
export function buildUpdatePayload(
  form: FormState,
  repositories: AutomationRepository[],
  options: BuildUpdatePayloadOptions = {},
): UpdateAutomationRequest {
  const { pluginTools, mcpSelection, modeChanged = false, personalCredentialBindings } = options;
  return {
    ...(mcpSelection && form.taskMode !== "managed_conversation"
      ? {
          mcp_selection: mcpSelection,
        }
      : {}),
    ...((mcpSelection && form.taskMode !== "managed_conversation") || modeChanged
      ? { expected_mcp_selection_revision: form.mcpSelectionRevision ?? 0 }
      : {}),
    name: form.name,
    description: form.description,
    workflow_id: savedWorkflowId(form),
    workflow_step_id: "",
    parent_task_id: form.parentTaskId,
    agent_profile_id: form.agentProfileId,
    executor_profile_id: form.executorProfileId,
    task_mode: form.taskMode,
    managed_destination:
      form.taskMode === "managed_conversation" ? form.managedDestination : undefined,
    repository_mode: repositories.length > 0 ? "selected" : "none",
    repository_ids: repositories.map((repository) => repository.repository_id),
    repositories,
    prompt: form.prompt,
    task_title_template: form.taskTitleTemplate,
    enabled: form.enabled,
    max_concurrent_runs: form.maxConcurrentRuns,
    continuation_policy: savedContinuationPolicy(form),
    ...prContinuationPayload(form),
    retry_policy: normalizeRetryPolicyForTaskMode(form.taskMode, form.retryPolicy),
    ...(pluginTools !== undefined
      ? { plugin_tools: form.taskMode === "automation_run" ? pluginTools : [] }
      : {}),
    ...(personalCredentialBindings !== undefined
      ? {
          personal_credential_bindings: canonicalPersonalCredentialBindings(
            personalCredentialBindings,
          ),
        }
      : {}),
  };
}

/** A managed conversation runs in the plugin's session: it has no workflow. */
function savedWorkflowId(form: FormState): string {
  return form.taskMode === "managed_conversation" ? "" : form.workflowId;
}

/** A managed conversation has no repeat-run choice, so a hidden one never saves. */
function savedContinuationPolicy(form: FormState): ContinuationPolicy {
  return form.taskMode === "managed_conversation" ? "new_task" : form.continuationPolicy;
}

/**
 * Per-PR options for the save boundary. Options that do not apply to the
 * selected policy or target are sent empty so a stale draft never saves them.
 */
export function prContinuationPayload(form: FormState): PRContinuationSettings {
  const perPR = savedContinuationPolicy(form) === "reuse_per_pr";
  return {
    follow_up_prompt: perPR ? form.followUpPrompt : "",
    pr_continuation_step_id:
      perPR && form.taskMode === "normal_task" ? form.prContinuationStepId : "",
    pr_merged_action: perPR ? form.prMergedAction : "keep",
    pr_closed_action: perPR ? form.prClosedAction : "keep",
  };
}

function canonicalPersonalCredentialBindings(bindings: PersonalCredentialBindingInput[]) {
  return [...bindings]
    .map((binding) => ({ ...binding }))
    .sort((left, right) =>
      `${left.profile_id}\u0000${left.key}`.localeCompare(`${right.profile_id}\u0000${right.key}`),
    );
}

export function personalBindingsForUpdate(form: FormState, saved: FormState) {
  const current = canonicalPersonalCredentialBindings(form.personalCredentialBindings);
  const previous = canonicalPersonalCredentialBindings(saved.personalCredentialBindings);
  return JSON.stringify(current) === JSON.stringify(previous) ? undefined : current;
}

export function buildWebhookUrl(automationId: string): string {
  if (typeof window === "undefined") return `/api/v1/automations/webhook/${automationId}`;
  return `${window.location.origin}/api/v1/automations/webhook/${automationId}`;
}

export type CreatedWebhookDetails = { url: string; secret: string };

/**
 * Compare selections independently of package order and definition order without mutating the draft.
 */
export function canonicalMCPSelection(selection: AutomationMCPSelection | null | undefined) {
  return selection
    ? {
        builtin_packages: [...selection.builtin_packages].sort(),
        definition_ids: [...selection.definition_ids].sort(),
      }
    : null;
}

/**
 * Submit a selection only when its values or task mode differ from the saved draft.
 */
export function mcpSelectionForUpdate(form: FormState, saved: FormState) {
  if (form.taskMode !== saved.taskMode) return form.mcpSelection ?? undefined;
  if (
    JSON.stringify(canonicalMCPSelection(form.mcpSelection)) ===
    JSON.stringify(canonicalMCPSelection(saved.mcpSelection))
  )
    return undefined;
  return form.mcpSelection ?? undefined;
}
/**
 * Use the server's accepted selection and revision while preserving the draft's other fields.
 */
export function withSavedMCPSelection(form: FormState, saved: Automation): FormState {
  return {
    ...form,
    mcpSelection: saved.mcp_selection,
    mcpSelectionRevision: saved.mcp_selection_revision ?? form.mcpSelectionRevision ?? 0,
  };
}

export function automationDraftRevision(form: FormState): string {
  const { mcpSelectionRevision: _serverRevision, ...draft } = form;
  return JSON.stringify({ ...draft, mcpSelection: canonicalMCPSelection(draft.mcpSelection) });
}

/**
 * Preserve newer local choices when an older save completes, but advance their revision for the next
 * save.
 */
export function reconcileSavedMCPSelection(
  current: FormState,
  submitted: FormState,
  saved: Automation,
): FormState {
  const unchanged =
    current.taskMode === submitted.taskMode &&
    JSON.stringify(canonicalMCPSelection(current.mcpSelection)) ===
      JSON.stringify(canonicalMCPSelection(submitted.mcpSelection));
  if (unchanged) return withSavedMCPSelection(current, saved);
  return {
    ...current,
    mcpSelectionRevision: saved.mcp_selection_revision ?? current.mcpSelectionRevision,
  };
}
