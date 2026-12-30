import { memo } from "react";
import { AgentLogo } from "@/components/agent-logo";
import { WorkflowSelectorRow } from "@/components/workflow-selector-row";
import type { WorkflowSnapshotData } from "@/lib/state/slices/kanban/types";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { TaskCreateLaunchPreview } from "@/components/task-create-dialog-launch-preview";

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
  const workflows = allWorkflows.filter((workflow) => !workflow.hidden);

  if (!isCreateMode || isTaskStarted || workflowLocked) return null;
  if (!effectiveWorkflowId || workflows.length > 1) {
    return (
      <WorkflowSelectorRow
        workflows={workflows}
        snapshots={snapshots}
        previewWorkspaceId={previewWorkspaceId}
        selectedWorkflowId={effectiveWorkflowId}
        onWorkflowChange={onWorkflowChange}
        agentProfiles={agentProfiles}
        launchPreview={launchPreview}
        compact={compact}
      />
    );
  }

  const singleWorkflow = workflows[0];
  if (!singleWorkflow) return null;
  const snapshot = snapshots[singleWorkflow.id];
  const workflowProfile = singleWorkflow.agent_profile_id
    ? agentProfiles.find((profile) => profile.id === singleWorkflow.agent_profile_id)
    : null;
  const stepsWithOverrides = (snapshot?.steps ?? [])
    .filter((step) => step.agent_profile_id)
    .map((step) => ({
      name: step.title,
      profile: agentProfiles.find((profile) => profile.id === step.agent_profile_id),
    }))
    .filter((step) => step.profile);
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
      {stepsWithOverrides.map((step) => (
        <span key={step.name} className="flex items-center gap-1">
          <span className="text-muted-foreground/50">{step.name}:</span>
          <AgentLogo agentName={step.profile!.agent_name} size={14} className="shrink-0" />
          <span>{step.profile!.label}</span>
        </span>
      ))}
    </div>
  );
}

export const WorkflowSection = memo(function WorkflowSection(props: WorkflowSectionProps) {
  if (!props.isCreateMode || props.isTaskStarted) return null;
  return renderWorkflowSection(props);
});
