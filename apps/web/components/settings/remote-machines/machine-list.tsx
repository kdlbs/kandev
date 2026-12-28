"use client";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { SettingsActionConfirmation } from "../settings-action-confirmation";
import { SettingsGroup } from "../settings-group";
import type { RemoteMachine } from "@/lib/types/http-remote-machines";
import { machineActions, type RemoteMachineAction } from "@/lib/remote-machines/presentation";

type MachineListProps = {
  machines: readonly RemoteMachine[];
  workspaceNames: Record<string, string>;
  busyId: string | null;
  onAction: (machine: RemoteMachine, action: RemoteMachineAction) => void;
};

const ACTION_CLASS = "cursor-pointer max-md:w-full";

const STATE_BADGE: Record<RemoteMachine["state"], "default" | "secondary" | "outline"> = {
  pending: "default",
  online: "secondary",
  disconnected: "outline",
  denied: "outline",
  expired: "outline",
  revoked: "outline",
  ended: "outline",
};

export function RemoteMachineList({
  machines,
  workspaceNames,
  busyId,
  onAction,
}: MachineListProps) {
  const { t } = useTranslation();
  return (
    <SettingsGroup title={t("executors:remoteMachinesMachines")} contentClassName="divide-y">
      {machines.length === 0 && (
        <p className="p-4 text-sm text-muted-foreground">
          {t("executors:remoteMachinesNoMachines")}
        </p>
      )}
      {machines.map((machine) => (
        <MachineRow
          key={machine.id}
          machine={machine}
          workspaceName={workspaceNames[machine.workspace_id] ?? machine.workspace_id}
          busy={busyId === machine.id}
          onAction={(action) => onAction(machine, action)}
        />
      ))}
    </SettingsGroup>
  );
}

function MachineRow({
  machine,
  workspaceName,
  busy,
  onAction,
}: {
  machine: RemoteMachine;
  workspaceName: string;
  busy: boolean;
  onAction: (action: RemoteMachineAction) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex flex-col gap-3 p-4 md:flex-row md:items-center"
      data-testid={`remote-machine-${machine.id}`}
      data-state={machine.state}
    >
      <div className="min-w-0 flex-1 space-y-1 text-sm">
        <div className="flex items-start justify-between gap-2 md:justify-start">
          <code data-testid="remote-machine-fingerprint" className="min-w-0 break-all font-mono">
            {machine.fingerprint}
          </code>
          <Badge variant={STATE_BADGE[machine.state]} data-testid="remote-machine-state">
            {t(`executors:remoteMachinesState_${machine.state}`)}
          </Badge>
        </div>
        <p className="break-words text-muted-foreground">
          {machine.hostname} · {machine.os}/{machine.arch}
        </p>
        <p className="break-all text-muted-foreground">
          {machine.local_user} · {machine.project_dir}
        </p>
        <p className="break-words text-xs text-muted-foreground">
          {machine.link_label} · {workspaceName}
        </p>
      </div>
      <div className="flex flex-col gap-2 md:flex-row">
        {machineActions(machine.state).map((action) =>
          action === "revoke" ? (
            <SettingsActionConfirmation
              key={action}
              label={t("executors:remoteMachinesAction_revoke")}
              title={t("executors:remoteMachinesRevokeTitle")}
              description={t("executors:remoteMachinesRevokeDescription", {
                hostname: machine.hostname,
              })}
              target={machine.fingerprint}
              busy={busy}
              destructive
              className={ACTION_CLASS}
              testId="remote-machine-revoke"
              confirmTestId="remote-machine-revoke-confirm"
              onConfirm={async () => onAction(action)}
            />
          ) : (
            <Button
              key={action}
              variant={action === "approve" ? "default" : "outline"}
              disabled={busy}
              data-testid={`remote-machine-${action}`}
              className={settingsActionClassName(ACTION_CLASS)}
              onClick={() => onAction(action)}
            >
              {t(`executors:remoteMachinesAction_${action}`)}
            </Button>
          ),
        )}
      </div>
    </div>
  );
}
