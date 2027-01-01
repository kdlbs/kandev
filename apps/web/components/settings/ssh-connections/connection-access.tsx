"use client";
import { useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { SSHRoute, SSHObservation } from "@/lib/types/http-ssh-connections";
import type { SSHManager } from "@/hooks/domains/settings/use-ssh-connections";
import { SettingsGroup, SettingsRow } from "../settings-group";
import { settingsActionClassName } from "../settings-control";
import {
  canVerifyOnFirstUse,
  connectionEndpoint,
  connectionState,
} from "./connection-presentation";
import { ConnectionAccessLayout } from "./connection-access-layout";
import { ConnectionTrust } from "./connection-trust";
import { EnrollmentPanel } from "./enrollment-panel";
import { InstallationSurface } from "./installation-surface";

type AccessProps = {
  route: SSHRoute;
  manager: SSHManager;
  onBastion?: () => void;
  onNewConnection?: () => void;
  onSetupChecks?: () => void;
  setupChecks?: ReactNode;
};

export function ConnectionAccess({
  route,
  manager,
  onBastion,
  onNewConnection,
  onSetupChecks,
  setupChecks,
}: AccessProps) {
  const [observation, setObservation] = useState<SSHObservation | null>(null);
  const [installationStamp, setInstallationStamp] = useState<string | null>(null);
  const identity = manager.identities.find((item) => item.id === route.destination.identity_id);
  const latest =
    route.latest_enrollment?.stamp === route.stamp ? route.latest_enrollment : undefined;
  const canInstall = Boolean(identity?.public_key && route.destination.fingerprint);
  const installControl = `ssh-install-${route.destination.id}`;
  const focusReturn = useRef(installControl);
  const access = useRef<HTMLDivElement>(null);
  const close = (focusId: string) => {
    focusReturn.current = focusId;
    setInstallationStamp(null);
  };
  const id = route.destination.id;
  const repairReason = route.destination.repair_reason;
  const missingDetails = needsConnectionDetails(route, manager);
  const setupRequired = missingDetails || needsBastionSetup(route, manager);
  const enrollment = installationStamp === route.stamp && canInstall && !setupRequired && (
    <InstallationSurface
      account={connectionEndpoint(route.destination)}
      onClose={() => close(installControl)}
      onRestoreFocus={() => {
        if (access.current) document.getElementById(focusReturn.current)?.focus();
      }}
    >
      <EnrollmentPanel
        route={route}
        manager={manager}
        onTestAccess={() => {
          if (manager.busy) return;
          close(`ssh-test-${id}`);
          void manager.test(route).catch(() => undefined);
        }}
      />
    </InstallationSurface>
  );
  return (
    <div ref={access} className="space-y-6">
      {setupRequired ? (
        <ConnectionAccessLayout checks={setupChecks}>
          <AccessPrerequisite
            missingDetails={missingDetails}
            onBastion={onBastion}
            bastion={route.bastion}
            repairReason={repairReason}
            imported={canVerifyOnFirstUse(route)}
          />
        </ConnectionAccessLayout>
      ) : (
        <ConnectionTrust
          route={route}
          manager={manager}
          observation={observation}
          setObservation={setObservation}
          latest={identity?.public_key ? latest : undefined}
          setupChecks={setupChecks}
          onInstall={canInstall ? () => setInstallationStamp(route.stamp) : undefined}
          onNewConnection={onNewConnection}
          onSetupChecks={onSetupChecks}
        />
      )}
      {enrollment}
    </div>
  );
}

function AccessPrerequisite({
  missingDetails,
  onBastion,
  bastion,
  repairReason,
  imported,
}: Pick<AccessProps, "onBastion"> & {
  missingDetails: boolean;
  bastion?: SSHRoute["bastion"];
  repairReason?: string;
  imported: boolean;
}) {
  const { t } = useTranslation();
  let description = t("settings:sshManager.errors.ssh_bastion_not_ready");
  if (imported) description = t("settings:sshManager.binding.imported");
  if (missingDetails) description = t("settings:sshManager.ui.setupDetails");
  return (
    <SettingsGroup title={t("settings:sshManager.ui.setupAccess")}>
      <SettingsRow
        label={t(
          missingDetails ? "settings:sshManager.experience.details" : "settings:sshManager.bastion",
        )}
        description={
          <span className="space-y-1">
            {!missingDetails && bastion && (
              <span className="block break-all">{connectionEndpoint(bastion)}</span>
            )}
            <span className="block">
              {repairReason
                ? t(`settings:sshManager.errors.${repairReason}`, { defaultValue: description })
                : description}
            </span>
          </span>
        }
        control={
          !missingDetails && (
            <Button
              variant="outline"
              className={settingsActionClassName("max-md:w-full")}
              onClick={onBastion}
            >
              {t("settings:sshManager.binding.reviewBastion")}
            </Button>
          )
        }
      />
    </SettingsGroup>
  );
}

function needsConnectionDetails(route: SSHRoute, manager: SSHManager) {
  const state = connectionState(
    route,
    manager.identities,
    manager.failedTests?.[route.destination.id],
  );
  return (
    state === "incomplete" || state === "unavailable" || Boolean(route.destination.repair_reason)
  );
}

function needsBastionSetup(route: SSHRoute, manager: SSHManager) {
  if (!route.bastion) return false;
  const bastion = manager.routes?.find((item) => item.destination.id === route.bastion?.id);
  return (
    !bastion ||
    connectionState(bastion, manager.identities, manager.failedTests?.[bastion.destination.id]) !==
      "ready"
  );
}
