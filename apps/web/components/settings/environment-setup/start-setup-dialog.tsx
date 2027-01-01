"use client";

import { useMemo } from "react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@kandev/ui/drawer";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { IconX } from "@tabler/icons-react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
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
  const { isMobile } = useResponsiveBreakpoint();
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

  const title = t("executors:environmentSetupStartTitle", { profile: profileName });
  const description = t("executors:environmentSetupStartDescription");
  const content = (
    <>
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
    </>
  );

  return (
    <StartSetupDialogSurface
      open={open}
      onOpenChange={onOpenChange}
      isMobile={isMobile}
      title={title}
      description={description}
      closeLabel={t("common:close")}
      content={content}
    />
  );
}

function StartSetupDialogSurface({
  open,
  onOpenChange,
  isMobile,
  title,
  description,
  closeLabel,
  content,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isMobile: boolean;
  title: string;
  description: string;
  closeLabel: string;
  content: ReactNode;
}) {
  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange}>
        <DrawerContent
          className="grid grid-cols-[minmax(0,1fr)] grid-rows-[auto_auto_minmax(0,1fr)_auto] overflow-hidden p-0 before:inset-0 before:rounded-none data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:h-[100dvh] data-[vaul-drawer-direction=bottom]:max-h-[100dvh]"
          data-testid="environment-setup-start-dialog"
        >
          <DrawerHeader className="flex-row items-start gap-3 border-b px-5 py-3 group-data-[vaul-drawer-direction=bottom]/drawer-content:text-left">
            <div className="min-w-0 flex-1 space-y-1 pt-2">
              <DrawerTitle className="text-base">{title}</DrawerTitle>
              <DrawerDescription>{description}</DrawerDescription>
            </div>
            <DrawerClose asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className={controlSizingClassName("icon", "-mr-3 shrink-0")}
                aria-label={closeLabel}
              >
                <IconX className="size-4" aria-hidden="true" />
              </Button>
            </DrawerClose>
          </DrawerHeader>
          {content}
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="grid max-h-[calc(100dvh-2rem)] grid-cols-[minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)_auto] gap-0 overflow-hidden p-0 sm:max-w-xl"
        data-testid="environment-setup-start-dialog"
      >
        <DialogHeader className="border-b px-5 py-4 text-left">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {content}
      </DialogContent>
    </Dialog>
  );
}
