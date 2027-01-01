"use client";

import { useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCircleCheck } from "@tabler/icons-react";
import {
  restoreBackup,
  restartAfterRestore,
  type RestoreAcceptance,
} from "@/lib/api/domains/system-api";
import { useRestoreRecovery } from "@/hooks/domains/system/use-restore-recovery";
import { useSystemJob } from "@/hooks/domains/system/use-system-jobs";
import { useKandevRestart } from "@/hooks/domains/system/use-kandev-restart";
import { RestartProgressDialog } from "./restart-progress-dialog";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  name: string;
};

const CONFIRM_TOKEN = "RESTORE";

function restoreError({
  requestError,
  expired,
  failed,
  jobMessage,
  fallback,
  manualHint,
}: {
  requestError: string | null;
  expired?: boolean;
  failed: boolean;
  jobMessage?: string;
  fallback: string;
  manualHint: string;
}) {
  if (expired) return manualHint;
  if (requestError !== null) return requestError;
  return failed ? (jobMessage ?? fallback) : null;
}

function restorePresentation({
  pending,
  submitted,
  state,
  expired,
  typed,
}: {
  pending: boolean;
  submitted: boolean;
  state?: string;
  expired?: boolean;
  typed: string;
}) {
  const succeeded = state === "succeeded";
  const failed = state === "failed";
  const submitting = pending || (submitted && !succeeded && !failed && !expired);
  return {
    succeeded,
    failed,
    submitting,
    enabled: typed === CONFIRM_TOKEN && !submitting && !succeeded && !expired,
  };
}

function RestoreSuccessDialog({
  open,
  onClose,
  name,
  submission,
  status,
}: {
  open: boolean;
  onClose: (open: boolean) => void;
  name: string;
  submission: RestoreAcceptance | null;
  status: ReturnType<typeof useRestoreRecovery>["status"];
}) {
  const { t } = useTranslation();
  const proof = submission?.recovery_proof;
  const recovery =
    status && proof && submission
      ? {
          bootID: status.boot_id,
          restart: () => restartAfterRestore(submission.job_id, proof),
        }
      : undefined;
  const restart = useKandevRestart({ recovery });
  return (
    <>
      <SettingsDialog
        open={open}
        onOpenChange={onClose}
        title={
          <span className="flex items-center gap-2">
            <IconCircleCheck className="size-5 text-emerald-500" />
            {t("system:restoreCompleteTitle")}
          </span>
        }
        description={
          <Trans i18nKey="system:restoreCompleteBody" values={{ name }}>
            <code className="font-mono">{name}</code> has been written over the current database.
            Restart Kandev before you continue. The database pool is closed until the restart. If
            automatic restart is unavailable, quit and relaunch Kandev manually.
          </Trans>
        }
        contentTestId="system-restore-dialog"
        footer={
          status?.restart_supported !== false ? (
            <Button
              type="button"
              onClick={() => void restart.start()}
              disabled={restart.isRestarting}
              className={settingsActionClassName("cursor-pointer")}
              data-testid="system-restore-restart"
            >
              {t("system:agentRuntimeUnavailableRestart")}
            </Button>
          ) : undefined
        }
      >
        <span className="sr-only">{t("system:restoreCompleteTitle")}</span>
      </SettingsDialog>
      <RestartProgressDialog
        phase={restart.phase}
        errorMessage={restart.errorMessage}
        onDismiss={restart.dismiss}
      />
    </>
  );
}

function RestoreConfirmDescription({ name }: { name: string }) {
  return (
    <span className="block space-y-2">
      <span className="block">
        <Trans i18nKey="system:restoreBody" values={{ name }}>
          Restore <code className="font-mono">{name}</code> over the current database. After the
          staged copy is in place you will be asked to quit and relaunch Kandev so the new data is
          loaded fresh - the backend does not auto-restart.
        </Trans>
      </span>
      <span className="block font-medium text-foreground">
        <Trans i18nKey="system:restoreTypeToConfirm" values={{ token: CONFIRM_TOKEN }}>
          Type <code>{CONFIRM_TOKEN}</code> to enable the confirm button.
        </Trans>
      </span>
    </span>
  );
}

function RestoreConfirmDialog({
  open,
  onClose,
  name,
  typed,
  onTyped,
  submitting,
  error,
  enabled,
  onConfirm,
}: {
  open: boolean;
  onClose: (open: boolean) => void;
  name: string;
  typed: string;
  onTyped: (value: string) => void;
  submitting: boolean;
  error: string | null;
  enabled: boolean;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onClose}
      title={
        <span className="flex items-center gap-2">
          <IconAlertTriangle className="size-5 text-destructive" />
          {t("system:restoreTitle")}
        </span>
      }
      description={<RestoreConfirmDescription name={name} />}
      contentTestId="system-restore-dialog"
      error={
        error ? (
          <p className="text-xs text-destructive" data-testid="system-restore-error">
            {error}
          </p>
        ) : undefined
      }
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onClose(false)}
            disabled={submitting}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="system-restore-cancel"
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={onConfirm}
            disabled={!enabled}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="system-restore-confirm"
          >
            {t("system:restoreAction")}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <Input
          placeholder={t("system:restorePlaceholder", { token: CONFIRM_TOKEN })}
          aria-label={t("system:restorePlaceholder", { token: CONFIRM_TOKEN })}
          value={typed}
          onChange={(event) => onTyped(event.target.value)}
          disabled={submitting}
          className={settingsControlClassName("w-full")}
          data-testid="system-restore-input"
        />
        {submitting && (
          <div
            className="flex items-center gap-2 text-sm text-muted-foreground"
            data-testid="system-restore-pending"
          >
            <Spinner className="size-4" /> {t("system:restoreWriting")}
          </div>
        )}
      </div>
    </SettingsDialog>
  );
}

export function RestoreDialog({ open, onOpenChange, name }: Props) {
  const { t } = useTranslation();
  const [typed, setTyped] = useState("");
  const [submission, setSubmission] = useState<RestoreAcceptance | null>(null);
  const [requestPending, setRequestPending] = useState(false);
  const [requestError, setRequestError] = useState<string | null>(null);
  const recovery = useRestoreRecovery(submission);
  const proof = submission?.recovery_proof;
  const oldJob = useSystemJob(proof ? null : submission?.job_id);
  const job = proof ? recovery.status?.job : oldJob;
  const { succeeded, failed, submitting, enabled } = restorePresentation({
    pending: requestPending,
    submitted: !!submission,
    state: job?.state,
    expired: recovery.expired,
    typed,
  });
  const error = restoreError({
    requestError,
    expired: recovery.expired,
    failed,
    jobMessage: job?.message,
    fallback: t("system:restoreFailed"),
    manualHint: t("system:restartManualHint"),
  });
  const handleClose = (next: boolean) => {
    if (submitting || succeeded) return;
    if (!next) {
      setTyped("");
      setRequestError(null);
      setSubmission(null);
    }
    onOpenChange(next);
  };
  const onConfirm = async () => {
    setRequestPending(true);
    setRequestError(null);
    setSubmission(null);
    try {
      setSubmission(await restoreBackup(name, CONFIRM_TOKEN));
    } catch (err) {
      setRequestError(err instanceof Error ? err.message : t("system:restoreRequestFailed"));
    } finally {
      setRequestPending(false);
    }
  };
  if (succeeded) {
    return (
      <RestoreSuccessDialog
        open={open}
        onClose={handleClose}
        name={name}
        submission={submission}
        status={recovery.status}
      />
    );
  }
  return (
    <RestoreConfirmDialog
      open={open}
      onClose={handleClose}
      name={name}
      typed={typed}
      onTyped={setTyped}
      submitting={submitting}
      error={error}
      enabled={enabled}
      onConfirm={() => void onConfirm()}
    />
  );
}
