"use client";

import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Trans, useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
import { IconAlertTriangle, IconCircleCheck } from "@tabler/icons-react";
import { resetDatabase } from "@/lib/api/domains/system-api";
import { useSystemJob } from "@/hooks/domains/system/use-system-jobs";
import {
  invalidateBackupList,
  useBackupListScope,
  type BackupListScope,
} from "@/hooks/domains/system/backup-list-query";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

type ResetAttempt = { scope: BackupListScope; jobId: string | null; settled: boolean };
type Props = { open: boolean; onOpenChange: (open: boolean) => void };

const CONFIRM_TOKEN = "RESET";
const BACKUP_DIR_PLACEHOLDER = "<data-dir>/backups/";

function FactoryResetSuccessDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsDialog
      open={open}
      onOpenChange={onClose}
      title={
        <span className="flex items-center gap-2">
          <IconCircleCheck className="size-5 text-emerald-500" />
          {t("system:factoryResetCompleteTitle")}
        </span>
      }
      description={t("system:factoryResetCompleteBody")}
      contentTestId="system-factory-reset-dialog"
      footer={
        <Button
          type="button"
          variant="outline"
          onClick={() => onClose(false)}
          className={settingsActionClassName("cursor-pointer")}
          data-testid="system-factory-reset-close"
        >
          {t("system:close")}
        </Button>
      }
    >
      <span className="sr-only">{t("system:factoryResetCompleteTitle")}</span>
    </SettingsDialog>
  );
}

function FactoryResetDescription() {
  const { t } = useTranslation();
  return (
    <span className="block space-y-2">
      <span className="block">{t("system:factoryResetWipes")}</span>
      <span className="block">
        <Trans i18nKey="system:factoryResetSnapshot" values={{ path: BACKUP_DIR_PLACEHOLDER }}>
          A snapshot is created automatically under <code>{BACKUP_DIR_PLACEHOLDER}</code> before the
          wipe runs, so you can restore from the Backups page if you change your mind.
        </Trans>
      </span>
      <span className="block font-medium text-foreground">
        <Trans i18nKey="system:factoryResetTypeToConfirm" values={{ token: CONFIRM_TOKEN }}>
          Type <code>{CONFIRM_TOKEN}</code> to enable the confirm button. After the wipe completes
          you&apos;ll be asked to quit and relaunch Kandev - the backend does not auto-restart.
        </Trans>
      </span>
    </span>
  );
}

function FactoryResetConfirmDialog({
  open,
  onClose,
  typed,
  onTyped,
  submitting,
  error,
  enabled,
  onConfirm,
}: {
  open: boolean;
  onClose: (open: boolean) => void;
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
          {t("system:factoryResetTitle")}
        </span>
      }
      description={<FactoryResetDescription />}
      contentTestId="system-factory-reset-dialog"
      error={
        error ? (
          <p className="text-xs text-destructive" data-testid="system-factory-reset-error">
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
            data-testid="system-factory-reset-cancel"
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={onConfirm}
            disabled={!enabled}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="system-factory-reset-confirm"
          >
            {t("system:factoryResetTitle")}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <Input
          placeholder={t("system:factoryResetPlaceholder", { token: CONFIRM_TOKEN })}
          aria-label={t("system:factoryResetPlaceholder", { token: CONFIRM_TOKEN })}
          value={typed}
          onChange={(event) => onTyped(event.target.value)}
          disabled={submitting}
          className={settingsControlClassName("w-full")}
          data-testid="system-factory-reset-input"
        />
        {submitting && (
          <div
            className="flex items-center gap-2 text-sm text-muted-foreground"
            data-testid="system-factory-reset-pending"
          >
            <Spinner className="size-4" /> {t("system:factoryResetWiping")}
          </div>
        )}
      </div>
    </SettingsDialog>
  );
}

function useFactoryResetState() {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const backupScope = useBackupListScope();
  const [typed, setTyped] = useState("");
  const [jobId, setJobId] = useState<string | null>(null);
  const [requestPending, setRequestPending] = useState(false);
  const [requestError, setRequestError] = useState<string | null>(null);
  const resetAttempt = useRef<ResetAttempt | null>(null);
  const job = useSystemJob(jobId);
  const succeeded = job?.state === "succeeded";
  const failed = job?.state === "failed";
  const submitting = requestPending || (jobId !== null && !succeeded && !failed);
  const error = requestError ?? (failed ? (job?.message ?? t("system:factoryResetFailed")) : null);
  const enabled = typed === CONFIRM_TOKEN && !submitting && !succeeded;

  useEffect(() => {
    resetAttempt.current = null;
    setTyped("");
    setJobId(null);
    setRequestPending(false);
    setRequestError(null);
  }, [backupScope.identityKey]);

  useEffect(() => {
    const attempt = resetAttempt.current;
    if (
      !attempt ||
      attempt.settled ||
      !attempt.jobId ||
      job?.id !== attempt.jobId ||
      (job.state !== "succeeded" && job.state !== "failed")
    ) {
      return;
    }
    attempt.settled = true;
    void invalidateBackupList(
      queryClient,
      attempt.scope.identity,
      () => resetAttempt.current === attempt && backupScope.isCurrentScope(attempt.scope),
    ).catch(() => undefined);
  }, [backupScope.isCurrentScope, job, queryClient]);

  const handleClose = (next: boolean) => {
    if (submitting) return;
    if (!next) {
      setTyped("");
      setRequestError(null);
      setJobId(null);
    }
    return next;
  };
  const onConfirm = async () => {
    const attempt: ResetAttempt = {
      scope: backupScope.captureScope(),
      jobId: null,
      settled: false,
    };
    resetAttempt.current = attempt;
    setRequestPending(true);
    setRequestError(null);
    setJobId(null);
    try {
      const res = await resetDatabase(CONFIRM_TOKEN);
      if (resetAttempt.current !== attempt || !backupScope.isCurrentScope(attempt.scope)) return;
      attempt.jobId = res.job_id;
      setJobId(res.job_id);
    } catch (err) {
      if (resetAttempt.current === attempt && backupScope.isCurrentScope(attempt.scope)) {
        setRequestError(err instanceof Error ? err.message : t("system:factoryResetRequestFailed"));
      }
    } finally {
      if (resetAttempt.current === attempt && backupScope.isCurrentScope(attempt.scope)) {
        setRequestPending(false);
        if (attempt.jobId === null) resetAttempt.current = null;
      }
    }
  };
  return {
    typed,
    setTyped,
    succeeded,
    submitting,
    error,
    enabled,
    handleClose,
    onConfirm,
  };
}

export function FactoryResetDialog({ open, onOpenChange }: Props) {
  const state = useFactoryResetState();
  const close = (next: boolean) => {
    const allowed = state.handleClose(next);
    if (allowed !== undefined) onOpenChange(allowed);
  };
  if (state.succeeded) {
    return <FactoryResetSuccessDialog open={open} onClose={close} />;
  }
  return (
    <FactoryResetConfirmDialog
      open={open}
      onClose={close}
      typed={state.typed}
      onTyped={state.setTyped}
      submitting={state.submitting}
      error={state.error}
      enabled={state.enabled}
      onConfirm={() => void state.onConfirm()}
    />
  );
}
