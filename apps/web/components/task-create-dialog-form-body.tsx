"use client";

import { memo, useId } from "react";
import Link from "@/components/routing/app-link";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { WorkflowSnapshotData } from "@/lib/state/slices/kanban/types";
import { WorkflowSelectorRow } from "@/components/workflow-selector-row";
import { AgentLogo } from "@/components/agent-logo";
import type {
  AgentCompatState,
  DialogFormBodyProps,
  DialogFormState,
  DialogPromptEnhance,
} from "@/components/task-create-dialog-types";
import type { useKeyboardShortcutHandler } from "@/hooks/use-keyboard-shortcut";
import { TaskFormInputs } from "@/components/task-create-dialog-selectors";
import { PromptResultRecovery } from "@/components/prompt-result-recovery";
import type { JiraTicket } from "@/lib/types/jira";
import type { LinearIssue } from "@/lib/types/linear";
import type { TaskCreateLaunchPreview } from "@/components/task-create-dialog-launch-preview";
import { RUNNER_INELIGIBLE_REASON_KEYS } from "@/components/task-create-dialog-helpers";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { useTranslation } from "react-i18next";
import type { ComboboxOption } from "@/components/combobox";
import { ExecutorRecoveryEstimateInfo } from "@/components/executor-recovery-estimate";
import { TaskCreateDialogAgentHostSetup } from "@/components/task-create-dialog-agent-host-setup";
import { isHostSetupAgent } from "@/lib/host-setup-agent";

type SelectorOption = {
  value: string;
  label: string;
  renderLabel: () => React.ReactNode;
};

type CreateEditSelectorsProps = {
  isTaskStarted: boolean;
  agentProfiles: AgentProfileOption[];
  agentProfilesLoading: boolean;
  agentProfileOptions: SelectorOption[];
  agentProfileId: string;
  effectiveAgentProfileId?: string;
  onAgentProfileChange: (value: string) => void;
  isCreatingSession: boolean;
  executorProfileOptions: ComboboxOption[];
  executorProfileId: string;
  onExecutorProfileChange: (value: string) => void;
  executorsLoading: boolean;
  AgentSelectorComponent: React.ComponentType<{
    options: SelectorOption[];
    value: string;
    onValueChange: (value: string) => void;
    disabled: boolean;
    placeholder: string;
    triggerId?: string;
    triggerClassName?: string;
    popoverPortal?: boolean;
  }>;
  ExecutorProfileSelectorComponent: React.ComponentType<{
    options: ComboboxOption[];
    value: string;
    onValueChange: (value: string) => void;
    disabled: boolean;
    placeholder: string;
    triggerClassName?: string;
    popoverPortal?: boolean;
  }>;
  workflowAgentLocked: boolean;
  agentCompatState: AgentCompatState;
  selectedAgentProfileName: string | null;
  effectiveWorkflowName: string | null;
  executorProfileName: string | null;
  /** Gates the executor-profile column independently of isTaskStarted. */
  runnerEditable: boolean;
  /** Presented instead of the selector when runnerEditable is false. */
  runnerIneligibleReason: string;
  selectedRepositories?: DialogFormState["repositories"];
  repositories?: DialogFormBodyProps["repositories"];
};

type AgentColumnProps = Pick<
  CreateEditSelectorsProps,
  | "agentProfiles"
  | "agentProfilesLoading"
  | "agentProfileOptions"
  | "agentProfileId"
  | "effectiveAgentProfileId"
  | "onAgentProfileChange"
  | "isCreatingSession"
  | "AgentSelectorComponent"
  | "workflowAgentLocked"
  | "agentCompatState"
  | "selectedAgentProfileName"
  | "effectiveWorkflowName"
  | "executorProfileName"
  | "executorProfileId"
  | "selectedRepositories"
  | "repositories"
>;

function credentialsHref(executorProfileId: string): string {
  return executorProfileId ? executorProfileSettingsPath(executorProfileId) : "/settings/executors";
}

function useExecutorTarget(executorProfileName: string | null): string {
  const { t } = useTranslation();
  return executorProfileName ? `“${executorProfileName}”` : t("task:thisExecutor");
}

function NoCompatibleAgentState({
  executorProfileName,
  executorProfileId,
}: {
  executorProfileName: string | null;
  executorProfileId: string;
}) {
  const { t } = useTranslation();
  const target = useExecutorTarget(executorProfileName);
  return (
    <div
      className="flex h-auto min-h-7 items-center justify-between gap-3 rounded-sm border border-input px-3 py-1.5 text-xs text-muted-foreground"
      data-testid="agent-profile-empty-state"
    >
      <span>{t("task:noCompatibleAgentProfilesFor", { target })}</span>
      <Link
        href={credentialsHref(executorProfileId)}
        className="shrink-0 cursor-pointer text-primary hover:underline"
      >
        {t("task:configureCredentials")}
      </Link>
    </div>
  );
}

/**
 * The selected agent is not configured on the executor while another agent
 * is. Under a workflow lock the note replaces the selector, because the
 * locked profile is not among the compatible options; otherwise it sits under
 * the selector until the automatic replacement lands.
 */
function IncompatibleAgentNote({
  workflowName,
  agentName,
  executorProfileName,
  executorProfileId,
}: {
  workflowName: string | null;
  agentName: string | null;
  executorProfileName: string | null;
  executorProfileId: string;
}) {
  const { t } = useTranslation();
  const target = useExecutorTarget(executorProfileName);
  const agent =
    agentName ??
    t(
      workflowName
        ? "task:selectedAgentProfileFallbackInline"
        : "task:selectedAgentProfileFallback",
    );
  const copy = workflowName
    ? t("task:workflowAgentNotConfiguredOnExecutor", { workflow: workflowName, agent, target })
    : t("task:agentNotConfiguredOnExecutor", { agent, target });
  const boxed = workflowName !== null;
  return (
    <div
      className={
        boxed
          ? "flex h-auto min-h-7 flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-sm border border-input px-3 py-1.5 text-xs text-muted-foreground"
          : "mt-1 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-[11px] text-muted-foreground"
      }
      data-testid="agent-profile-incompatible-note"
    >
      <span>{copy}</span>
      <Link
        href={credentialsHref(executorProfileId)}
        className="shrink-0 cursor-pointer text-primary hover:underline"
      >
        {t("task:configureCredentials")}
      </Link>
    </div>
  );
}

function UnavailableAgentNote({
  agentName,
  visible,
}: {
  agentName: string | null;
  visible: boolean;
}) {
  const { t } = useTranslation();
  if (!visible) return null;
  const agent = agentName ?? t("task:selectedAgentProfileFallback");
  return (
    <div
      className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted-foreground"
      data-testid="agent-profile-unavailable-note"
    >
      <span>{t("task:selectedAgentProfileUnavailable", { agent })}</span>
    </div>
  );
}

function agentColumnNotice(
  props: AgentColumnProps,
  t: ReturnType<typeof useTranslation>["t"],
): React.ReactNode | null {
  const { agentProfiles, agentProfilesLoading, agentCompatState, workflowAgentLocked } = props;
  if (agentProfiles.length === 0 && !agentProfilesLoading) {
    return (
      <div
        className="flex h-7 items-center justify-center gap-2 rounded-sm border border-input px-3 text-xs text-muted-foreground"
        data-testid="agent-profile-empty-state"
      >
        <span>{t("task:noAgentsFound")}</span>
        <Link href="/settings/agents" className="cursor-pointer text-primary hover:underline">
          {t("task:addAgent")}
        </Link>
      </div>
    );
  }
  const settled = !agentProfilesLoading;
  if (settled && agentCompatState === "none-compatible") {
    return (
      <NoCompatibleAgentState
        executorProfileName={props.executorProfileName}
        executorProfileId={props.executorProfileId}
      />
    );
  }
  if (settled && agentCompatState === "selected-incompatible" && workflowAgentLocked) {
    return (
      <IncompatibleAgentNote
        workflowName={props.effectiveWorkflowName ?? ""}
        agentName={props.selectedAgentProfileName}
        executorProfileName={props.executorProfileName}
        executorProfileId={props.executorProfileId}
      />
    );
  }
  return null;
}

function TaskHostSetupAction({
  triggerId,
  profile,
  agentProfileId,
  effectiveAgentProfileId,
  executorProfileId,
  selectedRepositories,
  repositories,
}: {
  triggerId: string;
  profile: AgentProfileOption | undefined;
  agentProfileId: string;
  effectiveAgentProfileId?: string;
  executorProfileId: string;
  selectedRepositories?: DialogFormState["repositories"];
  repositories?: DialogFormBodyProps["repositories"];
}) {
  if (!profile || !isHostSetupAgent(profile.agent_name)) return null;
  return (
    <TaskCreateDialogAgentHostSetup
      triggerId={triggerId}
      key={`${effectiveAgentProfileId || agentProfileId}:${executorProfileId}`}
      agentProfileId={effectiveAgentProfileId || agentProfileId}
      executorProfileId={executorProfileId}
      selectedRepositories={selectedRepositories}
      repositories={repositories}
    />
  );
}

function AgentColumn(props: AgentColumnProps) {
  const {
    agentProfiles,
    agentProfilesLoading,
    agentProfileOptions,
    agentProfileId,
    effectiveAgentProfileId,
    onAgentProfileChange,
    isCreatingSession,
    AgentSelectorComponent,
    workflowAgentLocked,
    agentCompatState,
    selectedAgentProfileName,
    executorProfileName,
    executorProfileId,
  } = props;
  const { t } = useTranslation();
  const triggerId = useId();
  const notice = agentColumnNotice(props, t);
  if (notice) return notice;

  const settled = !agentProfilesLoading;
  const setupProfile = agentProfiles.find(
    (profile) => profile.id === (effectiveAgentProfileId || agentProfileId),
  );
  const selectedIncompatible = settled && agentCompatState === "selected-incompatible";
  const selectedUnavailable = settled && agentCompatState === "selected-unavailable";
  const placeholder = agentProfilesLoading ? t("task:loadingAgents") : t("task:selectAgent");
  return (
    <>
      <AgentSelectorComponent
        triggerId={triggerId}
        options={agentProfileOptions}
        value={agentProfileId}
        onValueChange={onAgentProfileChange}
        placeholder={placeholder}
        disabled={agentProfilesLoading || isCreatingSession || workflowAgentLocked}
        popoverPortal
      />
      <TaskHostSetupAction
        triggerId={triggerId}
        profile={setupProfile}
        agentProfileId={agentProfileId}
        effectiveAgentProfileId={effectiveAgentProfileId}
        executorProfileId={executorProfileId}
        selectedRepositories={props.selectedRepositories}
        repositories={props.repositories}
      />
      {selectedIncompatible && (
        <IncompatibleAgentNote
          workflowName={null}
          agentName={selectedAgentProfileName}
          executorProfileName={executorProfileName}
          executorProfileId={executorProfileId}
        />
      )}
      <UnavailableAgentNote agentName={selectedAgentProfileName} visible={selectedUnavailable} />
      {workflowAgentLocked && (
        <p className="text-[11px] text-muted-foreground mt-1">{t("task:agentSetByWorkflow")}</p>
      )}
    </>
  );
}

function RunnerIneligibleNote({ reason }: { reason: string }) {
  const { t } = useTranslation();
  const key = RUNNER_INELIGIBLE_REASON_KEYS[reason] ?? "task:runnerReasonEvaluationUnavailable";
  return (
    <div
      className="flex h-auto min-h-7 items-center rounded-sm border border-input px-3 py-1.5 text-xs text-muted-foreground"
      data-testid="runner-ineligible-note"
    >
      <span>{t(key)}</span>
    </div>
  );
}

export const CreateEditSelectors = memo(function CreateEditSelectors(
  props: CreateEditSelectorsProps,
) {
  const { t } = useTranslation();
  const showAgentColumn = !props.isTaskStarted;
  const { executorProfileOptions, executorProfileId, onExecutorProfileChange, executorsLoading } =
    props;
  const { ExecutorProfileSelectorComponent, runnerEditable, runnerIneligibleReason } = props;
  const selectedOption = executorProfileOptions.find(
    (option) => option.value === executorProfileId,
  );

  // Branch + repo selection (and the FreshBranchToggle, which is per-task
  // branch strategy) live in the chip row above the description; this row
  // carries only agent and executor profile selectors.
  return (
    <div className="grid min-w-0 grid-cols-1 gap-4 sm:grid-cols-2">
      <div className="min-w-0">{showAgentColumn && <AgentColumn {...props} />}</div>
      <div className="min-w-0">
        {runnerEditable ? (
          <div className="flex min-w-0 items-center gap-1">
            <div className="min-w-0 flex-1">
              <ExecutorProfileSelectorComponent
                options={executorProfileOptions}
                value={executorProfileId}
                onValueChange={onExecutorProfileChange}
                placeholder={executorsLoading ? t("task:loadingProfiles") : t("task:selectProfile")}
                disabled={executorsLoading}
                popoverPortal
              />
            </div>
            {selectedOption?.recoveryEstimate && (
              <ExecutorRecoveryEstimateInfo estimate={selectedOption.recoveryEstimate} />
            )}
          </div>
        ) : (
          <RunnerIneligibleNote reason={runnerIneligibleReason} />
        )}
      </div>
    </div>
  );
});

type SessionSelectorsProps = {
  agentProfileOptions: SelectorOption[];
  agentProfileId: string;
  onAgentProfileChange: (value: string) => void;
  agentProfilesLoading: boolean;
  isCreatingSession: boolean;
  executorProfileOptions: ComboboxOption[];
  executorProfileId: string;
  onExecutorProfileChange: (value: string) => void;
  executorsLoading: boolean;
  AgentSelectorComponent: React.ComponentType<{
    options: SelectorOption[];
    value: string;
    onValueChange: (value: string) => void;
    disabled: boolean;
    placeholder: string;
    triggerClassName?: string;
    popoverPortal?: boolean;
  }>;
  ExecutorProfileSelectorComponent: React.ComponentType<{
    options: ComboboxOption[];
    value: string;
    onValueChange: (value: string) => void;
    disabled: boolean;
    placeholder: string;
    triggerClassName?: string;
    popoverPortal?: boolean;
  }>;
};

export const SessionSelectors = memo(function SessionSelectors({
  agentProfileOptions,
  agentProfileId,
  onAgentProfileChange,
  agentProfilesLoading,
  isCreatingSession,
  executorProfileOptions,
  executorProfileId,
  onExecutorProfileChange,
  executorsLoading,
  AgentSelectorComponent,
  ExecutorProfileSelectorComponent,
}: SessionSelectorsProps) {
  const { t } = useTranslation();
  const selectedOption = executorProfileOptions.find(
    (option) => option.value === executorProfileId,
  );
  return (
    <div className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">
      <AgentSelectorComponent
        options={agentProfileOptions}
        value={agentProfileId}
        onValueChange={onAgentProfileChange}
        placeholder={
          agentProfilesLoading ? t("task:loadingAgentProfiles") : t("task:selectAgentProfile")
        }
        disabled={agentProfilesLoading || isCreatingSession}
        popoverPortal
      />
      <div className="min-w-0">
        <div className="flex min-w-0 items-center gap-1">
          <div className="min-w-0 flex-1">
            <ExecutorProfileSelectorComponent
              options={executorProfileOptions}
              value={executorProfileId}
              onValueChange={onExecutorProfileChange}
              placeholder={executorsLoading ? t("task:loadingProfiles") : t("task:selectProfile")}
              disabled={executorsLoading || isCreatingSession}
              popoverPortal
            />
          </div>
          {selectedOption?.recoveryEstimate && (
            <ExecutorRecoveryEstimateInfo estimate={selectedOption.recoveryEstimate} />
          )}
        </div>
      </div>
    </div>
  );
});

type WorkflowSectionProps = {
  isCreateMode: boolean;
  isTaskStarted: boolean;
  compact?: boolean;
  workflows: Array<{
    id: string;
    name: string;
    agent_profile_id?: string;
    hidden?: boolean;
    [key: string]: unknown;
  }>;
  snapshots: Record<string, WorkflowSnapshotData>;
  previewWorkspaceId?: string | null;
  effectiveWorkflowId: string | null;
  onWorkflowChange: (value: string) => void;
  agentProfiles: AgentProfileOption[];
  launchPreview?: TaskCreateLaunchPreview | null;
  /**
   * When true the picker is hidden entirely. Used by feature wrappers
   * (Improve Kandev) where the workflow is enforced and the user must not be
   * able to switch to a different one. The wrapper is responsible for
   * surfacing the workflow elsewhere (e.g. a steps preview).
   */
  workflowLocked?: boolean;
};

function renderWorkflowSection({
  isCreateMode,
  isTaskStarted,
  workflows: allWorkflows,
  snapshots,
  previewWorkspaceId,
  effectiveWorkflowId,
  onWorkflowChange,
  agentProfiles,
  launchPreview,
  workflowLocked,
  compact,
}: WorkflowSectionProps) {
  // Hidden workflows (e.g. improve-kandev) are excluded from the picker; they
  // remain reachable via their dedicated entry point.
  const workflows = allWorkflows.filter((w) => !w.hidden);

  if (!isCreateMode || isTaskStarted) return null;
  if (workflowLocked) return null;

  if (!effectiveWorkflowId || workflows.length > 1) {
    return (
      <WorkflowSelectorRow
        workflows={workflows}
        snapshots={snapshots}
        previewWorkspaceId={previewWorkspaceId}
        selectedWorkflowId={effectiveWorkflowId ?? null}
        onWorkflowChange={onWorkflowChange}
        agentProfiles={agentProfiles}
        launchPreview={launchPreview}
        compact={compact}
      />
    );
  }

  // Single selected workflow — show agent override info if any overrides exist
  if (workflows.length === 1) {
    const singleWorkflow = workflows[0];
    if (!singleWorkflow) return null;
    const snapshot = snapshots[singleWorkflow.id];
    const workflowProfile = singleWorkflow.agent_profile_id
      ? agentProfiles.find((p) => p.id === singleWorkflow.agent_profile_id)
      : null;
    const stepsWithOverrides = (snapshot?.steps ?? [])
      .filter((s) => s.agent_profile_id)
      .map((s) => ({
        name: s.title,
        profile: agentProfiles.find((p) => p.id === s.agent_profile_id),
      }))
      .filter((s) => s.profile);
    if (!workflowProfile && stepsWithOverrides.length === 0) return null;
    return (
      <div
        className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
        data-testid="workflow-override-info"
      >
        {workflowProfile && (
          <span className="flex items-center gap-1">
            <AgentLogo agentName={workflowProfile.agent_name} size={14} className="shrink-0" />
            <span>{workflowProfile.label}</span>
          </span>
        )}
        {stepsWithOverrides.map((s) => (
          <span key={s.name} className="flex items-center gap-1">
            <span className="text-muted-foreground/50">{s.name}:</span>
            <AgentLogo agentName={s.profile!.agent_name} size={14} className="shrink-0" />
            <span>{s.profile!.label}</span>
          </span>
        ))}
      </div>
    );
  }

  return null;
}

export const WorkflowSection = memo(function WorkflowSection(workflowProps: WorkflowSectionProps) {
  if (!workflowProps.isCreateMode || workflowProps.isTaskStarted) return null;
  return renderWorkflowSection(workflowProps);
});

export type DialogPromptSectionProps = {
  isSessionMode: boolean;
  promptReferencesEnabled?: boolean;
  isTaskStarted: boolean;
  /** Keep the description read-only until canonical edit hydration resolves. */
  descriptionDisabled?: boolean;
  initialDescription: string;
  fs: DialogFormState;
  onPendingAttachmentUploadsChange?: (pending: boolean) => void;
  handleKeyDown: ReturnType<typeof useKeyboardShortcutHandler>;
  enhance?: DialogPromptEnhance;
  workspaceId?: string | null;
  onJiraImport?: (ticket: JiraTicket) => void;
  onLinearImport?: (issue: LinearIssue) => void;
  /** Extension slot rendered below the description textarea (e.g. log-capture toggle). */
  extraFormSlot?: React.ReactNode;
  /** Optional override for the description textarea placeholder. */
  descriptionPlaceholder?: string;
  /** Optional slot rendered above the description textarea (e.g. a tab toggle). */
  aboveDescriptionSlot?: React.ReactNode;
  launchPreview?: TaskCreateLaunchPreview | null;
  /**
   * Whether the description textarea should grab focus on mount. Defaults to
   * `!isTaskStarted`. Callers that render a task-name input above the
   * description should pass `false` so the name field wins focus.
   */
  autoFocusDescription?: boolean;
  /** Gives the phone task prompt a writing-sized viewport. */
  mobileWritingSpace?: boolean;
  /** Submits the form for a plugin composer action that finished producing text. */
  onComposerSubmit?: () => boolean | Promise<boolean>;
};

// importBindings collapses the optional Jira/Linear import callbacks into the
// shape TaskFormInputs expects, dropping integrations that aren't applicable
// (session mode, started tasks, or no callback wired). Keeps DialogPromptSection
// below the cyclomatic-complexity bar.
function importBindings<T>(
  enabled: boolean,
  workspaceId: string | null,
  onImport: ((value: T) => void) | undefined,
) {
  if (!enabled || !onImport) return undefined;
  return { workspaceId, disabled: false, onImport };
}

// eslint-disable-next-line complexity -- hydration lock and import bindings share one prompt section.
export function DialogPromptSection({
  isSessionMode,
  promptReferencesEnabled = false,
  isTaskStarted,
  descriptionDisabled = false,
  initialDescription,
  fs,
  onPendingAttachmentUploadsChange,
  handleKeyDown,
  enhance,
  workspaceId,
  onJiraImport,
  onLinearImport,
  extraFormSlot,
  descriptionPlaceholder,
  aboveDescriptionSlot,
  launchPreview,
  autoFocusDescription,
  mobileWritingSpace,
  onComposerSubmit,
}: DialogPromptSectionProps) {
  const importsEnabled = !isSessionMode && !isTaskStarted;
  const ws = workspaceId ?? null;
  const shouldAutoFocus = autoFocusDescription ?? !isTaskStarted;
  return (
    <>
      {aboveDescriptionSlot}
      <TaskFormInputs
        key={fs.openCycle}
        isSessionMode={isSessionMode}
        promptReferencesEnabled={promptReferencesEnabled}
        workspaceId={workspaceId}
        autoFocus={shouldAutoFocus}
        initialDescription={initialDescription}
        onDescriptionChange={fs.setHasDescription}
        onPendingAttachmentUploadsChange={onPendingAttachmentUploadsChange}
        onKeyDown={handleKeyDown}
        descriptionValueRef={fs.descriptionInputRef}
        disabled={isTaskStarted || descriptionDisabled}
        placeholder={descriptionPlaceholder}
        mobileWritingSpace={mobileWritingSpace}
        onEnhancePrompt={enhance?.onEnhance}
        isEnhancingPrompt={enhance?.isLoading}
        isUtilityConfigured={enhance?.isConfigured}
        launchPreview={launchPreview}
        jiraImport={importBindings(importsEnabled, ws, onJiraImport)}
        linearImport={importBindings(importsEnabled, ws, onLinearImport)}
        onComposerSubmit={onComposerSubmit}
      />
      <PromptResultRecovery
        pendingResult={enhance?.pendingResult ?? null}
        onApply={enhance?.onApplyPending ?? (() => undefined)}
        onCopy={enhance?.onCopyPending ?? (() => undefined)}
      />
      {extraFormSlot}
    </>
  );
}
