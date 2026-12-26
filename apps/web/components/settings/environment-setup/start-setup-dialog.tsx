"use client";

import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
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
  const workspaces = useEnvironmentSetupWorkspaces(open);
  const workspace = useSetupDialogWorkspace({ open, workspaces, defaultWorkspaceId });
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

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="bottom-0 top-auto left-0 right-0 grid max-h-[100dvh] h-[100dvh] w-full max-w-full translate-x-0 translate-y-0 grid-cols-[minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)_auto] gap-0 overflow-hidden rounded-none p-0 sm:bottom-auto sm:left-1/2 sm:top-1/2 sm:h-auto sm:max-h-[calc(100dvh-2rem)] sm:max-w-3xl sm:-translate-x-1/2 sm:-translate-y-1/2 sm:rounded-lg"
        data-testid="environment-setup-start-dialog"
      >
        <DialogHeader className="border-b px-4 py-3 text-left">
          <DialogTitle>
            {t("executors:environmentSetupStartTitle", { profile: profileName })}
          </DialogTitle>
          <DialogDescription>{t("executors:environmentSetupStartDescription")}</DialogDescription>
        </DialogHeader>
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
        <StartSetupDialogFooter
          activeRun={activeRun}
          canSubmit={model.canSubmit}
          submitting={model.submitting}
          onCancel={() => onOpenChange(false)}
          onStart={() => void model.submit()}
        />
      </DialogContent>
    </Dialog>
  );
}
