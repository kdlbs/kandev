import { TaskCreateDialogAgentHostSetup } from "@/components/task-create-dialog-agent-host-setup";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { DialogFormBodyProps, DialogFormState } from "@/components/task-create-dialog-types";
import { isHostSetupAgent } from "@/lib/host-setup-agent";

export function TaskHostSetupAction({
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
