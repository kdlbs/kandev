"use client";
import { useTranslation } from "react-i18next";
import type { SSHManager, SSHOperation } from "@/hooks/domains/settings/use-ssh-connections";
import type { SSHRoute } from "@/lib/types/http-ssh-connections";
import { currentConnectionTest } from "./connection-presentation";
import { ConnectionTestTime } from "./connection-test-result";
import { AccessStatus, SSH_REVEAL_CLASS } from "./access-primitives";

export function currentOperation(
  manager: SSHManager,
  route: SSHRoute,
  kind?: SSHOperation["kind"],
): SSHOperation | null {
  const operation = manager.operation;
  if (
    operation?.connectionId === route.destination.id &&
    operation.stamp === route.stamp &&
    (!kind || operation.kind === kind)
  )
    return operation;
  const result = currentConnectionTest(route);
  return result && (!kind || kind === "test")
    ? {
        kind: "test",
        connectionId: route.destination.id,
        stamp: result.stamp,
        status: result.code ? "failed" : "succeeded",
        error: result.code,
        hop: result.hop,
      }
    : null;
}
export function isTrustInUse(operation: Pick<SSHOperation, "kind" | "status" | "error"> | null) {
  return (
    operation?.kind === "trust" &&
    operation.status === "failed" &&
    operation.error === "ssh_resource_in_use"
  );
}

export function OperationFeedback({
  manager,
  route,
  kind,
  changedHost = false,
}: {
  manager: SSHManager;
  route: SSHRoute;
  kind?: SSHOperation["kind"];
  changedHost?: boolean;
}) {
  const operation = currentOperation(manager, route, kind);
  if (!operation || (kind && operation.kind !== kind)) return null;
  const result = <OperationResult operation={operation} changedHost={changedHost} />;
  if (operation.kind !== "test") return result;
  return (
    <div key={operation.status} className={SSH_REVEAL_CLASS}>
      {result}
      {operation.status !== "pending" && <ConnectionTestTime route={route} />}
    </div>
  );
}

export function OperationResult({
  operation,
  changedHost = false,
}: {
  operation: Pick<SSHOperation, "kind" | "status" | "error" | "hop">;
  changedHost?: boolean;
}) {
  const { t } = useTranslation();
  if (isTrustInUse(operation)) {
    return (
      <AccessStatus tone="error" title={t("settings:sshManager.experience.trustInUse")}>
        {t(
          changedHost
            ? "settings:sshManager.experience.trustInUseHelp"
            : "settings:sshManager.experience.trustInUseRetry",
        )}
      </AccessStatus>
    );
  }
  if (operation.status === "succeeded") {
    if (operation.kind !== "test") return null;
    return <AccessStatus tone="success" title={t("settings:sshManager.ready")} />;
  }
  if (operation.status === "pending")
    return (
      <AccessStatus pending title={t(`settings:sshManager.experience.pending.${operation.kind}`)} />
    );
  return (
    <AccessStatus tone="error" title={t(`settings:sshManager.experience.failed.${operation.kind}`)}>
      {operation.hop && (
        <span className="font-medium">{t(`settings:sshManager.${operation.hop}`)}: </span>
      )}
      {t(`settings:sshManager.errors.${operation.error}`, {
        defaultValue: t("settings:sshManager.errors.ssh_operation_failed"),
      })}
    </AccessStatus>
  );
}
