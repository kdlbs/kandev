import { TaskCreateDialogAgentHostSetup } from "@/components/task-create-dialog-agent-host-setup";
import { TaskCreateDialogSupportingNotice } from "@/components/task-create-dialog-supporting-notice";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { DialogFormBodyProps, DialogFormState } from "@/components/task-create-dialog-types";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { cn } from "@/lib/utils";

export type TaskHostSetupActionProps = {
  triggerId: string;
  profile: AgentProfileOption | undefined;
  agentProfileId: string;
  effectiveAgentProfileId?: string;
  executorProfileId: string;
  selectedRepositories?: DialogFormState["repositories"];
  repositories?: DialogFormBodyProps["repositories"];
  executorHint?: string | null;
  executorSourceNotice?: string | null;
  className?: string;
};

export function TaskHostSetupAction({
  triggerId,
  profile,
  agentProfileId,
  effectiveAgentProfileId,
  executorProfileId,
  selectedRepositories,
  repositories,
  executorHint,
  executorSourceNotice,
  className,
}: TaskHostSetupActionProps) {
  const hostProfile = profile && isHostSetupAgent(profile.agent_name) ? profile : undefined;
  return (
    <div className={cn("flex min-w-0 flex-col gap-1", className)}>
      {hostProfile ? (
        <TaskCreateDialogAgentHostSetup
          triggerId={triggerId}
          key={`${effectiveAgentProfileId || agentProfileId}:${executorProfileId}`}
          agentProfileId={effectiveAgentProfileId || agentProfileId}
          executorProfileId={executorProfileId}
          selectedRepositories={selectedRepositories}
          repositories={repositories}
          executorHint={executorHint}
          executorSourceNotice={executorSourceNotice}
        />
      ) : (
        <TaskCreateDialogSupportingNotice
          executorHint={executorHint}
          executorSourceNotice={executorSourceNotice}
        />
      )}
    </div>
  );
}
