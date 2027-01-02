"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import type {
  EnvironmentSetupRun,
  StartEnvironmentSetupRunRequest,
} from "@/lib/api/domains/environment-setup-api";
import {
  buildEnvironmentSetupAgentOptions,
  useAgentProfileOptions,
  useEnvironmentSetupWorkspaces,
} from "./environment-setup-options";
import { StartSetupDialogBody } from "./start-setup-dialog-body";
import { StartSetupDialogFooter } from "./start-setup-dialog-fields";
import { SettingsDialog } from "../settings-dialog";
import { SettingsOperationError } from "../settings-error";
import {
  useSetupDialogActions,
  useSetupDialogAgents,
  useSetupDialogWorkspace,
} from "./start-setup-dialog-hooks";
import { useAgentCredentialStates } from "./use-agent-credential-states";

type StartSetupDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  profileId: string;
  profileName: string;
  isSSH?: boolean;
  activeRun?: EnvironmentSetupRun;
  defaultWorkspaceId?: string | null;
  onStart: (input: StartEnvironmentSetupRunRequest) => Promise<unknown>;
  onCancelRun?: (runId: string) => Promise<unknown>;
};

export function StartSetupDialog({
  open,
  onOpenChange,
  profileId,
  profileName,
  isSSH = false,
  activeRun,
  defaultWorkspaceId,
  onStart,
  onCancelRun,
}: StartSetupDialogProps) {
  const { t } = useTranslation();
  const activeWorkspaceId = useOptionalAppStore((state) => state.workspaces.activeId, null);
  const workspaces = useEnvironmentSetupWorkspaces(open);
  const workspace = useSetupDialogWorkspace({
    open,
    workspaces,
    defaultWorkspaceId: defaultWorkspaceId ?? activeWorkspaceId,
  });
  const profiles = useAgentProfileOptions();
  const options = useMemo(
    () => buildEnvironmentSetupAgentOptions(profiles, workspace.workflowNames),
    [profiles, workspace.workflowNames],
  );
  const agents = useSetupDialogAgents({ open, options });
  const selectedIds = useMemo(
    () => [agents.setupAgentId, ...agents.testAgents].filter(Boolean),
    [agents.setupAgentId, agents.testAgents],
  );
  const credentials = useAgentCredentialStates(
    profileId,
    workspace.workspaceId || null,
    selectedIds,
    open,
  );
  const model = useSetupDialogActions({
    open,
    workspaceId: workspace.workspaceId,
    setupAgentId: agents.setupAgentId,
    testAgents: agents.testAgents,
    selectedRepos: workspace.selectedRepos,
    instructions: agents.instructions,
    credentialState: credentials.states[agents.setupAgentId],
    activeRun,
    onStart,
    onOpenChange,
    onCancelRun,
    t,
  });

  const title = t("executors:environmentSetupStartTitle", { profile: profileName });
  const description = t("executors:environmentSetupStartDescription");
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={title}
      description={description}
      contentTestId="environment-setup-start-dialog"
      bodyTestId="environment-setup-dialog-scroll-area"
      onSubmit={(event) => {
        event.preventDefault();
        void model.submit();
      }}
      error={
        model.error && (
          <SettingsOperationError
            title={t("executors:environmentSetupStartFailed")}
            cause={model.error}
          />
        )
      }
      footer={
        <StartSetupDialogFooter
          activeRun={activeRun}
          canSubmit={model.canSubmit}
          submitting={model.submitting}
          onCancel={() => onOpenChange(false)}
        />
      }
    >
      <StartSetupDialogBody
        activeRun={activeRun}
        isSSH={isSSH}
        options={options}
        workspaces={workspaces}
        profileId={profileId}
        profileName={profileName}
        workspace={workspace}
        agents={agents}
        credentials={credentials}
        model={model}
      />
    </SettingsDialog>
  );
}
