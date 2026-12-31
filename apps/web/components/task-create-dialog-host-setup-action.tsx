import { TaskCreateDialogAgentSignIn } from "@/components/task-create-dialog-agent-sign-in";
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
  return (
    <div
      className={cn(
        "flex min-w-0 flex-col gap-1 md:flex-row md:flex-wrap md:items-center",
        className,
      )}
    >
      <SignInNotice
        triggerId={triggerId}
        profile={profile}
        agentProfileId={effectiveAgentProfileId || agentProfileId}
        executorProfileId={executorProfileId}
        selectedRepositories={selectedRepositories}
        repositories={repositories}
        executorHint={executorHint}
        executorSourceNotice={executorSourceNotice}
      />
    </div>
  );
}

/** Claude and Codex sign in from their host check; other agents from the capability probe. */
function SignInNotice({
  profile,
  ...props
}: Omit<TaskHostSetupActionProps, "effectiveAgentProfileId" | "className">) {
  if (!profile) {
    return (
      <TaskCreateDialogSupportingNotice
        executorHint={props.executorHint}
        executorSourceNotice={props.executorSourceNotice}
      />
    );
  }
  const key = `${props.agentProfileId}:${props.executorProfileId}`;
  if (isHostSetupAgent(profile.agent_name)) {
    return <TaskCreateDialogAgentHostSetup key={key} {...props} />;
  }
  return <TaskCreateDialogAgentSignIn key={key} agentName={profile.agent_name} {...props} />;
}
