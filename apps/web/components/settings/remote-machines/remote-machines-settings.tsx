"use client";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Separator } from "@kandev/ui/separator";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useCanManageOrgConfig } from "@/hooks/domains/auth/use-can-manage-org-config";
import { useRemoteMachines } from "@/hooks/domains/settings/use-remote-machines";
import {
  closeRemoteMachineLink,
  decideRemoteMachine,
  dismissRemoteMachine,
} from "@/lib/api/domains/remote-machines-api";
import {
  remoteMachinesErrorKey,
  type RemoteMachineAction,
} from "@/lib/remote-machines/presentation";
import type { RemoteMachine, RemoteMachineLink } from "@/lib/types/http-remote-machines";
import { settingsActionClassName } from "../settings-control";
import { SettingsErrorText, SettingsPageHeader } from "../settings-typography";
import { RemoteMachineLinkList } from "./link-list";
import { RemoteMachineList } from "./machine-list";
import { NewLinkDialog } from "./new-link-dialog";

export function RemoteMachinesSettings() {
  const enabled = useFeature("remoteMachines");
  const canManage = useCanManageOrgConfig();
  const { t } = useTranslation();
  if (!enabled || !canManage) return <p>{t("executors:remoteMachinesUnavailable")}</p>;
  return <RemoteMachinesContent />;
}

function useWorkspaceNames(): Record<string, string> {
  const workspaces = useAppStore((state) => state.workspaces.items);
  return useMemo(
    () => Object.fromEntries(workspaces.map((workspace) => [workspace.id, workspace.name])),
    [workspaces],
  );
}

function useRemoteMachineMutations(refresh: () => Promise<void>) {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [errorKey, setErrorKey] = useState<string | null>(null);
  const run = async (id: string, request: () => Promise<unknown>) => {
    setBusyId(id);
    setErrorKey(null);
    try {
      await request();
    } catch (error) {
      setErrorKey(remoteMachinesErrorKey(error));
    } finally {
      setBusyId(null);
      await refresh();
    }
  };
  const onAction = (machine: RemoteMachine, action: RemoteMachineAction) =>
    void run(machine.id, () =>
      action === "dismiss"
        ? dismissRemoteMachine(machine.id)
        : decideRemoteMachine(machine.id, action),
    );
  const onClose = (link: RemoteMachineLink) =>
    void run(link.id, () => closeRemoteMachineLink(link.id));
  return { busyId, errorKey, onAction, onClose };
}

function RemoteMachinesContent() {
  const { t } = useTranslation();
  const { overview, errorKey, refresh } = useRemoteMachines(true);
  const mutations = useRemoteMachineMutations(refresh);
  const workspaceNames = useWorkspaceNames();
  const [dialogOpen, setDialogOpen] = useState(false);
  const shownError = mutations.errorKey ?? errorKey;
  return (
    <div className="space-y-8">
      <SettingsPageHeader
        title={t("executors:remoteMachinesTitle")}
        description={t("executors:remoteMachinesDescription")}
        actions={
          <Button
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            onClick={() => setDialogOpen(true)}
            data-testid="remote-machines-new-link"
          >
            <IconPlus aria-hidden className="size-4" />
            {t("executors:remoteMachinesNewLink")}
          </Button>
        }
      />
      <Separator />
      {shownError && <SettingsErrorText>{t(shownError)}</SettingsErrorText>}
      {!overview && !errorKey && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("executors:remoteMachinesLoading")}
        </p>
      )}
      {overview && (
        <>
          <RemoteMachineLinkList
            links={overview.links}
            workspaceNames={workspaceNames}
            busyId={mutations.busyId}
            onClose={mutations.onClose}
          />
          <RemoteMachineList
            machines={overview.machines}
            workspaceNames={workspaceNames}
            busyId={mutations.busyId}
            onAction={mutations.onAction}
          />
        </>
      )}
      <NewLinkDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        onCreated={() => void refresh()}
      />
    </div>
  );
}
