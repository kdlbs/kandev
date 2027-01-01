"use client";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconShieldCheck } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { SSHEnrollment, SSHRoute, SSHObservation } from "@/lib/types/http-ssh-connections";
import type { SSHManager } from "@/hooks/domains/settings/use-ssh-connections";
import { settingsActionClassName } from "../settings-control";
import { SettingsDetails, SettingsRow } from "../settings-group";
import { AccessStatus, EvidenceRow } from "./access-primitives";
import { ConnectionAccessLayout } from "./connection-access-layout";
import { HostTrustReview } from "./host-trust-review";
import { connectionState } from "./connection-presentation";
import { OperationFeedback, currentOperation } from "./operation-feedback";
import { EnrollmentStatus } from "./enrollment-status";

type TrustProps = {
  route: SSHRoute;
  manager: SSHManager;
  observation: SSHObservation | null;
  setObservation: (value: SSHObservation | null) => void;
  latest?: SSHEnrollment;
  setupChecks?: ReactNode;
  onInstall?: () => void;
  onNewConnection?: () => void;
  onSetupChecks?: () => void;
};

export function ConnectionTrust({
  route,
  manager,
  observation,
  setObservation,
  latest,
  setupChecks,
  onInstall,
  onNewConnection,
  onSetupChecks,
}: TrustProps) {
  const { t } = useTranslation();
  const active = useRef(true);
  const currentStamp = useRef(route.stamp);
  currentStamp.current = route.stamp;
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  const observeId = `ssh-observe-${route.destination.id}`;
  const close = () => {
    if (!active.current) return;
    setObservation(null);
    requestAnimationFrame(() => document.getElementById(observeId)?.focus());
  };
  const operation = currentOperation(manager, route, "test");
  const mismatch = operation?.kind === "test" && operation.error === "ssh_host_key_changed";
  const [inspectedMismatch, setInspectedMismatch] = useState<string | null>(null);
  const hostChanged = mismatch || inspectedMismatch === route.stamp;
  const inspect = () => {
    if (manager.busy) return;
    if (mismatch) setInspectedMismatch(route.stamp);
    setObservation(null);
    void manager
      .observe(route)
      .then((value) => {
        if (active.current && currentStamp.current === value.stamp) {
          setObservation(value);
        }
      })
      .catch(() => undefined);
  };
  const trusted = Boolean(route.destination.fingerprint);
  const loginAvailable = trusted && !hostChanged;
  const currentObservation = observation?.stamp === route.stamp ? observation : null;
  const matches = savedKeyMatches(route, currentObservation);
  const review = matches ? null : currentObservation;
  return (
    <ConnectionAccessLayout checks={setupChecks} reviewing={Boolean(review)}>
      <fieldset disabled={Boolean(review)} className="min-w-0">
        <LoginRow
          route={route}
          manager={manager}
          latest={latest}
          available={loginAvailable}
          reviewing={Boolean(review)}
          onInstall={loginAvailable ? onInstall : undefined}
          onSetupChecks={onSetupChecks}
        />
      </fieldset>
      <SettingsRow
        label={t("settings:sshManager.setup.serverKey")}
        className="md:items-start"
        control={
          <ObserveButton
            id={observeId}
            busy={manager.busy || Boolean(review)}
            onClick={inspect}
            secondary={loginAvailable || Boolean(review)}
          />
        }
        description={
          <>
            <SavedHostKey
              route={route}
              trusted={loginAvailable}
              matches={matches}
              reviewing={Boolean(review)}
            />
            <OperationFeedback manager={manager} route={route} kind="observe" />
            {review && (
              <HostTrustReview
                route={route}
                manager={manager}
                observation={review}
                onClose={close}
                onInspect={inspect}
                onNewConnection={onNewConnection}
              />
            )}
          </>
        }
      />
    </ConnectionAccessLayout>
  );
}

function trustLabel(route: SSHRoute, trusted: boolean) {
  if (trusted) return "settings:sshManager.experience.trustedServer";
  if (route.destination.fingerprint) return "settings:sshManager.experience.changedServer";
  return "settings:sshManager.trustDescription";
}

function savedKeyMatches(route: SSHRoute, observation: SSHObservation | null): boolean {
  const saved = route.destination;
  return Boolean(
    observation &&
    saved.fingerprint === observation.fingerprint &&
    saved.public_key &&
    !saved.known_hosts_pending,
  );
}

function SavedHostKey({
  route,
  trusted,
  matches,
  reviewing,
}: {
  route: SSHRoute;
  trusted: boolean;
  matches: boolean;
  reviewing: boolean;
}) {
  const { t } = useTranslation();
  const reviewingSavedKey = reviewing && Boolean(route.destination.fingerprint);
  return (
    <div className="min-w-0 py-2">
      <p className="flex items-center gap-2 text-sm font-medium">
        {trusted && !reviewingSavedKey && (
          <IconShieldCheck aria-hidden className="size-4 shrink-0 text-success" />
        )}
        {t(
          reviewingSavedKey
            ? "settings:sshManager.ui.states.attention"
            : trustLabel(route, trusted),
        )}
      </p>
      {route.destination.fingerprint && (
        <dl>
          <EvidenceRow
            label={t(
              reviewingSavedKey
                ? "settings:sshManager.oldFingerprint"
                : "settings:sshManager.experience.serverFingerprint",
            )}
            value={route.destination.fingerprint}
            copy
          />
        </dl>
      )}
      {matches && (
        <AccessStatus tone="success" title={t("settings:sshManager.experience.hostKeyMatches")} />
      )}
    </div>
  );
}

function ObserveButton({
  id,
  busy,
  secondary,
  onClick,
}: {
  id: string;
  busy: boolean;
  secondary?: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      id={id}
      variant={secondary ? "outline" : "default"}
      className={settingsActionClassName("max-md:w-full aria-disabled:opacity-50")}
      aria-disabled={busy}
      onClick={() => {
        if (!busy) onClick();
      }}
    >
      {t("settings:sshManager.observe")}
    </Button>
  );
}

function LoginRow({
  route,
  manager,
  latest,
  onInstall,
  onSetupChecks,
  available,
  reviewing,
}: Pick<TrustProps, "route" | "manager" | "latest" | "onInstall" | "onSetupChecks"> & {
  available: boolean;
  reviewing: boolean;
}) {
  const { t } = useTranslation();
  const test = currentOperation(manager, route, "test");
  const rejected = test?.status === "failed" && test.error === "ssh_authentication_rejected";
  return (
    <SettingsRow
      label={
        <span role="heading" aria-level={4}>
          {t("settings:sshManager.setup.signIn")}
        </span>
      }
      className="md:items-start"
      control={
        <Button
          id={`ssh-test-${route.destination.id}`}
          className={settingsActionClassName("max-md:w-full aria-disabled:opacity-50")}
          variant={
            !reviewing && available && connectionState(route, manager.identities) !== "ready"
              ? "default"
              : "outline"
          }
          aria-disabled={manager.busy || !available}
          onClick={() => {
            if (!manager.busy && available) void manager.test(route).catch(() => undefined);
          }}
        >
          {t("settings:sshManager.test")}
        </Button>
      }
      description={
        <div className="space-y-2">
          <p>
            {t(
              available
                ? "settings:sshManager.experience.liveTestHelp"
                : "settings:sshManager.trustDescription",
            )}
          </p>
          {!test && available && (
            <p>
              {t(
                route.destination.verified_route === route.stamp
                  ? "settings:sshManager.ready"
                  : "settings:sshManager.ui.states.unchecked",
              )}
            </p>
          )}
          <OperationFeedback manager={manager} route={route} kind="test" />
          <SavedAccessStatus latest={latest} />
          <LoginRemedies
            id={route.destination.id}
            installDisabled={manager.busy || latest?.state === "started"}
            onInstall={onInstall}
            onSetupChecks={rejected ? onSetupChecks : undefined}
          />
        </div>
      }
    />
  );
}

function SavedAccessStatus({ latest }: { latest?: SSHEnrollment }) {
  const { t } = useTranslation();
  if (!latest || latest.state === "verified") return null;
  const outcome = <EnrollmentStatus latest={latest} staticMessage />;
  if (latest.state === "failed")
    return (
      <SettingsDetails label={t("settings:sshManager.experience.lastInstallation")}>
        {outcome}
      </SettingsDetails>
    );
  return outcome;
}

function LoginRemedies({
  id,
  installDisabled,
  onInstall,
  onSetupChecks,
}: Pick<TrustProps, "onInstall" | "onSetupChecks"> & { id: string; installDisabled: boolean }) {
  const { t } = useTranslation();
  if (!onInstall && !onSetupChecks) return null;
  return (
    <div className="flex flex-col gap-2 py-2 md:flex-row md:flex-wrap">
      {onInstall && (
        <Button
          id={`ssh-install-${id}`}
          variant="outline"
          className={settingsActionClassName()}
          disabled={installDisabled}
          onClick={onInstall}
        >
          {t("settings:sshManager.ui.installKey")}
        </Button>
      )}
      {onSetupChecks && (
        <Button variant="outline" className={settingsActionClassName()} onClick={onSetupChecks}>
          {t("settings:sshManager.experience.reviewChecks")}
        </Button>
      )}
    </div>
  );
}
