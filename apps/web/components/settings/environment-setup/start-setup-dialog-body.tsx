"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { cn } from "@/lib/utils";
import type { EnvironmentSetupRun } from "@/lib/api/domains/environment-setup-api";
import type { EnvironmentSetupAgentOption } from "./environment-setup-options";
import type {
  useSetupDialogActions,
  useSetupDialogAgents,
  useSetupDialogWorkspace,
  SetupWorkspaceOption,
} from "./start-setup-dialog-hooks";
import type { useAgentCredentialStates } from "./use-agent-credential-states";
import {
  ActiveSetupRunNotice,
  AgentsToTestField,
  ExtraInstructionsField,
  RepositoriesField,
  SetupAgentField,
  WorkspaceSelectField,
  useSetupAgentOptions,
} from "./start-setup-dialog-fields";

type WorkspaceState = ReturnType<typeof useSetupDialogWorkspace>;
type AgentsState = ReturnType<typeof useSetupDialogAgents>;
type ActionsState = ReturnType<typeof useSetupDialogActions>;
type CredentialsState = ReturnType<typeof useAgentCredentialStates>;

export function StartSetupDialogBody({
  activeRun,
  isSSH,
  options,
  workspaces,
  profileId,
  profileName,
  workspace,
  agents,
  credentials,
  model,
}: {
  activeRun?: EnvironmentSetupRun;
  isSSH: boolean;
  options: EnvironmentSetupAgentOption[];
  workspaces: SetupWorkspaceOption[];
  profileId: string;
  profileName: string;
  workspace: WorkspaceState;
  agents: AgentsState;
  credentials: CredentialsState;
  model: ActionsState;
}) {
  const { t } = useTranslation();
  const { profiles: agentProfiles, selectorOptions: agentOptions } = useSetupAgentOptions(options);
  return (
    <div
      className="min-h-0 space-y-5 overflow-y-auto px-5 py-5"
      data-testid="environment-setup-dialog-scroll-area"
    >
      {activeRun && (
        <ActiveSetupRunNotice
          activeRun={activeRun}
          profileName={profileName}
          submitting={model.submitting}
          confirmReplace={model.confirmReplace}
          onConfirmReplace={() => model.setConfirmReplace(true)}
          onCancelRun={() => void model.cancelActiveRun()}
        />
      )}
      <div className="space-y-5">
        <RepositoriesField
          repositories={workspace.repositories}
          loading={workspace.repositoriesLoading}
          selected={workspace.selectedRepos}
          onToggle={workspace.toggleRepo}
          onBranchChange={workspace.setBranch}
        />
        <SetupAgentField
          profiles={agentProfiles}
          disabled={agentOptions.length === 0}
          value={agents.setupAgentId}
          onChange={agents.setSetupAgentId}
          credentialState={credentials.states[agents.setupAgentId]}
          profileId={profileId}
          onRetryCredentials={credentials.retry}
        />
        <AgentsToTestField
          options={agentOptions}
          selected={agents.testAgents}
          states={credentials.states}
          profileId={profileId}
          onToggle={agents.toggleTestAgent}
          onRetryCredentials={credentials.retry}
        />
      </div>
      {isSSH && (
        <div
          className="rounded-md border border-amber-500/40 bg-amber-500/10 p-2.5 text-xs"
          data-testid="environment-setup-ssh-start-notice"
        >
          {t("executors:environmentSetupSshNotice")}
        </div>
      )}
      <SetupMoreOptions
        workspaces={workspaces}
        workspace={workspace}
        instructions={agents.instructions}
        onInstructionsChange={agents.setInstructions}
        model={model}
      />
      {model.error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {model.error}
        </div>
      )}
    </div>
  );
}

function SetupMoreOptions({
  workspaces,
  workspace,
  instructions,
  onInstructionsChange,
  model,
}: {
  workspaces: SetupWorkspaceOption[];
  workspace: WorkspaceState;
  instructions: string;
  onInstructionsChange: AgentsState["setInstructions"];
  model: ActionsState;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        className={controlSizingClassName(
          "standard",
          "inline-flex max-w-full cursor-pointer items-center gap-1.5 rounded-sm text-left text-xs text-muted-foreground hover:text-foreground",
        )}
        data-testid="environment-setup-more-options"
        onClick={() => setOpen((current) => !current)}
      >
        <IconChevronRight
          className={cn("size-3.5 shrink-0 transition-transform", open && "rotate-90")}
          aria-hidden="true"
        />
        <span className="truncate">
          {t(
            workspaces.length > 1
              ? "executors:environmentSetupMoreOptionsWithWorkspace"
              : "executors:environmentSetupMoreOptions",
          )}
        </span>
      </button>
      {open && (
        <div className="space-y-4 pt-2">
          {workspaces.length > 1 && (
            <WorkspaceSelectField
              workspaces={workspaces}
              value={workspace.workspaceId}
              onChange={(next) => {
                model.setConfirmReplace(false);
                workspace.changeWorkspace(next);
              }}
            />
          )}
          <ExtraInstructionsField value={instructions} onChange={onInstructionsChange} />
        </div>
      )}
    </div>
  );
}
