"use client";

import { useTranslation } from "react-i18next";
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
  AgentsToTest,
  ExtraInstructionsField,
  RepositoryChecklist,
  SetupAgentSelectField,
  WorkspaceSelectField,
} from "./start-setup-dialog-fields";

function SectionHeading({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="space-y-0.5">
      <div className="text-xs font-medium">{title}</div>
      <p className="text-[11px] text-muted-foreground">{hint}</p>
    </div>
  );
}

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
  return (
    <div className="min-h-0 space-y-4 overflow-y-auto px-4 py-4">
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
      <WorkspaceSelectField
        workspaces={workspaces}
        value={workspace.workspaceId}
        onChange={(next) => {
          model.setConfirmReplace(false);
          workspace.changeWorkspace(next);
        }}
      />
      <div className="space-y-2">
        <SectionHeading
          title={t("executors:environmentSetupRepositories")}
          hint={t("executors:environmentSetupRepositoriesHint")}
        />
        <RepositoryChecklist
          repositories={workspace.repositories}
          loading={workspace.repositoriesLoading}
          selected={workspace.selectedRepos}
          onToggle={workspace.toggleRepo}
          onBranchChange={workspace.setBranch}
        />
      </div>
      <SetupAgentSelectField
        options={options}
        value={agents.setupAgentId}
        onChange={agents.setSetupAgentId}
        credentialState={credentials.states[agents.setupAgentId]}
        profileId={profileId}
        onRetryCredentials={credentials.retry}
      />
      <div className="space-y-2">
        <SectionHeading
          title={t("executors:environmentSetupAgentsToTest")}
          hint={t("executors:environmentSetupAgentQuotaNotice")}
        />
        <AgentsToTest
          options={options}
          selected={agents.testAgents}
          states={credentials.states}
          profileId={profileId}
          onToggle={agents.toggleTestAgent}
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
      <ExtraInstructionsField value={agents.instructions} onChange={agents.setInstructions} />
      {model.error && (
        <div role="alert" className="rounded-md bg-destructive/10 p-2 text-xs text-destructive">
          {model.error}
        </div>
      )}
    </div>
  );
}
