"use client";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "../settings-control";
import { SettingsGroup } from "../settings-group";
import type { RemoteMachine } from "@/lib/types/http-remote-machines";
import {
  machineActions,
  shortFingerprint,
  type RemoteMachineAction,
} from "@/lib/remote-machines/presentation";

type MachineListProps = {
  machines: readonly RemoteMachine[];
  workspaceNames: Record<string, string>;
  busyId: string | null;
  onAction: (machine: RemoteMachine, action: RemoteMachineAction) => void;
};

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
        <div className="flex items-center justify-between gap-2 md:justify-start">
          <span className="truncate font-mono" title={machine.fingerprint}>
            {shortFingerprint(machine.fingerprint)}
          </span>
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
        {machineActions(machine.state).map((action) => (
          <Button
            key={action}
            variant={action === "approve" ? "default" : "outline"}
            disabled={busy}
            data-testid={`remote-machine-${action}`}
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            onClick={() => onAction(action)}
          >
            {t(`executors:remoteMachinesAction_${action}`)}
          </Button>
        ))}
      </div>
    </div>
  );
}
