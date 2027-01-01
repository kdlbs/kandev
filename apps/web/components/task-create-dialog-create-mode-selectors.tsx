"use client";

import type { AgentProfileOption } from "@/lib/state/slices";
import type { ComboboxOption } from "@/components/combobox";
import type {
  AgentCompatState,
  DialogFormBodyProps,
  DialogFormState,
} from "@/components/task-create-dialog-types";
import { CreateEditSelectors } from "@/components/task-create-dialog-form-body";
import { AgentSelector, ExecutorProfileSelector } from "@/components/task-create-dialog-selectors";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";

type CreateModeSelectorsProps = {
  isTaskStarted: boolean;
  agentProfileOptions: ReturnType<typeof useAgentProfileOptions>;
  executorProfileOptions: ComboboxOption[];
  agentProfiles: AgentProfileOption[];
  agentProfilesLoading: boolean;
  executorsLoading: boolean;
  isCreatingSession: boolean;
  fs: DialogFormState;
  repositories: DialogFormBodyProps["repositories"];
  effectiveAgentProfileId: string;
  onAgentProfileChange: (v: string) => void;
  onExecutorProfileChange: (v: string) => void;
  workflowAgentLocked: boolean;
  agentTriggerId?: string;
  agentCompatState: AgentCompatState;
  selectedAgentProfileName: string | null;
  effectiveWorkflowName: string | null;
  executorProfileName: string | null;
  runnerEditable: boolean;
  runnerIneligibleReason: string;
};

/**
 * Create/edit-mode form body section: agent + executor profile selectors.
 * Repo, branch and fresh-branch toggle live in the chip row above the
 * description (RepoChipsRow).
 */
export function CreateModeSelectors(props: CreateModeSelectorsProps) {
  return (
    <CreateEditSelectors
      isTaskStarted={props.isTaskStarted}
      agentProfiles={props.agentProfiles}
      agentProfilesLoading={props.agentProfilesLoading}
      agentProfileOptions={props.agentProfileOptions}
      agentProfileId={props.fs.agentProfileId}
      effectiveAgentProfileId={props.effectiveAgentProfileId}
      onAgentProfileChange={props.onAgentProfileChange}
      isCreatingSession={props.isCreatingSession}
      executorProfileOptions={props.executorProfileOptions}
      executorProfileId={props.fs.executorProfileId}
      onExecutorProfileChange={props.onExecutorProfileChange}
      executorsLoading={props.executorsLoading}
      workflowAgentLocked={props.workflowAgentLocked}
      agentTriggerId={props.agentTriggerId}
      agentCompatState={props.agentCompatState}
      selectedAgentProfileName={props.selectedAgentProfileName}
      effectiveWorkflowName={props.effectiveWorkflowName}
      executorProfileName={props.executorProfileName}
      runnerEditable={props.runnerEditable}
      runnerIneligibleReason={props.runnerIneligibleReason}
      selectedRepositories={props.fs.noRepository ? [] : props.fs.repositories}
      repositories={props.repositories}
      AgentSelectorComponent={AgentSelector}
      ExecutorProfileSelectorComponent={ExecutorProfileSelector}
    />
  );
}
